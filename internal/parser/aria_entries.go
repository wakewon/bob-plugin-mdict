package parser

import (
	"strconv"
	"strings"
	"unicode"

	"github.com/wakewon/bob-plugin-mdict/internal/entryir"
	"golang.org/x/net/html"
)

// A lexical tab names a word class. Its panel contains a second set of tabs:
// the gloss is the tab label and its panel contains the examples. Relate the
// elements by their ARIA IDs; their positions in the document may differ.
type LexicalTab struct {
	Label, Panel *html.Node
	pos          string
	Senses       []LexicalTabSense
}

type LexicalTabSense struct {
	Label, Panel *html.Node
	examples     []entryir.Example
}

var (
	ariaTab      = ParseSelector("[role=tab][aria-controls]")
	ariaGloss    = ParseSelector(".trans, .translation, .example-translation, .sentence_t")
	ariaExamples = ParseSelector(".example, .sentence, .citation")
)

// LexicalTabs returns the same controlled panels to the structured parser and
// the HTML renderer. A nested list of tabs alone does not identify a dictionary.
func LexicalTabs(root *html.Node) []LexicalTab {
	tabs := QueryAllNested(root, ariaTab)
	if len(tabs) == 0 {
		return nil
	}
	byID := make(map[string]*html.Node)
	Walk(root, func(n *html.Node) bool {
		if id := Attr(n, "id"); id != "" {
			if _, duplicate := byID[id]; duplicate {
				byID[id] = nil
			} else {
				byID[id] = n
			}
		}
		return true
	})
	var groups []LexicalTab
	reading := hasReadingHeading(root)
	for _, outer := range tabs {
		if byID[Attr(outer, "id")] != outer || closestRole(outer, "tabpanel") != nil {
			continue
		}
		panel := byID[Attr(outer, "aria-controls")]
		if Attr(panel, "role") != "tabpanel" || Attr(panel, "aria-labelledby") != Attr(outer, "id") || closestRole(outer, "tablist") == nil {
			continue
		}
		// An entire hidden region may contain a duplicate language variant.
		// Only the linked panel itself is allowed to start collapsed.
		if closestRole(panel, "tab") != nil || hiddenContainer(panel) {
			continue
		}
		label := Text(outer, TextOptions{SkipHidden: true})
		pos := lexicalTabPOS(label)
		if label != "" && pos == "" {
			continue
		}
		group := LexicalTab{Label: outer, Panel: panel, pos: pos}
		paired := false
		for _, heading := range QueryAll(panel, ariaTab) {
			list := closestRole(heading, "tablist")
			if closestRole(heading, "tabpanel") != panel || list == nil || closestRole(list, "tabpanel") != panel {
				continue
			}
			text := Text(heading, TextOptions{SkipHidden: true})
			if text == "" {
				continue
			}
			item := LexicalTabSense{Label: heading, Panel: byID[Attr(heading, "aria-controls")]}
			if item.Panel == nil && Attr(heading, "aria-expanded") == "" {
				continue
			}
			if item.Panel != nil {
				owner := byID[Attr(item.Panel, "aria-labelledby")]
				if Attr(item.Panel, "role") != "tabpanel" || closestRole(item.Panel, "tabpanel") != panel || closestRole(item.Panel, "tab") != nil ||
					owner == nil || (owner != heading && closestRole(owner, "tab") != heading) {
					continue
				}
				rows := make(map[*html.Node]struct{})
				for _, row := range QueryAll(item.Panel, ariaExamples) {
					if example, ok := lexicalExamplePair(row); ok {
						item.examples = append(item.examples, example)
						rows[row] = struct{}{}
					}
				}
				// A panel containing additional text can have notes or a
				// different role. Leave it intact for the ordinary reader.
				if Text(item.Panel, TextOptions{SkipHidden: true, SkipNodes: rows}) != "" {
					continue
				}
				paired = paired || len(item.examples) > 0
			}
			group.Senses = append(group.Senses, item)
		}
		if len(group.Senses) > 0 && (pos != "" || paired || reading) {
			groups = append(groups, group)
		}
	}
	return groups
}

func closestRole(node *html.Node, role string) *html.Node {
	for p := node.Parent; p != nil; p = p.Parent {
		if Attr(p, "role") == role {
			return p
		}
	}
	return nil
}

// Japanese learner's dictionaries often print a headword followed by its
// kana reading in lenticular brackets, even where there is no word class.
func hasReadingHeading(root *html.Node) bool {
	head := Query(root, ParseSelector("h1, h2, h3"))
	title := Text(head, TextOptions{SkipHidden: true})
	word, reading, ok := strings.Cut(title, "【")
	return ok && word != "" && strings.HasSuffix(reading, "】") && strings.IndexFunc(reading, isKana) >= 0
}

func isKana(r rune) bool { return unicode.In(r, unicode.Hiragana, unicode.Katakana) }

func hiddenContainer(panel *html.Node) bool {
	for p := panel.Parent; p != nil; p = p.Parent {
		if _, hidden := AttrOK(p, "hidden"); hidden || hiddenByStyle(p) {
			return true
		}
	}
	return false
}

// Word-class tabs may name a Japanese conjugation class alongside the POS.
// Keep such compound labels verbatim rather than losing the extra information.
func lexicalTabPOS(label string) string {
	if pos := posCanonical[strings.ToLower(posCleanRe.ReplaceAllString(label, ""))]; pos != "" {
		return pos
	}
	if pos := chinesePOSLabels[label]; pos != "" {
		return pos
	}
	tokens := strings.FieldsFunc(label, func(r rune) bool { return r == '・' || r == '·' })
	if len(tokens) == 0 {
		return ""
	}
	for _, token := range tokens {
		if chinesePOSLabels[token] != "" {
			continue
		}
		switch token {
		case "一类", "二类", "三类", "他", "他动", "自动", "自他", "自サ", "他サ", "サ変他", "他五",
			"動", "名詞", "形动", "助动", "感", "接续", "接助", "接头", "接尾", "惯用语", "熟语", "谚语", "俗语":
		default:
			return ""
		}
	}
	return label
}

func lexicalExamplePair(row *html.Node) (entryir.Example, bool) {
	translation := Query(row, ariaGloss)
	if translation == nil {
		return entryir.Example{}, false
	}
	source := Text(row, TextOptions{SkipHidden: true, SkipNodes: map[*html.Node]struct{}{translation: {}}})
	target := Text(translation, TextOptions{SkipHidden: true})
	return entryir.Example{Text: source, Translation: target}, source != "" && target != ""
}

func (s *parseState) parseGroupedDefinitions() {
	if s.profile != nil {
		return
	}
	s.parseStaticDefinitionRows()
	const rule = "generic:lexicalTabs"
	for _, tab := range LexicalTabs(s.doc) {
		part := entryir.Part{POS: tab.pos, Rule: rule, Confidence: .9}
		for _, item := range tab.Senses {
			part.Senses = append(part.Senses, s.groupedSense(rule, item.Label, item.examples))
			item.Label.Parent.RemoveChild(item.Label)
			if item.Panel != nil {
				item.Panel.Parent.RemoveChild(item.Panel)
			}
		}
		s.appendPart(part)
		tab.Label.Parent.RemoveChild(tab.Label)
	}
}

func (s *parseState) groupedSense(rule string, heading *html.Node, examples []entryir.Example) entryir.Sense {
	text := Text(heading, TextOptions{SkipHidden: true})
	sense := entryir.Sense{Definition: text, Examples: examples[:min(len(examples), s.opts.MaxExamplesPerSense)], Rule: rule, Confidence: .9}
	if before, inside, ok := trailingJapaneseGloss(text); ok {
		sense.Definition, sense.Translation = inside, before
	}
	return sense
}

// The static layout pairs the same fields as the accordion: a word-class
// title followed by one or more named definitions and translated examples.
func (s *parseState) parseStaticDefinitionRows() {
	definitions := ParseSelector(".explanation, .definition, .meaning")
	groups := QueryAllNested(s.doc, definitions)
	if len(groups) == 0 {
		return
	}
	reading := hasReadingHeading(s.doc)
	seen := make(map[*html.Node]bool)
	for _, definition := range groups {
		group := definition.Parent
		if group == nil || group.Parent == nil || seen[group] || hiddenByStyle(group) || hiddenContainer(group) {
			continue
		}
		seen[group] = true
		first := group.FirstChild
		for first != nil && isLayoutWhitespace(first) {
			first = first.NextSibling
		}
		if first == nil || first.Type != html.ElementNode || followingElement(first) != definition ||
			!ParseSelector("h2, h3, h4, .pos, [class$=_title], [class$=-title]").Matches(first) {
			continue
		}
		label := s.textOf(first)
		pos := lexicalTabPOS(label)
		if pos == "" && (label != "" || !reading) {
			continue
		}
		const rule = "generic:labelledDefinitions"
		part := entryir.Part{POS: pos, Rule: rule, Confidence: .9}
		var heading *html.Node
		var examples []entryir.Example
		valid := true
		for child := definition; child != nil; child = child.NextSibling {
			if isLayoutWhitespace(child) {
				continue
			}
			if child.Type != html.ElementNode || hiddenByStyle(child) {
				valid = false
				break
			}
			if definitions.Matches(child) && s.textOf(child) != "" {
				if heading != nil {
					part.Senses = append(part.Senses, s.groupedSense(rule, heading, examples))
				}
				heading, examples = child, nil
			} else if ariaExamples.Matches(child) {
				example, paired := lexicalExamplePair(child)
				if paired {
					example.Audio = s.resolveAudioFrom(child, audioAttrs)
					examples = append(examples, example)
					continue
				}
				valid = false
				break
			} else {
				valid = false
				break
			}
		}
		if valid && heading != nil {
			part.Senses = append(part.Senses, s.groupedSense(rule, heading, examples))
			// Preserve the ordinal the generic definition-run parser gives
			// each repeated heading of an unnumbered multi-sense entry.
			if len(part.Senses) > 1 {
				for i := range part.Senses {
					part.Senses[i].Number = strconv.Itoa(i + 1)
				}
			}
			s.appendPart(part)
			group.Parent.RemoveChild(group)
		}
	}
}

// A trailing Japanese explanation often follows its Chinese translation in
// parentheses. Keep the printed text intact when the language is ambiguous.
func trailingJapaneseGloss(text string) (string, string, bool) {
	trimmed := strings.TrimRight(text, "。")
	start := strings.LastIndex(trimmed, "（")
	if start <= 0 || !strings.HasSuffix(trimmed, "）") {
		return "", "", false
	}
	first, last := strings.TrimSpace(trimmed[:start]), strings.TrimSuffix(trimmed[start+len("（"):], "）")
	hasHan := strings.IndexFunc(first, func(r rune) bool { return unicode.Is(unicode.Han, r) }) >= 0
	return first, last, hasHan && strings.IndexFunc(first, isKana) < 0 && strings.IndexFunc(last, isKana) >= 0
}
