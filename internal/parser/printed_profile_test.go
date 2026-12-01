package parser_test

import (
	"strings"
	"testing"

	"github.com/wakewon/bob-plugin-mdict/internal/parser"
	"github.com/wakewon/bob-plugin-mdict/internal/profiles"
	"golang.org/x/net/html"
)

func TestNestedLexicalGroupFingerprintAndSenseBoundaries(t *testing.T) {
	const raw = `<div class="e"><div class="hg"><span class="hw">mistbow<span class="syllabified">mist·bow</span></span></div>
	<div class="sg"><div class="se1"><div class="posg"><span class="pos">n.</span></div>
	<div class="se2"><span class="ge">regional</span><span class="df">雾中的虹。</span>
	<div class="eg"><span class="ex">Spot the mistbow.</span>寻找这道雾虹。</div></div></div></div>
	<div class="subentryblock"><div class="phrase"><span class="l">see a mistbow</span><div class="se2"><span class="df">看见雾虹</span></div></div></div>
	<div class="etym">An invented origin.</div></div>`
	profile := profiles.ByID("nested-lexical-groups")
	doc, err := html.Parse(strings.NewReader(raw))
	if err != nil || profile == nil || profile.Fingerprint("Unknown reference", doc) == 0 {
		t.Fatalf("structural fingerprint failed: %v", err)
	}
	e, err := parser.Parse([]byte(raw), parser.Options{Headword: "mistbow", Profile: profile})
	if err != nil || e.Headword != "mistbow" || len(e.Parts) != 1 || e.Parts[0].POS != "noun" || len(e.Parts[0].Senses) != 1 {
		t.Fatalf("lexical group: entry=%+v err=%v", e, err)
	}
	s := e.Parts[0].Senses[0]
	if s.Definition != "雾中的虹。" || len(s.Examples) != 1 || s.Examples[0].Translation != "寻找这道雾虹。" ||
		len(e.Phrases) != 1 || e.Phrases[0].Definition != "看见雾虹" || e.Etymology != "An invented origin" {
		t.Fatalf("field ownership: %+v", e)
	}
}
