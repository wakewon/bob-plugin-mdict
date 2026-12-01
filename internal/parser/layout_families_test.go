package parser_test

import (
	"strings"
	"testing"

	"github.com/wakewon/bob-plugin-mdict/internal/parser"
	"github.com/wakewon/bob-plugin-mdict/internal/profiles"
)

func TestPOSHeadingScopesListsAndParallelExamples(t *testing.T) {
	raw := `<h1>甲</h1><h3>[名] [天文]</h3><ol><li><i>1</i><p>red star</p>
		<p>参见：星图；星系</p><aside class="citation"><p>双星</p><p>Twin stars</p></aside></li></ol>
		<h3>verb</h3><ol><li>to shine</li></ol>
		<h4>Supplement</h4><ol class="info-list"><li>A separate note</li></ol>`
	e, err := parser.Parse([]byte(raw), parser.Options{Headword: "甲"})
	if err != nil || len(e.Parts) != 2 || len(e.Sections) != 1 {
		t.Fatalf("headed groups = %+v, %v", e, err)
	}
	s := e.Parts[0].Senses[0]
	if e.Parts[0].POS != "noun" || e.Parts[1].POS != "verb" || s.Number != "1" ||
		s.Definition != "red star" || len(s.Labels) != 1 || s.Labels[0] != "天文" ||
		len(s.Examples) != 1 || s.Examples[0].Text != "双星" || s.Examples[0].Translation != "Twin stars" ||
		strings.Join(e.CrossReferences, ",") != "星图,星系" || e.Sections[0].Title != "Supplement" {
		t.Fatalf("list fields: %+v", e)
	}
}

func TestAnchoredTableSensesAndPhrases(t *testing.T) {
	raw := `<h1 class="hw">Wex<sup>2</sup> ★★</h1><span class="pos">noun</span><table>
		<tr><td><a href="#meaning_1">1</a></td><td>abbreviated menu</td></tr>
		<tr><td><a id="meaning_1">1</a></td><td>a small lamp 灯具</td></tr>
		<tr name="exampleRow"><td></td><td>Use the lamp.</td></tr>
		<tr><td></td><td><table><tr><td>1a</td><td>a portable lamp 便携灯</td></tr>
		<tr name="exampleRow"><td></td><td>Carry the lamp.</td></tr></table></td></tr>
		<tr><td colspan="2">PHRASES</td></tr>
		<tr><td><a id="phrase_1">-</a></td><td>light a wex</td></tr>
		<tr><td></td><td>to brighten a room</td></tr>
		<tr name="exampleRow"><td></td><td>Light one now.</td></tr></table>`
	e, err := parser.Parse([]byte(raw), parser.Options{Headword: "wex"})
	if err != nil || e.Headword != "Wex" || len(e.Parts) != 1 || len(e.Parts[0].Senses) != 1 || len(e.Phrases) != 1 {
		t.Fatalf("entry = %+v, %v", e, err)
	}
	s := e.Parts[0].Senses[0]
	if s.Definition != "a small lamp" || len(s.Examples) != 1 || len(s.Subsenses) != 1 ||
		s.Subsenses[0].Number != "1a" || len(s.Subsenses[0].Examples) != 1 || s.Subsenses[0].Examples[0].Text != "Carry the lamp." {
		t.Fatalf("sense rows = %+v", s)
	}
	p := e.Phrases[0]
	if p.Phrase != "light a wex" || p.Definition != "to brighten a room" || len(p.Examples) != 1 {
		t.Fatalf("phrase rows = %+v", p)
	}
}

func TestPrintArticleKeepsExampleAndInlineEmphasisDistinct(t *testing.T) {
	raw := `<section role="article"><header class="subheading"><span class="eSynop"><i><span class="bodyi">verb trans</span></i></span></header>
		<article class="main_content_text"><div class="sect1"><div class="sect2"><span class="sHead">1</span>
		<div class="sect3"><span class="sHead2">a</span><p>to <i>gently</i> shape clay</p><p><i>Shape this bowl</i>.</p></div></div></div></article></section>`
	e, err := parser.Parse([]byte(raw), parser.Options{Headword: "wex", Profile: profiles.ByID("sectioned-print-article")})
	if err != nil || len(e.Parts) != 1 || e.Parts[0].POS != "transitive verb" || len(e.Parts[0].Senses[0].Subsenses) != 1 {
		t.Fatalf("hierarchy = %+v, %v", e, err)
	}
	sub := e.Parts[0].Senses[0].Subsenses[0]
	if sub.Number != "a" || sub.Definition != "to gently shape clay" || len(sub.Examples) != 1 || sub.Examples[0].Text != "Shape this bowl" {
		t.Fatalf("printed example = %+v", sub)
	}
}

func TestProfilePreservesLexicalSpacingAndGrammarScope(t *testing.T) {
	raw := `<article><div class="lemma">sun<span>rise</span> bell</div><div class="ipa">s<span>ʌ</span>n raɪz</div>
		<section class="part"><b class="pos">noun</b><div class="sense"><span class="gram">plural only</span><p>metal bells</p></div>
		<div class="sense"><p>morning chime</p></div></section></article>`
	profile := &parser.Profile{Headword: []string{".lemma"}, Pronunciation: []parser.PronunciationRule{{Selector: []string{".ipa"}}},
		PartBlock: []string{".part"}, POS: []string{".pos"}, Sense: []string{".sense"}, Grammar: []string{".gram"}, Definition: []string{"p"}}
	e, err := parser.Parse([]byte(raw), parser.Options{Profile: profile})
	if err != nil || e.Headword != "sunrise bell" || len(e.Pronunciations) != 1 || e.Pronunciations[0].IPA != "sʌn raɪz" ||
		len(e.Parts) != 1 || len(e.Parts[0].Senses) != 2 || e.Parts[0].Grammar != "" || e.Parts[0].Senses[0].Grammar != "plural only" || e.Parts[0].Senses[1].Grammar != "" {
		t.Fatalf("profile fields = %+v, %v", e, err)
	}
}

func TestBilingualUsageDefinitionsAndReferenceLabels(t *testing.T) {
	raw := `<div class="h-g"><span class="h">wex</span><div class="ei-g">
		<a class="fayin" href="sound://us/wex.mp3"><span class="phon-us">wɛks</span></a></div></div>
		<div class="p-g"><div class="pos-g"><span class="pos">adjective</span></div>
		<div class="def-g"><span class="ud">lit from within<span class="oalecd8e_chn">从内部发光的</span></span></div>
		<div class="xr-g">compare <a href="entry://wax">wax</a></div>
		<div class="xr-g">luminous</div></div>`
	e, err := parser.Parse([]byte(raw), parser.Options{Headword: "wex", Profile: profiles.ByID("oald8")})
	if err != nil || len(e.Parts) != 1 || len(e.Parts[0].Senses) != 1 || len(e.Pronunciations) != 1 {
		t.Fatalf("usage definition = %+v, %v", e, err)
	}
	s := e.Parts[0].Senses[0]
	if s.Definition != "lit from within" || s.Translation != "从内部发光的" ||
		e.Pronunciations[0].IPA != "wɛks" || e.Pronunciations[0].IPARegion != "us" ||
		strings.Join(s.Synonyms, ",") != "luminous" || strings.Join(e.CrossReferences, ",") != "wax" {
		t.Fatalf("definition, reference or pronunciation = %+v", e)
	}
}

func TestSeparateProfileNumbersPreserveDefinitionPrefixes(t *testing.T) {
	raw := `<section role="article"><span class="eSynop"><i><span class="bodyi">noun</span></i></span>
		<div class="sect1"><div class="sect2"><span class="sHead">1</span><p>100 metres from shore</p>
		<div class="sect3"><span class="sHead2">a</span><p>a small opening</p></div>
		<div class="sect3"><span class="sHead2">b</span><p>bright water</p></div></div></div></section>`
	e, err := parser.Parse([]byte(raw), parser.Options{Headword: "wex", Profile: profiles.ByID("sectioned-print-article")})
	if err != nil || len(e.Parts) != 1 || len(e.Parts[0].Senses) != 1 {
		t.Fatalf("profile groups = %+v, %v", e, err)
	}
	s := e.Parts[0].Senses[0]
	if s.Number != "1" || s.Definition != "100 metres from shore" || len(s.Subsenses) != 2 ||
		s.Subsenses[0].Number != "a" || s.Subsenses[0].Definition != "a small opening" ||
		s.Subsenses[1].Number != "b" || s.Subsenses[1].Definition != "bright water" {
		t.Fatalf("profile marker consumed definition text: %+v", s)
	}
}

func TestGenericNumbersPreserveQuantities(t *testing.T) {
	for _, tc := range []struct{ name, markup, first, second string }{
		{"detached markers", `<div><b>1</b>100 metres</div><div><b>2</b>2.5 litres</div>`, "100 metres", "2.5 litres"},
		{"marked definition", `<div class="sense"><b class="num">1</b><p class="def">100 metres</p></div><div class="sense"><b class="num">2</b>2 minutes</div>`, "100 metres", "2 minutes"},
		{"implicit list counters", `<ol><li>100 metres</li><li>2.5 litres</li></ol>`, "100 metres", "2.5 litres"},
		{"inline ordinal before a quantity", `<div>1. 100 metres</div><div>2. 2 litres</div>`, "100 metres", "2 litres"},
		{"quantity without a marker", `<div class="sense">100 grams</div><div class="sense">2.5 hours</div>`, "100 grams", "2.5 hours"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			e, err := parser.Parse([]byte(tc.markup), parser.Options{Headword: "wex"})
			if err != nil || len(e.Parts) != 1 || len(e.Parts[0].Senses) != 2 {
				t.Fatalf("parts = %+v, %v", e, err)
			}
			senses := e.Parts[0].Senses
			if senses[0].Definition != tc.first || senses[1].Definition != tc.second {
				t.Fatalf("quantity changed: %+v", senses)
			}
		})
	}
}
