package parser

import (
	"strings"

	"github.com/wakewon/bob-plugin-mdict/internal/entryir"
	"golang.org/x/net/html"
)

// Thesauri commonly print either a meaning and its related words per row,
// or an explicit comparison of two words with parallel notes underneath.
func (s *parseState) parseRelationTables() {
	for _, table := range QueryAllNested(s.doc, ParseSelector("table")) {
		if Query(table, ParseSelector("table")) != nil || Query(table, ParseSelector("caption, img, object")) != nil {
			continue
		}
		rows := QueryAll(table, ParseSelector("tr"))
		if len(rows) == 0 {
			continue
		}
		first := rowCells(rows[0])
		var senses []entryir.Sense
		switch len(first) {
		case 2:
			if first[0].Data == "th" && first[1].Data == "th" && isMeaningLabel(s.textOf(first[0])) {
				senses = s.glossRelationRows(rows[1:], tableRelationLabel(s.textOf(first[1])))
			}
		case 4:
			sense, note, ok := s.wordComparison(first, rows[1:])
			if ok {
				senses = []entryir.Sense{sense}
				if note.Body != "" {
					s.entry.Sections = append(s.entry.Sections, note)
				}
			}
		}
		if len(senses) == 0 {
			continue
		}
		for i := range senses {
			senses[i].Rule = "generic:relationTable"
			senses[i].Confidence = .9
		}
		parent := table.Parent
		parent.RemoveChild(table)
		// A print number often sits in its own cell outside the table.
		// It belongs to the comparison, and is otherwise left as a
		// spurious paragraph after we detach the table.
		if len(senses) == 1 {
			for p := parent; p != nil && p != s.doc; p = p.Parent {
				text := s.textOf(p)
				if text == "" {
					continue
				}
				if marker, ok := markerOnly(text); ok && Query(p, ParseSelector("img, audio, object, a[href]")) == nil {
					senses[0].Number = marker.Text
					p.Parent.RemoveChild(p)
				}
				break
			}
		}
		s.appendPart(entryir.Part{Senses: senses, Rule: "generic:relationTable", Confidence: .9})
	}
}

func tableRelationLabel(label string) SemanticLabel {
	switch label {
	case "同义词", "同義詞", "近义词", "近義詞", "類語", "同義語", "同じ意味の言葉":
		return LabelSynonyms
	case "反义词", "反義詞", "対義語", "反対語", "対義語・反対語":
		return LabelAntonyms
	}
	return ClassifySemanticLabel(label)
}

func isMeaningLabel(label string) bool {
	switch strings.ToLower(label) {
	case "meaning", "definition", "sense", "意味", "意義素", "释义", "釋義", "词义", "詞義":
		return true
	}
	return false
}

func (s *parseState) glossRelationRows(rows []*html.Node, role SemanticLabel) []entryir.Sense {
	if role != LabelAntonyms && role != LabelSynonyms {
		return nil
	}
	var senses []entryir.Sense
	for _, row := range rows {
		cells := rowCells(row)
		if len(cells) != 2 {
			return nil
		}
		sense := entryir.Sense{Definition: s.textOf(cells[0])}
		if sense.Definition == "" || s.textOf(cells[1]) == "" {
			return nil
		}
		var terms []string
		// Preserve distinct adjacent anchors even when their text has no
		// delimiter. Otherwise retain punctuation and unlinked words.
		if allTermLinks(cells[1]) {
			for _, link := range QueryAll(cells[1], ParseSelector("a")) {
				terms = append(terms, s.textOf(link))
			}
		} else {
			// A spaced nakaguro separates list items. The same mark
			// without spaces also occurs inside Japanese compound words.
			terms = splitList(strings.ReplaceAll(s.textOf(cells[1]), " ・ ", "、"))
		}
		terms = s.otherTerms(terms)
		if role == LabelSynonyms {
			sense.Synonyms = terms
		} else {
			sense.Antonyms = terms
		}
		senses = append(senses, sense)
	}
	return senses
}

// Separators between links are typographical. Preserve punctuation inside
// an individual linked term and split only at its actual DOM boundary.
func allTermLinks(node *html.Node) bool {
	links := QueryAll(node, ParseSelector("a"))
	if len(links) == 0 {
		return false
	}
	skip := make(map[*html.Node]struct{}, len(links))
	for _, link := range links {
		skip[link] = struct{}{}
	}
	surrounding := Text(node, TextOptions{SkipHidden: true, SkipNodes: skip})
	return strings.Trim(surrounding, " \t\n,;|、，；・·") == ""
}

func (s *parseState) otherTerms(terms []string) []string {
	kept := terms[:0]
	for _, term := range terms {
		if term != "" && !strings.EqualFold(term, s.opts.Headword) {
			kept = append(kept, term)
		}
	}
	dedupeStrings(&kept)
	return kept
}

func (s *parseState) wordComparison(header, details []*html.Node) (entryir.Sense, entryir.Section, bool) {
	var sense entryir.Sense
	var note entryir.Section
	role := tableRelationLabel(s.textOf(header[0]))
	if role != LabelSynonyms && role != LabelAntonyms {
		return sense, note, false
	}
	switch s.textOf(header[2]) {
	case "⇔", "↔", "≈", "=":
	default:
		return sense, note, false
	}
	own, other := 1, 3
	if strings.EqualFold(s.textOf(header[3]), s.opts.Headword) {
		own, other = other, own
	}
	term := s.textOf(header[other])
	if s.opts.Headword == "" || !strings.EqualFold(s.textOf(header[own]), s.opts.Headword) || term == "" || strings.EqualFold(term, s.opts.Headword) {
		return sense, note, false
	}
	if role == LabelAntonyms {
		sense.Antonyms = []string{term}
	} else {
		sense.Synonyms = []string{term}
	}
	var notes []string
	for _, row := range details {
		cell := rowCells(row)
		if len(cell) != 4 || s.textOf(cell[2]) != "" {
			return sense, note, false
		}
		label, left, right := s.textOf(cell[0]), s.textOf(cell[own]), s.textOf(cell[other])
		switch {
		case isMeaningLabel(label):
			sense.Definition = strings.TrimSpace(sense.Definition + " " + left)
		case tableRelationLabel(label) == LabelSynonyms:
			sense.Synonyms = append(sense.Synonyms, s.otherTerms(splitList(left))...)
		default:
			return sense, note, false
		}
		if right != "" {
			notes = append(notes, label+" — "+right)
		}
	}
	note.Title, note.Body = term, strings.Join(notes, "\n")
	return sense, note, true
}
