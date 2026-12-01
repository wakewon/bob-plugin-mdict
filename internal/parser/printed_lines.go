package parser

import (
	"regexp"
	"strings"

	"github.com/wakewon/bob-plugin-mdict/internal/entryir"
	"golang.org/x/net/html"
)

var printedLexicalHeader = regexp.MustCompile(`^(.+?)\s+([a-zA-Z]{1,10}\.)\s+(.+)$`)

// Line-oriented dictionaries can state their structure without CSS classes.
// Read only complete, recognisable layouts. A prose record containing a bold
// word or a line break still belongs to the ordinary fallback.
func (s *parseState) parsePrintedLines() bool {
	body := Query(s.doc, ParseSelector("body"))
	if body == nil {
		return false
	}
	var first *html.Node
	for node := body.FirstChild; node != nil; node = node.NextSibling {
		if node.Type == html.ElementNode {
			first = node
			break
		}
		if node.Type == html.TextNode && Normalize(node.Data) != "" {
			return false
		}
	}
	if first == nil {
		return false
	}
	switch first.Data {
	case "idx:entry":
		return s.readIndexedGloss(body, first)
	case "b", "strong":
		if after := followingElement(first); after == nil || after.Data != "br" {
			return false
		}
		return s.readMarkedUsageLines(body, first)
	}
	return false
}

// Kindle dictionaries often print the orthographic index, the source title,
// and a repeated lemma on a line of its own before a one-line equivalent.
func (s *parseState) readIndexedGloss(body, index *html.Node) bool {
	heading := Query(index, ParseSelector("h1, h2"))
	if heading == nil || heading.FirstChild == nil || heading.FirstChild.Data != "idx:orth" {
		return false
	}
	lines := s.richBlocks(body)
	if len(lines) != 4 || !strings.EqualFold(lines[0].Text, Normalize(s.opts.Headword)) ||
		lines[0].Kind != entryir.RichHeading || lines[2].Text != lines[0].Text ||
		!strings.HasPrefix(lines[1].Text, "《") || !strings.HasSuffix(lines[1].Text, "》") ||
		lines[3].Kind != entryir.RichText || lines[3].Text == "" {
		return false
	}
	const rule = "generic:indexedGloss"
	sense := entryir.Sense{Definition: lines[3].Text, Confidence: .9, Rule: rule}
	if script := s.entryScript.opposite(); script != scriptUnknown && dominantScript(lines[3].Text) == script {
		sense.Definition, sense.Translation = "", lines[3].Text
	}
	s.appendPart(entryir.Part{Senses: []entryir.Sense{sense}, Rule: rule, Confidence: .9})
	s.entry.Sections = append(s.entry.Sections, entryir.Section{Title: "来源", Body: lines[1].Text})
	return true
}

// A lexical header followed by bracketed usage groups and marked lines is
// common to bilingual collocation titles. The groups contain both complete
// sentences and short combinations, so preserve each line under its own
// heading rather than calling every item an example or a separate sense.
func (s *parseState) readMarkedUsageLines(body, header *html.Node) bool {
	head := s.textOf(header)
	fields := printedLexicalHeader.FindStringSubmatch(head)
	if fields == nil {
		return false
	}
	aliases := strings.Split(fields[1], ",")
	keyMatches := false
	for _, alias := range aliases {
		if strings.EqualFold(strings.TrimSpace(alias), s.opts.Headword) {
			keyMatches = true
			break
		}
	}
	pos := CanonicalPOS(fields[2])
	if !keyMatches || pos == "" {
		return false
	}
	lines := s.richBlocks(body)
	if len(lines) < 3 || lines[0].Text != head {
		return false
	}
	var sections []entryir.Section
	var rows []string
	heading := ""
	flush := func() {
		if len(rows) > 0 {
			sections = append(sections, entryir.Section{Title: heading, Body: strings.Join(rows, "\n")})
		}
		rows = nil
	}
	for _, line := range lines[1:] {
		if line.Kind != entryir.RichText {
			return false
		}
		if strings.HasPrefix(line.Text, "【") && strings.HasSuffix(line.Text, "】") && len([]rune(line.Text)) <= 36 {
			if heading != "" && len(rows) == 0 {
				return false
			}
			flush()
			heading = line.Text
			continue
		}
		text, marked := strings.CutPrefix(line.Text, "⇒")
		if heading == "" || !marked || strings.TrimSpace(text) == "" {
			return false
		}
		rows = append(rows, strings.TrimSpace(text))
	}
	if len(rows) == 0 {
		return false
	}
	flush()
	const rule = "generic:markedUsageLines"
	sense := entryir.Sense{Definition: fields[3], Confidence: .9, Rule: rule}
	if script := s.entryScript.opposite(); script != scriptUnknown && dominantScript(fields[3]) == script {
		sense.Definition, sense.Translation = "", fields[3]
	}
	s.appendPart(entryir.Part{POS: pos, Senses: []entryir.Sense{sense}, Rule: rule, Confidence: .9})
	s.entry.Sections = append(s.entry.Sections, sections...)
	for _, alias := range aliases {
		if word := strings.TrimSpace(alias); word != "" && !strings.EqualFold(word, s.opts.Headword) {
			s.entry.Related = append(s.entry.Related, word)
		}
	}
	return true
}

// A family of print conversions uses separate sibling rows for the subentry
// heading, the numbered meaning and its bilingual examples. The sense number
// and bullet inside the meaning row distinguish these from menu entries.
func (s *parseState) parseLabelledSenseRows() bool {
	groups := QueryAll(s.doc, ParseSelector(".CK .CX"))
	if len(groups) == 0 {
		return false
	}
	// Require a lexical anchor in every column before committing any rows.
	// Collocation lists can share the CSS vocabulary while using a different
	// meaning for GZ and are handled by their own profile.
	for _, group := range groups {
		found := false
		for row := group.FirstChild; row != nil; row = row.NextSibling {
			if classTokenMatches(row, []string{"JX"}) {
				_, numbered := markerOnly(textAt(row, ".entryNum"))
				if !numbered || Query(row, ParseSelector(".entryDot")) == nil {
					return false
				}
				found = true
			}
			if classTokenMatches(row, []string{"GZ"}) {
				if _, collocation := oxfordCollocationGroup(s.textOf(row)); collocation {
					return false
				}
			}
		}
		if !found {
			return false
		}
	}
	for _, group := range groups {
		s.readLabelledSenseRows(group)
	}
	return true
}

func (s *parseState) readLabelledSenseRows(group *html.Node) {
	const rule = "generic:labelledSenseRows"
	pos := CanonicalPOS(strings.Trim(textAt(group, ".DX"), "()"))
	part := entryir.Part{POS: pos, Rule: rule, Confidence: .9}
	var parent, current *entryir.Sense
	for row := group.FirstChild; row != nil; row = row.NextSibling {
		if row.Type != html.ElementNode {
			continue
		}
		text := s.textOf(row)
		if text == "" {
			continue
		}
		switch {
		case classTokenMatches(row, []string{"DX", "YX", "YB"}):
			continue
		case classTokenMatches(row, []string{"JX"}):
			item := s.oxfordCollocationSense(row)
			item.Rule = rule
			// Some cross-reference rows print the phrase and the exact target
			// separately. They need not inherit the preceding subentry title.
			if lemma, target, ok := strings.Cut(item.Definition+" "+item.Translation, "另见"); ok {
				target = strings.TrimSpace(target)
				if target != "" && target == textAt(row, ".italic") {
					s.entry.CrossReferences = append(s.entry.CrossReferences, target)
					if phrase := strings.TrimSpace(lemma); phrase != "" {
						s.entry.Phrases = append(s.entry.Phrases, entryir.PhraseEntry{Phrase: phrase, Definition: "另见 " + target})
					}
					current, parent = nil, nil
					continue
				}
			}
			if strings.HasPrefix(item.Definition, "[NOTE]") {
				s.entry.UsageNotes = append(s.entry.UsageNotes, entryir.Section{Title: "Note", Body: strings.TrimSpace(strings.TrimPrefix(item.Definition+" "+item.Translation, "[NOTE]"))})
				continue
			}
			if parent != nil {
				parent.Subsenses = append(parent.Subsenses, item)
				current = &parent.Subsenses[len(parent.Subsenses)-1]
			} else {
				part.Senses = append(part.Senses, item)
				current = &part.Senses[len(part.Senses)-1]
			}
		case classTokenMatches(row, []string{"LJ"}) && current != nil && textAt(row, ".LY") != "":
			if len(current.Examples) < s.opts.MaxExamplesPerSense {
				current.Examples = append(current.Examples, entryir.Example{Text: textAt(row, ".LY"), Translation: textAt(row, ".LS")})
			}
		case classTokenMatches(row, []string{"GZ"}):
			if strings.HasPrefix(text, "[G]") && current != nil {
				current.Grammar = Normalize(current.Grammar + " " + strings.TrimPrefix(text, "[G]"))
				continue
			}
			// A bold subentry immediately followed by a numbered gloss
			// heads that gloss and the subsequent senses. In a thesaurus
			// the same row class can instead carry a labelled word list.
			if next := followingElement(row); next != nil && classTokenMatches(next, []string{"JX"}) && textAt(row, ".bold") == text && !strings.HasPrefix(text, "[") {
				part.Senses = append(part.Senses, entryir.Sense{Definition: text, Rule: rule, Confidence: .9})
				parent = &part.Senses[len(part.Senses)-1]
				current = nil
				continue
			}
			if label, words, ok := strings.Cut(text, ":"); ok {
				fields := strings.Fields(label)
				if len(fields) > 0 {
					switch ClassifySemanticLabel(fields[0]) {
					case LabelSynonyms:
						s.entry.Synonyms = append(s.entry.Synonyms, splitList(words)...)
						continue
					case LabelAntonyms:
						s.entry.Antonyms = append(s.entry.Antonyms, splitList(words)...)
						continue
					}
				}
			}
			s.entry.Sections = append(s.entry.Sections, entryir.Section{Title: "Note", Body: text})
		default:
			s.entry.Sections = append(s.entry.Sections, entryir.Section{Title: "Note", Body: text})
		}
	}
	if len(part.Senses) > 0 {
		s.appendPart(part)
	}
}
