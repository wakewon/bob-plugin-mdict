package parser

import (
	"testing"
)

func TestPrintRadicalGlossesKeepReadingsAndReferences(t *testing.T) {
	// Punctuation completes a printed sense before an inline counter. A
	// numerical parenthesis inside prose stays part of the definition.
	raw := `<font color="red">重</font><br><font color="black">zhòng<br>BS 里 | BH 2<br>⑩分量大：～物丨很～。 (12)保留说明。<br>另见chóng。<br>◆ 重<br>chóng<br>BS 里 | BH 2<br>①再一次：～做。<br>②层。 (3)同一行的原样文字。</font>`
	entry, err := Parse([]byte(raw), Options{Headword: "重"})
	if err != nil || len(entry.Parts) != 2 {
		t.Fatalf("parts = %+v, err = %v", entry, err)
	}
	first, second := entry.Parts[0].Senses, entry.Parts[1].Senses
	if len(first) != 1 || first[0].Number != "10" || first[0].Labels[0] != "zhòng" ||
		len(second) != 2 || second[0].Labels[0] != "chóng" || second[0].Definition != "再一次" ||
		len(second[0].Examples) != 1 || second[0].Examples[0].Text != "～做。" || second[1].Definition != "层。 (3)同一行的原样文字。" {
		t.Fatalf("misassigned readings/senses: %+v", entry.Parts)
	}
	if len(entry.Sections) != 3 || entry.Sections[1].Body != "另见chóng。" {
		t.Fatalf("lost metadata or reference: %+v", entry.Sections)
	}
	senses := splitRadicalSenses("⑩十。(11)十一。(12)十二。")
	if len(senses) != 3 || senses[1].Number != "11" || senses[1].Definition != "十一。" || senses[2].Number != "12" {
		t.Fatalf("inline counters: %+v", senses)
	}
}

func TestPrintParallelLinesLearnTargetColorAndKeepNotes(t *testing.T) {
	raw := `<br>よむ<br><font color="red">【読む】</font><p>(1)<font color="red">〔文字を〕</font><br>阅读<p><font color="red">【補足】</font><br>書物について用いる。<p><font color="green">例：</font><br>本を読む<br><font color="purple">读书</font><p>新聞を読む<br><font color="purple">读报</font><p>（２）調べる<br><font color="red">【参考】</font><br>表現の違い。`
	entry, err := Parse([]byte(raw), Options{Headword: "よむ", MaxExamplesPerSense: 1})
	if err != nil || len(entry.Parts) != 1 || len(entry.Parts[0].Senses) != 2 {
		t.Fatalf("parts: %+v, %v", entry, err)
	}
	senses := entry.Parts[0].Senses
	if senses[0].Definition != "〔文字を〕" || senses[0].Translation != "阅读" || senses[1].Number != "2" ||
		len(senses[0].Examples) != 1 || senses[0].Examples[0].Text != "本を読む" || senses[0].Examples[0].Translation != "读书" {
		t.Fatalf("incorrect pair or lost sense: %+v", senses)
	}
	if len(entry.Sections) != 3 || entry.Sections[0].Body != "よむ 【読む】" || entry.Sections[1].Body != "書物について用いる。" ||
		entry.Sections[2].Body != "表現の違い。" {
		t.Fatalf("unpreserved notes: %+v", entry.Sections)
	}
	raw = `<br>dú【读】<br>(1) よむ<p><font color="green">例：</font><br>读书<br><font color="navy">読書</font><p>（２）音読する`
	entry, err = Parse([]byte(raw), Options{Headword: "读"})
	if err != nil || len(entry.Parts) != 1 || len(entry.Parts[0].Senses) != 2 ||
		len(entry.Parts[0].Senses[0].Examples) != 1 || entry.Parts[0].Senses[0].Examples[0].Translation != "読書" {
		t.Fatalf("parallel Han examples: %+v, %v", entry, err)
	}
}

func TestPrintGlossesRejectAmbiguousLayouts(t *testing.T) {
	for _, raw := range []string{
		`<br>甲<br>乙<br><font color="blue">丙</font>`,
		`<br>甲<br>另一标题<br><font color="blue">BS 一 | BH 3</font><br>义`,
		`<p>甲</p><p><font color="red">【１】</font><br>(1)甲义<br>例：<br>例甲<br><font color="blue">例乙</font>`,
		`<br>甲<br>第一义<br>例：<br>例甲<br><font color="blue">例乙</font><br><img src="unclassified.png">`,
	} {
		entry, err := Parse([]byte(raw), Options{Headword: "甲"})
		if err != nil {
			t.Fatal(err)
		}
		for _, part := range entry.Parts {
			if part.Rule == parallelLineRule || part.Rule == radicalRule {
				t.Fatalf("misclassified %s: %+v", raw, entry.Parts)
			}
		}
	}
}
