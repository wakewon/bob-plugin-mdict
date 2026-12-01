package parser_test

import (
	"strings"
	"testing"

	"github.com/wakewon/bob-plugin-mdict/internal/htmlmd"
	"github.com/wakewon/bob-plugin-mdict/internal/parser"
)

// The active tab bar deliberately comes before both panels. The second panel
// and the examples for the first sense are collapsed. Its button, not its
// parent tab, supplies the accessible name of the example panel.
const lexicalTabs = `<h3>あさ</h3><div role="tablist">
<button role="tab" id="n" aria-controls="noun">名</button>
<button role="tab" id="v" aria-selected="false" aria-controls="verb">verb</button></div>
<div role="tabpanel" id="noun" aria-labelledby="n"><div role="tablist">
<div role="tab" aria-controls="ex" aria-expanded="false"><button id="gloss">早晨。（日の出のころ。）</button></div>
<div role="tabpanel" aria-labelledby="gloss" id="ex" style="display:none">
<div class="example"><p>朝になった。</p><p class="translation">天亮了。</p></div>
<div class="example"><p>朝の空。</p><p class="translation">早晨的天空。</p></div></div>
<div role="tab" aria-expanded="true" aria-controls="empty">a work shift</div></div></div>
<div role="tabpanel" hidden id="verb" aria-labelledby="v" style="display: none;"><div role="tablist">
<div role="tab" aria-expanded="true" id="gv" aria-controls="vex">to come early</div>
<div role="tabpanel" aria-labelledby="gv" id="vex"><div class="example"><p>Come early.</p><p class="trans">早点来。</p></div></div>
</div></div>`

func TestLexicalARIATabs(t *testing.T) {
	e, err := parser.Parse([]byte(lexicalTabs), parser.Options{Headword: "あさ", MaxExamplesPerSense: 1})
	if err != nil || len(e.Parts) != 2 || len(e.Parts[0].Senses) != 2 || len(e.Parts[1].Senses) != 1 {
		t.Fatalf("parts: %+v, err=%v", e, err)
	}
	n, v := e.Parts[0], e.Parts[1]
	sense := n.Senses[0]
	if n.POS != "noun" || sense.Definition != "日の出のころ。" || sense.Translation != "早晨。" ||
		len(sense.Examples) != 1 || sense.Examples[0].Text != "朝になった。" || sense.Examples[0].Translation != "天亮了。" ||
		n.Senses[1].Definition != "a work shift" || v.POS != "verb" || len(v.Senses[0].Examples) != 1 || v.Senses[0].Examples[0].Text != "Come early." {
		t.Fatalf("fields: %+v", e.Parts)
	}
}

func TestStaticLexicalARIATabs(t *testing.T) {
	md := htmlmd.Convert([]byte(lexicalTabs), htmlmd.Options{})
	var offset int
	for _, text := range []string{"あさ", "名", "早晨。", "朝になった。", "天亮了。", "朝の空。", "早晨的天空。", "a work shift", "verb", "to come early", "Come early.", "早点来。"} {
		i := strings.Index(md[offset:], text)
		if i < 0 {
			t.Fatalf("missing or misplaced %q in %q", text, md)
		}
		offset += i + len(text)
	}
}

func TestOtherTabsKeepTheirVisibility(t *testing.T) {
	for _, body := range []string{
		strings.ReplaceAll(lexicalTabs, ">名<", ">Preferences<"),
		strings.ReplaceAll(lexicalTabs, `aria-labelledby="n"`, `aria-labelledby="missing"`),
		"<section style='display:none'>" + lexicalTabs + "</section>",
	} {
		md := htmlmd.Convert([]byte(body), htmlmd.Options{})
		if strings.Contains(md, "天亮了。") {
			t.Fatalf("unrelated collapsed panel became visible: %s", md)
		}
		e, err := parser.Parse([]byte(body), parser.Options{Headword: "sample"})
		if err != nil {
			t.Fatal(err)
		}
		for _, p := range e.Parts {
			for _, s := range p.Senses {
				for _, ex := range s.Examples {
					if ex.Translation == "天亮了。" {
						t.Fatalf("unrelated panel was claimed: %+v", s)
					}
				}
			}
		}
	}
}

func TestStaticLabelledDefinitionRowsHandleSingleSense(t *testing.T) {
	raw := `<h3>つな【つな】</h3><div><div class="class_title">名</div>
		<div class="explanation">绳索。（物を結ぶためのひも。）</div>
		<div class="sentence"><div>つなを解く。</div><div class="sentence_t">解开绳索。</div></div></div>`
	e, err := parser.Parse([]byte(raw), parser.Options{Headword: "つな【つな】"})
	if err != nil || len(e.Parts) != 1 || e.Parts[0].POS != "noun" || len(e.Parts[0].Senses) != 1 {
		t.Fatalf("static fields: %+v, %v", e, err)
	}
	s := e.Parts[0].Senses[0]
	if s.Definition != "物を結ぶためのひも。" || s.Translation != "绳索。" ||
		len(s.Examples) != 1 || s.Examples[0].Translation != "解开绳索。" {
		t.Fatalf("sense: %+v", s)
	}
}
