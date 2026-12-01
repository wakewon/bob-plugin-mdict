package parser

import (
	"strings"
	"testing"
)

func TestDefinitionTermPairsWithAndWithoutClassNames(t *testing.T) {
	for _, pair := range []struct{ left, right string }{
		{`lang="en"`, `lang="de"`},
		{`class="line-from active"`, `class="line-to"`},
	} {
		raw := `<h2>Readings</h2><dl><dt>v. <span>/riːd/</span></dt><dd><h3>interpret written signs</h3><p>Collocations: with care</p><ul><li><p ` + pair.left + `>We scan the text.</p><p ` + pair.right + `>Wir lesen den Text.</p></li></ul></dd>
		<dt>n.</dt><dd><h3>a short spell of reading</h3></dd></dl>`
		e, err := Parse([]byte(raw), Options{Headword: "read"})
		if err != nil {
			t.Fatal(err)
		}
		if len(e.Parts) != 2 || e.Parts[0].POS != "verb" || e.Parts[1].POS != "noun" {
			t.Fatalf("parts: %+v", e.Parts)
		}
		s := e.Parts[0].Senses[0]
		if s.Definition != "interpret written signs" || len(s.Examples) != 1 || s.Examples[0].Translation != "Wir lesen den Text." || len(s.Patterns) != 1 {
			t.Fatalf("sense: %+v", s)
		}
	}
}

func TestDefinitionTermPreservesUnrecognisedList(t *testing.T) {
	raw := `<dl><dt>n.</dt><dd><h3>one part</h3></dd><dt>Further reading</dt><dd>other material</dd></dl>`
	e, err := Parse([]byte(raw), Options{Headword: "item"})
	if err != nil {
		t.Fatal(err)
	}
	for _, p := range e.Parts {
		if p.Rule == "generic:definitionTerm" {
			t.Fatal("partially consumed a mixed definition list")
		}
	}
	var text strings.Builder
	for _, p := range e.Parts {
		for _, s := range p.Senses {
			text.WriteString(s.Definition)
		}
	}
	for _, section := range e.Sections {
		text.WriteString(section.Title + section.Body)
	}
	if !strings.Contains(text.String(), "other material") {
		t.Fatal("lost remaining description")
	}
}

func TestDefinitionTermLeavesCompoundLabelsIntact(t *testing.T) {
	e, err := Parse([]byte(`<dl><dt>noun / verb</dt><dd><h3>an illustration</h3></dd></dl>`), Options{Headword: "sketch"})
	if err != nil {
		t.Fatal(err)
	}
	for _, part := range e.Parts {
		if part.Rule == "generic:definitionTerm" {
			t.Fatalf("misread compound POS as %q", part.POS)
		}
	}
}

func TestShortBilingualHeadingInDefinitionList(t *testing.T) {
	e, err := Parse([]byte(`<dl><dt>v.</dt><dd><h3>描线to trace</h3><ul><li><p>描线。</p><p>Trace it.</p></li></ul></dd></dl>`), Options{Headword: "描"})
	if err != nil || len(e.Parts) != 1 {
		t.Fatalf("%+v %v", e, err)
	}
	sense := e.Parts[0].Senses[0]
	if sense.Definition != "描线" || sense.Translation != "to trace" {
		t.Fatalf("short bilingual gloss: %+v", sense)
	}
}
