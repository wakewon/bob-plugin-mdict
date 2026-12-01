package parser

import (
	"strings"
	"testing"
)

func TestMarkedUsageGroupsKeepPrintedBoundaries(t *testing.T) {
	entry := parse(t, "mistbow", `<b>mistbow, mist-bow n. 霧の虹。</b><br><font>【動詞＋】</font><br><font>⇒</font> see a mistbow 霧虹を見る<br><font>⇒</font> spot a mistbow<br><font>【形容詞＋】</font><br><font>⇒</font> a pale mistbow`)
	if len(entry.Parts) != 1 || entry.Parts[0].POS != "noun" || entry.Parts[0].Senses[0].Translation != "霧の虹。" ||
		len(entry.Sections) != 2 || entry.Sections[0].Body != "see a mistbow 霧虹を見る\nspot a mistbow" || entry.Sections[1].Title != "【形容詞＋】" || len(entry.Related) != 1 {
		t.Fatalf("usage groups: %+v", entry)
	}
	article := parse(t, "mistbow", `<b>mistbow n. 霧の虹。</b><br>【概説】<br>⇒ a lead-in<br>This ordinary paragraph must survive.`)
	if len(article.Parts) != 0 || len(article.Sections) == 0 || !strings.Contains(article.Sections[0].Body, "ordinary paragraph") {
		t.Fatalf("unmarked prose was lost: %+v", article)
	}
}

func TestIndexedGlossRequiresRepeatedHeadwordAndOneLine(t *testing.T) {
	body := `<idx:entry><h2><idx:orth>露</idx:orth></h2><br><b>《Invented glossary》</b><br><p><b>露</b><br><br>dew<br></p></idx:entry>`
	entry := parse(t, "露", body)
	if len(entry.Parts) != 1 || entry.Parts[0].Senses[0].Translation != "dew" || len(entry.Sections) != 1 || entry.Sections[0].Body != "《Invented glossary》" {
		t.Fatalf("indexed gloss: %+v", entry)
	}
	article := parse(t, "露", strings.Replace(body, "dew<br>", "dew<br>an additional paragraph<br>", 1))
	if len(article.Parts) != 0 || len(article.Sections) == 0 || !strings.Contains(article.Sections[0].Body, "additional paragraph") {
		t.Fatalf("multi-paragraph record: %+v", article)
	}
}

func TestLabelledRowsPreserveSubentryAndExamples(t *testing.T) {
	entry := parse(t, "mist", `<span class="CK"><span class="CX"><span class="YX">mist</span>
	<span class="GZ"><b class="bold">a morning mist</b></span>
	<span class="JX"><b class="entryNum">1.</b><b class="entryDot">■</b>a veil of droplets 晨雾</span>
	<span class="LJ"><span class="LY">A mist rose.</span><span class="LS">雾升起了。</span></span>
	<span class="JX"><b class="entryNum">2.</b><b class="entryDot">■</b>a faint blur 微弱的模糊</span>
	<span class="GZ">[G] noun phrase</span>
	<span class="JX"><b class="entryNum">3.</b><b class="entryDot">■</b>in a fog 另见<i class="italic">fog</i></span>
	</span></span>`)
	if len(entry.Parts) != 1 || len(entry.Parts[0].Senses) != 1 {
		t.Fatalf("subentry: %+v", entry)
	}
	p := entry.Parts[0].Senses[0]
	if p.Definition != "a morning mist" || len(p.Subsenses) != 2 || p.Subsenses[0].Translation != "晨雾" || len(p.Subsenses[0].Examples) != 1 || p.Subsenses[0].Examples[0].Translation != "雾升起了。" || p.Subsenses[1].Grammar != "noun phrase" {
		t.Errorf("numbered meanings and example ownership: %+v", p)
	}
	if len(entry.CrossReferences) != 1 || entry.CrossReferences[0] != "fog" || len(entry.Phrases) != 1 || entry.Phrases[0].Phrase != "in a fog" {
		t.Errorf("reference is distinct from the previous subentry: %+v", entry)
	}
}

func TestLabelledEntryPointerKeepsSubentryCaption(t *testing.T) {
	entry := parse(t, "a rare mist", `<span class="reference"><span class="ref_title">见:</span><a href="entry://mist%20bow#subEntry9">mist bow: a rare mist</a></span>`)
	if len(entry.CrossReferences) != 1 || entry.CrossReferences[0] != "mist bow" || len(entry.Sections) != 1 || entry.Sections[0].Body != "mist bow: a rare mist" {
		t.Fatalf("pointer card: %+v", entry)
	}
}
