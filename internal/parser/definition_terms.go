package parser

import (
	"strings"

	"github.com/wakewon/bob-plugin-mdict/internal/entryir"
	"golang.org/x/net/html"
)

// Some bilingual templates put the word class in a definition term. Each
// description then opens with its gloss as a heading and lists paired example
// paragraphs underneath it. Read this before secondary section headings can
// detach the examples from the meaning they illustrate.
func (s *parseState) parseLexicalDefinitionLists() {
	for _, list := range QueryAllNested(s.doc, ParseSelector("dl")) {
		parts := s.lexicalListParts(list)
		if len(parts) == 0 {
			continue
		}
		for _, part := range parts {
			s.appendPart(part)
		}
		list.Parent.RemoveChild(list)
	}
}

func (s *parseState) lexicalListParts(list *html.Node) []entryir.Part {
	const rule = "generic:definitionTerm"
	var parts []entryir.Part
	for child := list.FirstChild; child != nil; child = child.NextSibling {
		if isLayoutWhitespace(child) {
			continue
		}
		if child.Type != html.ElementNode {
			return nil
		}
		switch child.Data {
		case "dt":
			term := s.anyText(child)
			label := term
			if prefix, suffix, found := strings.Cut(term, "/"); found && strings.HasSuffix(suffix, "/") && strings.Count(suffix, "/") == 1 {
				label = prefix
			}
			pos := posCanonical[strings.ToLower(posCleanRe.ReplaceAllString(label, ""))]
			if pos == "" && term != "" {
				return nil
			}
			if len(parts) > 0 && len(parts[len(parts)-1].Senses) == 0 {
				return nil
			}
			parts = append(parts, entryir.Part{POS: pos, Rule: rule, Confidence: .85})
		case "dd":
			if len(parts) == 0 {
				return nil
			}
			part := &parts[len(parts)-1]
			sense, ok := s.lexicalDescription(child, part.POS)
			if !ok {
				return nil
			}
			sense.Rule = rule
			sense.Confidence = .85
			part.Senses = append(part.Senses, sense)
		default:
			return nil
		}
	}
	if len(parts) == 0 || len(parts[len(parts)-1].Senses) == 0 {
		return nil
	}
	return parts
}

func isLayoutWhitespace(node *html.Node) bool {
	return node.Type == html.CommentNode || (node.Type == html.TextNode && strings.TrimSpace(node.Data) == "")
}

func (s *parseState) lexicalDescription(node *html.Node, pos string) (entryir.Sense, bool) {
	var sense entryir.Sense
	var heading *html.Node

	for child := node.FirstChild; child != nil; child = child.NextSibling {
		if isLayoutWhitespace(child) {
			continue
		}
		if child.Type != html.ElementNode {
			return sense, false
		}
		if heading == nil {
			switch child.Data {
			case "h2", "h3", "h4", "h5", "h6":
				heading = child
			default:
				return sense, false
			}
			continue
		}
		switch child.Data {
		case "p":
			extra := s.anyText(child)
			if extra != "" {
				label, _, found := strings.Cut(strings.ReplaceAll(extra, "：", ":"), ":")
				if !found || ClassifySemanticLabel(label) != LabelCollocations {
					return sense, false
				}
				sense.Patterns = append(sense.Patterns, extra)
			}
		case "ul", "ol":
			for item := child.FirstChild; item != nil; item = item.NextSibling {
				if isLayoutWhitespace(item) {
					continue
				}
				if item.Type != html.ElementNode || item.Data != "li" {
					return sense, false
				}
				source, target, ok := s.pairedExampleParagraphs(item)
				if !ok {
					return sense, false
				}
				if len(sense.Examples) < s.opts.MaxExamplesPerSense {
					sense.Examples = append(sense.Examples, entryir.Example{Text: source, Translation: target, Audio: s.resolveAudioFrom(item, audioAttrs)})
				}
			}
		default:
			return sense, false
		}
	}
	paired := len(sense.Examples) > 0
	if heading == nil || (!paired && pos == "") {
		return sense, false
	}
	sense.Definition, sense.Translation = s.splitTranslation(heading)
	if sense.Definition == "" && sense.Translation == "" {
		return sense, false
	}
	if paired && sense.Translation == "" && s.entryScript.opposite() != scriptUnknown {
		// The example pair establishes a bilingual layout. A short gloss
		// in its heading can fall below the ordinary prose heuristic.
		own, target, ok := s.scriptRuns(sense.Definition)
		if ok && len([]rune(own)) >= 2 && len([]rune(target)) >= 2 {
			sense.Definition, sense.Translation = own, target
		} else if dominantScript(sense.Definition) == s.entryScript.opposite() {
			sense.Definition, sense.Translation = "", sense.Definition
		}
	}
	return sense, true
}
