package parser

import (
	"strings"

	"github.com/wakewon/bob-plugin-mdict/internal/entryir"
	"golang.org/x/net/html"
)

// Some dictionaries use a POS heading followed by a list, including a
// one-item list for an unambiguous word. No publisher class is necessary.
func (s *parseState) readHeadedList(heading *html.Node, title string) bool {
	label, qualifier := title, ""
	if strings.HasPrefix(title, "[") {
		if end := strings.Index(title, "]"); end >= 0 {
			label, qualifier = title[1:end], strings.TrimSpace(title[end+1:])
		}
	}
	pos := posCanonical[strings.ToLower(posCleanRe.ReplaceAllString(label, ""))]
	if short := chinesePOSLabels[label]; pos == "" && short != "" {
		pos = short
	}
	if pos == "" {
		return false
	}
	list := heading.NextSibling
	for list != nil && list.Type != html.ElementNode {
		list = list.NextSibling
	}
	if list == nil || list.Data != "ol" {
		return false
	}
	var senses []entryir.Sense
	for item := list.FirstChild; item != nil; item = item.NextSibling {
		if item.Type != html.ElementNode || item.Data != "li" {
			continue
		}
		// A visibly separate enumerator belongs in Number even when the
		// publisher omits the dot used by leadingNumber.
		marker, markNode, numbered := s.leadingMarkerElement(item)
		if numbered && markNode.Parent != nil {
			markNode.Parent.RemoveChild(markNode)
		}
		for _, paragraph := range QueryAll(item, ParseSelector("p")) {
			line := s.anyText(paragraph)
			if label, refs, ok := strings.Cut(strings.ReplaceAll(line, "：", ":"), ":"); ok && ClassifySemanticLabel(label) == LabelCrossReference {
				s.entry.CrossReferences = append(s.entry.CrossReferences, splitList(refs)...)
				paragraph.Parent.RemoveChild(paragraph)
			}
		}
		sense := s.genericSense(item, marker.Text)
		if sense.Definition == "" && sense.Translation == "" {
			continue
		}
		if qualifier != "" {
			sense.Labels = append(sense.Labels, strings.Trim(qualifier, "[]"))
		}
		sense.Rule = "generic:headedList"
		senses = append(senses, sense)
	}
	if len(senses) == 0 {
		return false
	}
	s.appendPart(entryir.Part{POS: pos, Senses: senses, Rule: "generic:headedList", Confidence: 0.9})
	heading.Parent.RemoveChild(heading)
	list.Parent.RemoveChild(list)
	return true
}

// These abbreviations identify a word class when occupying a heading. In the
// body of an entry they are ordinary Chinese words.
var chinesePOSLabels = map[string]string{
	"名": "noun", "动": "verb", "形": "adjective", "副": "adverb", "介": "preposition",
	"连": "conjunction", "代": "pronoun", "数": "number", "量": "量词", "助": "助词",
	"叹": "interjection", "拟声": "拟声词",
}

// Two adjacent paragraphs inside an example often pair the original with
// its translation. Their boundaries let us retain short phrases for which a
// script-only division of flat prose would have too little evidence.
func (s *parseState) splitExample(node *html.Node) (string, string) {
	if source, target, ok := s.pairedExampleParagraphs(node); ok {
		return source, target
	}
	return s.splitTranslation(node)
}

func (s *parseState) pairedExampleParagraphs(node *html.Node) (string, string, bool) {
	var paragraphs []*html.Node
	for child := node.FirstChild; child != nil; child = child.NextSibling {
		if isLayoutWhitespace(child) {
			continue
		}
		if child.Type != html.ElementNode || child.Data != "p" || len(paragraphs) == 2 {
			return "", "", false
		}
		paragraphs = append(paragraphs, child)
	}
	if len(paragraphs) != 2 {
		return "", "", false
	}
	left, right := paragraphs[0], paragraphs[1]
	source, target := s.anyText(left), s.anyText(right)
	if source == "" || target == "" {
		return "", "", false
	}
	// Explicit roles and different language tags also work when the two
	// languages use the same script.
	sourceLang, targetLang := Attr(left, "lang"), Attr(right, "lang")
	roles := false
	for class := range ClassSet(left) {
		prefix, from := strings.CutSuffix(class, "-from")
		if _, to := ClassSet(right)[prefix+"-to"]; from && to {
			roles = true
			break
		}
	}
	languages := sourceLang != "" && targetLang != "" && !strings.EqualFold(sourceLang, targetLang)
	scripts := s.entryScript.opposite() != scriptUnknown && dominantScript(source) == s.entryScript && dominantScript(target) == s.entryScript.opposite()
	return source, target, roles || languages || scripts
}
