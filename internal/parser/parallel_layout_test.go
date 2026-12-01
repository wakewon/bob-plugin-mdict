package parser

import (
	"strings"
	"testing"
)

func TestNestedSenseGroupsWithLanguageFields(t *testing.T) {
	entry := parse(t, "fleuve", `<div class="sense-block"><div class="sense-body">
		<div class="def-block"><p class="def-head"><span class="freq">●</span><span class="def">eau courante</span></p>
		<p class="def-body"><span class="trans" lang="de">Fluss</span></p>
		<div class="examp"><span class="eg">Un fleuve coule.</span><span class="trans" lang="de">Ein Fluss fließt.</span></div></div>
		<div class="def-block"><b class="def">une grande quantité</b><span lang="de" class="trans">eine große Menge</span></div>
		<div class="phrase-block"><span class="phrase-title">long fleuve</span>
		<div class="def-block"><b class="def">une longue rivière</b><span class="trans" lang="de">langer Fluss</span></div></div>
	</div></div>`)
	if len(entry.Parts) != 1 || len(entry.Parts[0].Senses) != 2 {
		t.Fatalf("expected two senses from the shared group, got %+v", entry.Parts)
	}
	senses := entry.Parts[0].Senses
	if senses[0].Definition != "eau courante" || senses[0].Translation != "Fluss" || senses[1].Translation != "eine große Menge" {
		t.Errorf("definition and gloss must be taken from their own fields: %+v", senses)
	}
	if len(senses[0].Examples) != 1 || senses[0].Examples[0].Text != "Un fleuve coule." || senses[0].Examples[0].Translation != "Ein Fluss fließt." {
		t.Errorf("bilingual example: %+v", senses[0].Examples)
	}
	if len(entry.Phrases) != 1 || entry.Phrases[0].Phrase != "long fleuve" || !strings.Contains(entry.Phrases[0].Definition, "langer Fluss") {
		t.Errorf("phrase group: %+v", entry.Phrases)
	}
}

func TestSingleShortGlossWithSiblingExamples(t *testing.T) {
	entry := parse(t, "dew", `<span class="class">n.</span>
		<div class="sense"><b class="num">1.</b><span class="label">【气象】</span><span class="zh">露</span></div>
		<p class="ex">Morning dew.<span class="zh">晨露。</span></p>
		<div class="maybe_phrase"><span class="mphr_en">drops of dew</span><span class="zh">露珠</span></div>
		<p class="ex">Dewdrops sparkle.<span class="zh">露珠闪烁。</span></p>
		<div><span>idiom</span><div class="sense"><span>◆</span>gather dew<span class="zh">收集晨露</span></div>
		<p class="ex">We gather dew.<span class="zh">我们收集晨露。</span></p></div>`)
	if len(entry.Parts) != 1 || len(entry.Parts[0].Senses) != 1 {
		t.Fatalf("missing sense: %+v", entry)
	}
	sense := entry.Parts[0].Senses[0]
	if sense.Definition != "" || sense.Translation != "露" || len(sense.Labels) != 1 || sense.Labels[0] != "气象" ||
		len(sense.Examples) != 1 || sense.Examples[0].Translation != "晨露。" {
		t.Errorf("short gloss or sibling example: %+v", sense)
	}
	if len(entry.Phrases) != 1 || len(entry.Phrases[0].Examples) != 1 || entry.Phrases[0].Examples[0].Translation != "露珠闪烁。" {
		t.Errorf("phrase example ownership: %+v", entry.Phrases)
	}
	if len(entry.Idioms) != 1 || entry.Idioms[0].Phrase != "gather dew" || len(entry.Idioms[0].Examples) != 1 {
		t.Errorf("explicit idiom section: %+v", entry.Idioms)
	}

}

func TestPairedHeadingsInTerminologyBanks(t *testing.T) {
	entry := parse(t, "晨露", `<div><div><h1>晨露 <span>【德】</span></h1></div><div><h1>Morgentau</h1></div>
		<div><h4>译文来源</h4><p>Invented source.</p></div></div>`)
	if len(entry.Parts) != 1 || entry.Parts[0].Senses[0].Translation != "Morgentau" || entry.Headword != "晨露" ||
		len(entry.Sections) != 1 || entry.Sections[0].Body != "Invented source." {
		t.Fatalf("term and supporting section: %+v", entry)
	}
	article := parse(t, "晨露", `<h1>晨露<span>【简介】</span></h1><h1>概述</h1><p>关于晨露的文章。</p>`)
	if len(article.Parts) != 0 {
		t.Errorf("ordinary article heading became a translation: %+v", article.Parts)
	}
}

func TestLevelBlocksAndBilingualCitations(t *testing.T) {
	entry := parse(t, "露", `<table class="wrp"><tr><td><h2 class="dictNm">Publisher</h2></td></tr></table>
		<h2 class="midashigo">露</h2><div><span>ピンイン</span><span>lù</span>
		<div class="level0"><p class="lvlB"><span class="wordPos">名詞</span></p></div>
		<div class="level0"><p class="lvlNH">1</p><p class="lvlB">朝の水滴。</p></div>
		<div><span>用例</span><ul><li>露很重。＝露が多い。</li></ul></div>
		<div class="level0"><p class="lvlNH">2</p><p class="lvlB">短命なもの。</p></div>
		<div class="level0"><p class="lvlBGBG">出典 古い本</p></div><div class="level0"><p class="lvlBGBG">「露の世」</p></div>
		<div class="level0"><p class="lvlBGBG">[訳] はかない世。</p></div></div>`)
	if len(entry.Parts) != 1 || entry.Parts[0].POS != "名詞" || len(entry.Parts[0].Senses) != 2 {
		t.Fatalf("level blocks: %+v", entry.Parts)
	}
	one, two := entry.Parts[0].Senses[0], entry.Parts[0].Senses[1]
	if one.Number != "1" || one.Definition != "朝の水滴。" || len(one.Examples) != 1 || one.Examples[0].Translation != "露が多い。" ||
		len(two.Examples) != 1 || two.Examples[0].Translation != "はかない世。" || !strings.Contains(two.Examples[0].Text, "古い本") {
		t.Errorf("example attribution: %+v", entry.Parts)
	}
	if len(entry.Sections) != 1 || entry.Sections[0].Body != "lù" {
		t.Errorf("reading and chrome: %+v", entry.Sections)
	}
}

func TestParallelSpansAndRelatedEntryMenu(t *testing.T) {
	entry := parse(t, "つゆ", `<div class="ncdata-sense"><span class="ncdata-sense-id">1.</span><ul class="ncdata-sense-wrap">
	<li><span>朝の水滴。</span><span class="divide-imgs"><img></span><span>露水。</span>
	<div class="unit-example"><span class="example-source">露が光る。</span><span>露珠闪亮。</span></div></li></ul></div>
	<div class="related_title">Related Entries</div><div><a href="entry://Rain">Rain</a><a href="entry://Mist">Mist</a></div>`)
	if len(entry.Parts) != 1 || len(entry.Parts[0].Senses) != 1 {
		t.Fatalf("missing sense: %+v", entry.Parts)
	}
	s := entry.Parts[0].Senses[0]
	if s.Definition != "朝の水滴。" || s.Translation != "露水。" || len(s.Examples) != 1 || s.Examples[0].Translation != "露珠闪亮。" {
		t.Errorf("parallel spans: %+v", s)
	}
	if len(entry.Related) != 2 || entry.Related[1] != "Mist" {
		t.Errorf("related entry targets: %+v", entry.Related)
	}
}
