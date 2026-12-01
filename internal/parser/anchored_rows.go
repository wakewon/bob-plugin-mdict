package parser

import (
	"regexp"
	"strings"

	"golang.org/x/net/html"

	"github.com/wakewon/bob-plugin-mdict/internal/entryir"
)

var senseAnchor = regexp.MustCompile(`(?i)^(sense|meaning|definition)[_-]?[0-9]+$`)
var letteredSubnumber = regexp.MustCompile(`^([0-9]+)[a-z]$`)

// Some converted print dictionaries put a sense destination in the first
// cell, its definition in the second, and labelled examples in later rows.
// The destination distinguishes these rows from a table of links *to* them.
func (s *parseState) anchoredRowSenses() []enumBlock {
	var blocks []enumBlock
	active := false
	var group *html.Node
	var major string
	for _, row := range QueryAllNested(s.doc, ParseSelector("tr")) {
		// A layout row containing another table has no lexical value of
		// its own. Its child rows follow in document order.
		if Query(row, ParseSelector("table")) != nil {
			continue
		}
		cells := rowCells(row)
		if len(cells) == 2 {
			number := Normalize(s.anyText(cells[0]))
			mark, numbered := markerOnly(number)
			anchor := Query(cells[0], ParseSelector("a[name], a[id]"))
			named := anchor != nil && (senseAnchor.MatchString(Attr(anchor, "name")) || senseAnchor.MatchString(Attr(anchor, "id")))
			sub := letteredSubnumber.FindStringSubmatch(number)
			if named || (active && ((numbered && row.Parent == group) || (sub != nil && sub[1] == major))) {
				if len(sub) > 0 {
					mark = enumMarker{Text: number, Parent: sub[1]}
				}
				if s.anyText(cells[1]) != "" {
					blocks = append(blocks, enumBlock{node: cells[1], marker: mark})
					if mark.Parent == "" {
						group, major = row.Parent, mark.Text
					}
					active = true
				}
				continue
			}
		}
		if active {
			example := rowExample(row)
			if example != nil {
				blocks[len(blocks)-1].examples = append(blocks[len(blocks)-1].examples, example)
			} else if Normalize(s.anyText(row)) != "" {
				active = false
			}
		}
	}
	return blocks
}

func rowCells(row *html.Node) []*html.Node {
	var cells []*html.Node
	for cell := row.FirstChild; cell != nil; cell = cell.NextSibling {
		if cell.Data == "td" || cell.Data == "th" {
			cells = append(cells, cell)
		}
	}
	return cells
}

func rowExample(row *html.Node) *html.Node {
	if n := Query(row, ParseSelector("[id=EXAMPLE], .example, .citation")); n != nil {
		return n
	}
	if strings.Contains(strings.ToLower(Attr(row, "name")), "example") {
		return row
	}
	return nil
}

var phraseAnchor = regexp.MustCompile(`(?i)^(phrase|idiom|phrasalverb)[_-]?[0-9]+$`)

// Within a phrases section, the marked row starts a phrase. Following rows
// hold definitions or examples and cannot serve as independent headwords.
func (s *parseState) tablePhrases(rows []*html.Node, role SemanticLabel) bool {
	if role != LabelPhrase && role != LabelIdiom && role != LabelPhrasalVerb {
		return false
	}
	var phrases []entryir.PhraseEntry
	for _, row := range rows {
		if row.Data != "tr" {
			return false
		}
		cells := rowCells(row)
		if len(cells) == 2 {
			anchor := Query(cells[0], ParseSelector("a[name], a[id]"))
			if anchor != nil && (phraseAnchor.MatchString(Attr(anchor, "name")) || phraseAnchor.MatchString(Attr(anchor, "id"))) {
				phrase := s.anyText(cells[1])
				if phrase == "" {
					return false
				}
				phrases = append(phrases, entryir.PhraseEntry{Phrase: phrase})
				continue
			}
		}
		if len(phrases) == 0 {
			return false
		}
		p := &phrases[len(phrases)-1]
		if example := rowExample(row); example != nil {
			if len(p.Examples) < s.opts.MaxExamplesPerSense {
				text, translation := s.splitExample(example)
				if text != "" {
					p.Examples = append(p.Examples, entryir.Example{Text: text, Translation: translation, Audio: s.resolveAudioFrom(example, audioAttrs)})
				}
			}
		} else if text := s.anyText(row); text != "" {
			p.Definition = strings.TrimSpace(p.Definition + " " + text)
		}
	}
	switch role {
	case LabelPhrase:
		s.entry.Phrases = append(s.entry.Phrases, phrases...)
	case LabelIdiom:
		s.entry.Idioms = append(s.entry.Idioms, phrases...)
	case LabelPhrasalVerb:
		s.entry.PhrasalVerbs = append(s.entry.PhrasalVerbs, phrases...)
	}
	return len(phrases) > 0
}
