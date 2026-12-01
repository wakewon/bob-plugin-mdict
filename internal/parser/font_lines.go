package parser

import (
	"regexp"
	"strconv"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/wakewon/bob-plugin-mdict/internal/entryir"
	"golang.org/x/net/html"
)

// Some print conversions encode an entire entry with only FONT, P and BR.
// Keep the colour of the first visible text on each line, even when an old
// browser's HTML recovery has nested its FONT elements.
type fontLine struct {
	text  string
	color string
}

func fontLines(body *html.Node) []fontLine {
	var lines []fontLine
	var line strings.Builder
	var firstColor string
	var colored, lineBreak bool
	flush := func() {
		if value := Normalize(line.String()); value != "" {
			lines = append(lines, fontLine{value, firstColor})
		}
		line.Reset()
		firstColor = ""
	}
	var read func(*html.Node, string) bool
	read = func(n *html.Node, color string) bool {
		switch n.Type {
		case html.TextNode:
			value := strings.Trim(n.Data, "\x00")
			if strings.TrimSpace(value) != "" {
				if line.Len() == 0 {
					firstColor = color
				}
				line.WriteString(value)
			} else if line.Len() > 0 {
				line.WriteString(value)
			}
		case html.ElementNode:
			if hiddenByStyle(n) {
				return true
			}
			switch n.Data {
			case "body", "b", "strong", "em", "i":
			case "font":
				if c := strings.ToLower(strings.TrimSpace(Attr(n, "color"))); c != "" {
					color, colored = c, true
				}
			case "p", "br":
				flush()
				lineBreak = true
			default:
				return false
			}
		}
		for child := n.FirstChild; child != nil; child = child.NextSibling {
			if !read(child, color) {
				return false
			}
		}
		if n.Type == html.ElementNode && n.Data == "p" {
			flush()
		}
		return true
	}
	if body == nil || !read(body, "") || !colored || !lineBreak {
		return nil
	}
	flush()
	return lines
}

func (s *parseState) parseFontLines() bool {
	key := strings.TrimSpace(s.opts.Headword)
	if key == "" || strings.IndexFunc(key, func(r rune) bool {
		return unicode.Is(unicode.Han, r) || unicode.Is(unicode.Hiragana, r) || unicode.Is(unicode.Katakana, r)
	}) < 0 {
		return false
	}
	body := Query(s.doc, ParseSelector("body"))
	lines := fontLines(body)
	if len(lines) < 3 {
		return false
	}
	if len(lines) > 3 && radicalStrokes.MatchString(lines[2].text) {
		return s.readRadicalGlosses(lines, key)
	}
	return s.readParallelGlossLines(lines, key)
}

var (
	radicalStrokes = regexp.MustCompile(`^BS\s+[^|]*\|\s*BH\s+[0-9]+$`)
	printReading   = regexp.MustCompile(`^[\p{Latin}\p{M} ·’'˙-]+$`)
	innerNumber    = regexp.MustCompile(`([。！？])\(([1-9][0-9]?)\)`)
)

const radicalRule = "generic:radicalGlossLines"

func (s *parseState) readRadicalGlosses(lines []fontLine, key string) bool {
	// Validate every reading header before interpreting any of its content.
	var starts []int
	for i, l := range lines {
		if radicalStrokes.MatchString(l.text) {
			if i < 2 || len(starts) == 0 && i != 2 ||
				strings.TrimSpace(strings.TrimPrefix(lines[i-2].text, "◆")) != key ||
				!printReading.MatchString(lines[i-1].text) {
				return false
			}
			starts = append(starts, i-2)
		}
	}
	starts = append(starts, len(lines))
	var parts []entryir.Part
	var sections []entryir.Section
	for i := 0; i+1 < len(starts); i++ {
		begin, end := starts[i], starts[i+1]
		if begin+3 >= end {
			return false
		}
		reading := lines[begin+1].text
		heading := key + " " + reading
		sections = append(sections, entryir.Section{Title: heading, Body: lines[begin+2].text})
		part := entryir.Part{Rule: radicalRule, Confidence: .95}
		subhead := ""
		usedSubhead := true
		for _, line := range lines[begin+3 : end] {
			value := line.text
			// Print homograph labels, e.g. 美1, may restart the numbering.
			if suffix, ok := strings.CutPrefix(value, key); ok && suffix != "" {
				if n, err := strconv.Atoi(suffix); err == nil && n > 0 {
					if !usedSubhead {
						return false
					}
					subhead, usedSubhead = value, false
					continue
				}
			}
			if strings.HasPrefix(value, "另见") || strings.HasPrefix(value, "[") && strings.HasSuffix(value, "]") {
				sections = append(sections, entryir.Section{Title: heading, Body: value})
				continue
			}
			segments := splitRadicalSenses(value)
			for _, sense := range segments {
				if subhead != "" {
					sense.Labels = append(sense.Labels, subhead)
					usedSubhead = true
				}
				if len(starts) > 2 {
					sense.Labels = append(sense.Labels, reading)
				}
				extractPrintExamples(&sense, s.opts.MaxExamplesPerSense)
				part.Senses = append(part.Senses, sense)
			}
		}
		if len(part.Senses) == 0 || !usedSubhead {
			return false
		}
		parts = append(parts, part)
	}
	s.entry.Parts = append(s.entry.Parts, parts...)
	s.entry.Sections = append(s.entry.Sections, sections...)
	return true
}

func splitRadicalSenses(text string) []entryir.Sense {
	sense := entryir.Sense{Definition: text, Rule: radicalRule, Confidence: .95}
	first, width := utf8.DecodeRuneInString(text)
	if first < '①' || first > '⑳' || width == len(text) {
		return []entryir.Sense{sense}
	}
	n := int(first-'①') + 1
	sense.Number = strconv.Itoa(n)
	text = text[width:]
	var out []entryir.Sense
	begin := 0
	for _, m := range innerNumber.FindAllStringSubmatchIndex(text, -1) {
		num, _ := strconv.Atoi(text[m[4]:m[5]])
		if num != n+1 || m[1] == len(text) {
			continue
		}
		sense.Definition = text[begin:m[3]]
		out = append(out, sense)
		sense.Number, n, begin = strconv.Itoa(num), num, m[1]
	}
	sense.Definition = text[begin:]
	return append(out, sense)
}

func extractPrintExamples(sense *entryir.Sense, limit int) {
	definition, tail, ok := strings.Cut(sense.Definition, "：")
	if !ok || definition == "" || !strings.Contains(tail, "～") ||
		strings.ContainsAny(strings.TrimSuffix(tail, "。"), "。！？：") {
		return
	}
	sense.Definition = definition
	for _, sentence := range strings.FieldsFunc(tail, func(r rune) bool { return strings.ContainsRune("丨│ㄧ｜", r) }) {
		if sentence = strings.TrimSpace(sentence); sentence != "" && len(sense.Examples) < limit {
			sense.Examples = append(sense.Examples, entryir.Example{Text: sentence})
		}
	}
}

const parallelLineRule = "generic:parallelGlossLines"

var printSenseNumber = regexp.MustCompile(`^[（(]([0-9０-９]{1,2})[)）]\s*`)

func printNumber(text string) (string, string) {
	m := printSenseNumber.FindStringSubmatchIndex(text)
	if m == nil {
		return "", text
	}
	number := strings.Map(func(r rune) rune {
		if r >= '０' && r <= '９' {
			return r - '０' + '0'
		}
		return r
	}, text[m[2]:m[3]])
	return number, strings.TrimSpace(text[m[1]:])
}

func isPrintKana(r rune) bool {
	return unicode.Is(unicode.Hiragana, r) || unicode.Is(unicode.Katakana, r)
}

func isExampleMarker(l fontLine) bool {
	return l.text == "例：" || l.text == "例:"
}

func isGlossTitle(text string) bool {
	return strings.HasPrefix(text, "【") && strings.HasSuffix(text, "】") && strings.Count(text, "【") == 1
}

func isMajorPrintGroup(text string) bool {
	return isGlossTitle(text) && strings.Trim(text, "【】０１２３４５６７８９0123456789") == ""
}

func (s *parseState) readParallelGlossLines(lines []fontLine, key string) bool {
	// Lookup keys may carry a disambiguating number absent from the print title.
	lemma := key
	if base, suffix, ok := strings.Cut(key, " "); ok {
		if _, err := strconv.Atoi(suffix); err == nil {
			lemma = base
		}
	}
	header := lines[0].text
	if !strings.Contains(header, "【"+lemma+"】") && header != lemma {
		tail, ok := strings.CutPrefix(header, lemma)
		r, _ := utf8.DecodeRuneInString(tail)
		if !ok || !unicode.Is(unicode.Latin, r) && r != '（' && r != '(' {
			return false
		}
	}
	var sections []entryir.Section
	start := 1
	if isMajorPrintGroup(lines[start].text) {
		return false
	}
	if isGlossTitle(lines[start].text) {
		header += " " + lines[start].text
		start++
	}
	var qualifiers []string
	for start < len(lines) {
		text := lines[start].text
		if !(strings.HasPrefix(text, "〔") && strings.HasSuffix(text, "〕") ||
			strings.HasPrefix(text, "〈") && strings.HasSuffix(text, "〉") || strings.HasPrefix(text, "(～")) {
			break
		}
		qualifiers = append(qualifiers, text)
		start++
	}
	if header != lemma {
		sections = append(sections, entryir.Section{Title: "词头", Body: header})
	}

	// Example translations follow the example line in a separate, consistently
	// coloured FONT. Learn that colour from the first explicitly introduced
	// pair so that conversions using a different palette work as well.
	targetColor := ""
	for i := start; i+2 < len(lines); i++ {
		if isExampleMarker(lines[i]) && !isGlossTitle(lines[i+1].text) && lines[i+2].color != "" &&
			lines[i+2].color != lines[i+1].color && !isGlossTitle(lines[i+2].text) {
			targetColor = lines[i+2].color
			break
		}
	}

	part := entryir.Part{Rule: parallelLineRule, Confidence: .9}
	nextNumber, pairCount := 1, 0
	noteIndex := -1
	examples := false
	newSense := func(number, definition string) {
		part.Senses = append(part.Senses, entryir.Sense{
			Number: number, Definition: definition, Rule: parallelLineRule, Confidence: .9,
			Labels: qualifiers,
		})
	}
	appendNote := func(text string) {
		if noteIndex < 0 {
			sections = append(sections, entryir.Section{Title: "附注"})
			noteIndex = len(sections) - 1
		}
		note := &sections[noteIndex]
		note.Body = strings.TrimSpace(note.Body + "\n" + text)
	}
	for i := start; i < len(lines); i++ {
		line := lines[i]
		if line.text == lines[0].text {
			return false // A second entry needs its own headword and senses.
		}
		if number, gloss := printNumber(line.text); number == strconv.Itoa(nextNumber) {
			if len(part.Senses) > 0 && strings.TrimSpace(part.Senses[len(part.Senses)-1].Definition) == "" {
				return false
			}
			nextNumber++
			newSense(number, gloss)
			noteIndex, examples = -1, false
			continue
		}
		if isGlossTitle(line.text) {
			if isMajorPrintGroup(line.text) {
				return false // Numbering restarts within these major groups.
			}
			sections = append(sections, entryir.Section{Title: line.text})
			noteIndex, examples = len(sections)-1, false
			continue
		}
		if isExampleMarker(line) {
			if len(part.Senses) == 0 {
				return false
			}
			examples = true
			noteIndex = -1
			continue
		}
		if examples && targetColor != "" && i+1 < len(lines) && line.color != targetColor &&
			lines[i+1].color == targetColor && !isGlossTitle(lines[i+1].text) {
			example := entryir.Example{Text: line.text, Translation: lines[i+1].text}
			sense := &part.Senses[len(part.Senses)-1]
			if len(sense.Examples) < s.opts.MaxExamplesPerSense {
				sense.Examples = append(sense.Examples, example)
			}
			pairCount++
			i++
			continue
		}
		if noteIndex >= 0 || examples {
			appendNote(line.text)
			continue
		}
		if len(part.Senses) == 0 {
			newSense("", line.text)
			continue
		}
		sense := &part.Senses[len(part.Senses)-1]
		// An isolated bracketed source-language gloss followed by an unmarked
		// target line is the second printed convention in bilingual entries.
		if strings.HasPrefix(sense.Definition, "〔") && strings.HasSuffix(sense.Definition, "〕") && sense.Translation == "" &&
			strings.IndexFunc(header, isPrintKana) >= 0 && strings.IndexFunc(line.text, isPrintKana) < 0 {
			sense.Translation = line.text
		} else if sense.Translation != "" {
			sense.Translation += "\n" + line.text
		} else {
			sense.Definition = strings.TrimSpace(sense.Definition + "\n" + line.text)
		}
	}
	if len(part.Senses) == 0 || part.Senses[len(part.Senses)-1].Definition == "" ||
		pairCount == 0 && (nextNumber < 3 || !strings.Contains(header, "【")) {
		return false
	}
	for _, section := range sections {
		if section.Body == "" {
			return false
		}
	}
	s.entry.Parts = append(s.entry.Parts, part)
	s.entry.Sections = append(s.entry.Sections, sections...)
	return true
}
