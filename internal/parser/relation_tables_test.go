package parser

import (
	"slices"
	"strings"
	"testing"
)

func TestThesaurusGlossColumnsUseLinkBoundaries(t *testing.T) {
	e, err := Parse([]byte(`<table><tr><th>意義素</th><th>類語</th></tr>
		<tr><td>to see clearly</td><td><a>read</a>・<a>make out</a>・<a>re-read</a></td></tr>
		<tr><td>to perform</td><td>act ・ <a>cross・over</a> ・ enact</td></tr></table>`), Options{Headword: "read"})
	if err != nil {
		t.Fatal(err)
	}
	if len(e.Parts) != 1 || e.SenseCount() != 2 {
		t.Fatalf("expected two thesaurus senses: %+v", e.Parts)
	}
	first, second := e.Parts[0].Senses[0], e.Parts[0].Senses[1]
	if first.Definition != "to see clearly" || !slices.Equal(first.Synonyms, []string{"make out", "re-read"}) || !slices.Equal(second.Synonyms, []string{"act", "cross・over", "enact"}) {
		t.Fatalf("sense relations: %+v", e.Parts)
	}
}

func TestParallelRelationRowsKeepEachWordsExplanation(t *testing.T) {
	raw := `<div><p>1.</p><div><table><tr><td>Antonyms</td><td>cold</td><td>⇔</td><td>hot</td></tr>
		<tr><td>Meaning</td><td>low temperature</td><td></td><td>high temperature</td></tr>
		<tr><td>Synonyms</td><td>chilly</td><td></td><td>heated</td></tr></table></div></div>`
	e, err := Parse([]byte(raw), Options{Headword: "hot"})
	if err != nil {
		t.Fatal(err)
	}
	if e.SenseCount() != 1 || len(e.Sections) != 1 {
		t.Fatalf("entry = %+v", e)
	}
	s := e.Parts[0].Senses[0]
	if s.Number != "1" || s.Definition != "high temperature" || !slices.Equal(s.Synonyms, []string{"heated"}) || !slices.Equal(s.Antonyms, []string{"cold"}) {
		t.Fatalf("right-hand headword = %+v", s)
	}
	if e.Sections[0].Title != "cold" || !strings.Contains(e.Sections[0].Body, "low temperature") || !strings.Contains(e.Sections[0].Body, "chilly") {
		t.Fatalf("counterpart notes = %+v", e.Sections)
	}
	for _, other := range []string{strings.Replace(raw, "Synonyms", "Footnote", 1), strings.Replace(raw, "hot", "unrelated", 1)} {
		e, err := Parse([]byte(other), Options{Headword: "hot"})
		if err != nil {
			t.Fatal(err)
		}
		for _, p := range e.Parts {
			for _, s := range p.Senses {
				if s.Rule == "generic:relationTable" {
					t.Fatal("unrelated or unsupported table was claimed")
				}
			}
		}
	}
}
