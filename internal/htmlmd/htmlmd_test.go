package htmlmd_test

import (
	"net/url"
	"strings"
	"testing"

	"github.com/wakewon/bob-plugin-mdict/internal/htmlmd"
	"github.com/wakewon/bob-plugin-mdict/internal/profiles"
	"golang.org/x/net/html"
)

// Every fixture here is invented. The converter is checked against the shapes
// dictionary pages take — layout in the stylesheet, MDict addressing, hidden
// language variants — not against any publisher's content.

type fakeResources struct {
	sheets map[string]string
}

func (f fakeResources) Stylesheet(href string) *htmlmd.Stylesheet {
	if css, ok := f.sheets[href]; ok {
		return htmlmd.ParseStylesheet([]byte(css))
	}
	return nil
}

func (fakeResources) Audio(ref string) string {
	if strings.Contains(ref, "missing") {
		return ""
	}
	return "http://127.0.0.1:15321/v2/resource/AUDIO"
}

func (fakeResources) Image(ref string) string {
	if strings.HasPrefix(ref, "http") || strings.Contains(ref, "missing") {
		return ""
	}
	return "http://127.0.0.1:15321/v2/resource/IMAGE"
}

func convert(t *testing.T, css, body string) string {
	t.Helper()
	page := `<link rel="stylesheet" href="d.css">` + body
	return htmlmd.Convert([]byte(page), htmlmd.Options{
		Resources: fakeResources{sheets: map[string]string{"d.css": css}},
	})
}

func expect(t *testing.T, got, want string) {
	t.Helper()
	if got != want {
		t.Fatalf("got:\n%s\n\nwant:\n%s", got, want)
	}
}

func TestStylesheetDisplayDecidesLayout(t *testing.T) {
	got := convert(t,
		`.sense{display:block} .zh{display:none}`,
		`<span class="hw">wexal</span><span class="sense">1. a small hook<span class="zh">钩</span></span><span class="sense">2. a fastening</span>`)
	expect(t, got, "wexal\n\n1\\. a small hook\n\n2\\. a fastening")
}

func TestInlineDisplayJoinsBlocks(t *testing.T) {
	got := convert(t, `.pos{display:inline}`, `<div>wexal <div class="pos">noun</div></div>`)
	expect(t, got, "wexal noun")
}

func TestCascadeOrder(t *testing.T) {
	cases := []struct {
		name, css, body, want string
	}{
		{"invalid declaration does not discard the sheet", `.a{broken;display:none} .b{font-style:italic}`, `<p><span class="a">gone</span><span class="b">kept</span></p>`, "*kept*"},
		{"invalid inline declaration", ``, `<p><span style="broken;display:none">gone</span>kept</p>`, "kept"},
		{"specificity beats order", `span.a{display:none} .a{display:inline}`, `<p>x<span class="a">gone</span></p>`, "x"},
		{"later rule wins a tie", `.a{display:none} .a{display:inline}`, `<p>x <span class="a">kept</span></p>`, "x kept"},
		{"important beats specificity", `.a{display:none!important} #b.a{display:inline}`, `<p>x<span id="b" class="a">gone</span></p>`, "x"},
		{"inline style beats rules", `.a{display:none}`, `<p>x <span class="a" style="display:inline">kept</span></p>`, "x kept"},
		{"sibling selector", `.n+.d{display:none}`, `<p><span class="n">1</span><span class="d">gone</span></p>`, "1"},
		{"conditional media is skipped", `@media (max-width:10px){.a{display:none}} @media screen{.b{display:none}}`, `<p><span class="a">kept</span><span class="b">gone</span></p>`, "kept"},
		{"hover state is skipped", `.a:hover{display:none}`, `<p><span class="a">kept</span></p>`, "kept"},
		{"unsupported selector costs only itself", `.a::-webkit-scrollbar, .b{display:none}`, `<p><span class="a">kept</span><span class="b">gone</span></p>`, "kept"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			expect(t, convert(t, tc.css, tc.body), tc.want)
		})
	}
}

func TestGeneratedContent(t *testing.T) {
	got := convert(t,
		`.ipa:before,.ipa:after{content:"/"} .x:before{content:"\2022  "} .toggle:before{content:"TRANS";float:right} .icon:before{content:"\e900"}`,
		`<div><span class="toggle"></span><span class="icon"></span><span class="ipa"> ˈwɛk<u>sl</u> </span></div><div class="x">tie the rope</div>`)
	expect(t, got, "/ˈwɛksl/\n\n• tie the rope")
}

func TestResourcesAndLinks(t *testing.T) {
	got := convert(t, ``,
		`<p><a href="sound://uk/wexal.mp3"><span>ˈwɛksl</span><img src="speaker.png"></a>; <a href="sound://missing.mp3">us</a></p>`+
			`<p>see <a href="entry://belay">belay</a> and <a href="#top">top</a></p>`+
			`<p><img src="fig.png" alt="hook"><img src="https://example.invalid/x.png"><img src="missing.png"></p>`)
	expect(t, got, "ˈwɛksl [🔊 UK](http://127.0.0.1:15321/v2/resource/AUDIO) ; us\n\n"+
		"see belay and top\n\n"+
		"![hook](http://127.0.0.1:15321/v2/resource/IMAGE)")
}

func TestSpeakerOnlyLinkBecomesSpacedIcon(t *testing.T) {
	got := convert(t, ``, `<div><a href="sound://ex/1.mp3">&nbsp;</a><span>An example.</span></div>`)
	expect(t, got, "[🔊](http://127.0.0.1:15321/v2/resource/AUDIO) An example.")
}

func TestHiddenElementsAndWordBoundaries(t *testing.T) {
	got := convert(t,
		`.hyp,.label{display:none}`,
		`<p><span class="hw">wex<span class="hyp">·</span>al</span></p>`+
			`<p><span class="phrase">make fast</span><span class="label">SAILING</span><span class="def">to tie</span></p>`+
			`<p><span>钩子</span><span class="label">X</span><span>绳</span></p>`)
	expect(t, got, "wexal\n\nmake fast to tie\n\n钩子绳")
}

func TestMarginsSeparateLabels(t *testing.T) {
	got := convert(t, `.pos{margin-left:8px}`, `<p><b>noun</b><span class="pos">verb</span></p>`)
	expect(t, got, "**noun** verb")
}

func TestAdjacentElementsDoNotMergeWords(t *testing.T) {
	got := convert(t, ``, `<p><span>noun</span><span>Plural</span> wexals</p><p><span>wexal</span><sup>2</sup> <span>hel</span>lo</p>`)
	expect(t, got, "noun Plural wexals\n\nwexal2 hello")
}

func TestStylesheetEmphasis(t *testing.T) {
	got := convert(t,
		`.hw,.ref{font-weight:bold} .lbl{font-style:italic} .sense{display:block;font-weight:700}`,
		`<p><span class="hw">wexal</span> <span class="lbl">nautical</span></p>`+
			`<p>wexal<span class="ref">, → belay</span></p>`+
			`<div class="sense"><div>block content is not wrapped</div></div>`)
	expect(t, got, "**wexal** *nautical*\n\nwexal, → **belay**\n\nblock content is not wrapped")
}

func TestListStyleNoneDropsMarkers(t *testing.T) {
	got := convert(t, `ol{list-style:none}`,
		`<ol><li><i>1</i> a hook</li></ol><ol><li><i>2</i> a fastening</li></ol><ul class="kept"><li>real list</li></ul>`)
	expect(t, got, "*1* a hook\n\n*2* a fastening\n\n- real list")
}

func TestLayoutTablesAreFlattened(t *testing.T) {
	got := convert(t, ``,
		`<table><tr><td><b>1a</b></td><td>to fasten</td><td></td></tr><tr><td></td><td>an example</td></tr></table>`+
			`<table><tr><th>form</th><th>word</th></tr><tr><td>plural</td><td>wexals</td></tr></table>`)
	expect(t, got, "**1a** to fasten\n\nan example\n\n| form | word |\n|---|---|\n| plural | wexals |")
}

func TestLineBreaksInsideParagraphsSurvive(t *testing.T) {
	got := convert(t, ``, `<p>訳 钩<br>ピンイン gōu<br></p><p>next</p>`)
	expect(t, got, "訳 钩  \nピンイン gōu\n\nnext")
}

func TestScopeAndExtraStylesheets(t *testing.T) {
	page := `<div class="us">American edition</div><div class="uk">British edition<span class="tab">Examples</span></div>`
	got := htmlmd.Convert([]byte(page), htmlmd.Options{
		Stylesheets: []*htmlmd.Stylesheet{htmlmd.ParseStylesheet([]byte(`.tab{display:none}`))},
		Scope: func(doc *html.Node) *html.Node {
			var found *html.Node
			var visit func(*html.Node)
			visit = func(node *html.Node) {
				for _, a := range node.Attr {
					if a.Key == "class" && a.Val == "uk" && found == nil {
						found = node
					}
				}
				for child := node.FirstChild; child != nil; child = child.NextSibling {
					visit(child)
				}
			}
			visit(doc)
			return found
		},
	})
	expect(t, got, "British edition")
}

func TestUnparseableInputStillReadable(t *testing.T) {
	got := htmlmd.Convert([]byte(`<div><span>unclosed <b>bold`), htmlmd.Options{})
	expect(t, got, "unclosed **bold**")
}

func records() []htmlmd.Record {
	return []htmlmd.Record{
		{Ordinal: 1, HTML: []byte(`<p>wexal<sup>1</sup> noun</p>`)},
		{Ordinal: 2, HTML: []byte(`<p>wexal<sup>2</sup> verb</p>`)},
	}
}

func TestRenderRecordsCombined(t *testing.T) {
	got := htmlmd.RenderRecords(records(), htmlmd.RecordOptions{Key: "wexal", MultiRecordMode: htmlmd.MultiRecordCombined})
	expect(t, got, "## Record 1 of 2\n\nwexal1 noun\n\n---\n\n## Record 2 of 2\n\nwexal2 verb\n")
}

func TestRenderRecordsSeparate(t *testing.T) {
	got := htmlmd.RenderRecords(records(), htmlmd.RecordOptions{Key: "wexal", MultiRecordMode: htmlmd.MultiRecordSeparate})
	expect(t, got, "wexal1 noun\n\n## Other entries\n\n- `wexal²`\n")

	got = htmlmd.RenderRecords(records(), htmlmd.RecordOptions{Key: "wexal", MultiRecordMode: htmlmd.MultiRecordCombined, RecordOrdinal: 2})
	expect(t, got, "wexal2 verb\n\n## Other entries\n\n- `wexal¹`\n")
}

func TestRenderRecordsSingleRecordHasNoFrame(t *testing.T) {
	one := records()[:1]
	for _, mode := range []htmlmd.MultiRecordMode{htmlmd.MultiRecordCombined, htmlmd.MultiRecordSeparate} {
		expect(t, htmlmd.RenderRecords(one, htmlmd.RecordOptions{Key: "wexal", MultiRecordMode: mode}), "wexal1 noun\n")
	}
}

func TestStylesheetLinks(t *testing.T) {
	doc, err := html.Parse(strings.NewReader(`<link rel="stylesheet" href="a.css"><link rel="icon" href="i.png"><LINK REL="Stylesheet" href="b.css">`))
	if err != nil {
		t.Fatal(err)
	}
	var got []string
	htmlmd.StylesheetLinks(doc, func(href string) { got = append(got, href) })
	expect(t, strings.Join(got, ","), "a.css,b.css")
}

// fakeLookup encodes like the real helper link does, so the tests also show
// that the converter does not encode a link a second time.
func fakeLookup(query string) string {
	if query == "" {
		return ""
	}
	return "bobmdict://lookup?text=" + strings.ReplaceAll(url.QueryEscape(query), "+", "%20")
}

func TestEntryLinksBecomeLookupsWhenAvailable(t *testing.T) {
	page := `<p>see <a href="entry://cut%20and%20run#s1">cut and run</a><a href="bword://belay"><span>, </span>belay</a>, ` +
		`<a href="entry://#top">top</a> and <a href="entry://wexal"><img src="missing.png"></a></p>`
	got := htmlmd.Convert([]byte(page), htmlmd.Options{Resources: fakeResources{}, LookupLink: fakeLookup})
	expect(t, got, "see [cut and run](bobmdict://lookup?text=cut%20and%20run), [belay](bobmdict://lookup?text=belay), top and")

	got = htmlmd.Convert([]byte(page), htmlmd.Options{Resources: fakeResources{}})
	expect(t, got, "see cut and run, belay, top and")
}

func TestSiblingSelectorsBecomeLookupsWhenAvailable(t *testing.T) {
	got := htmlmd.RenderRecords(records(), htmlmd.RecordOptions{
		Options: htmlmd.Options{LookupLink: fakeLookup},
		Key:     "wexal", MultiRecordMode: htmlmd.MultiRecordSeparate,
	})
	expect(t, got, "wexal1 noun\n\n## Other entries\n\n- [wexal²](bobmdict://lookup?text=wexal%C2%B2)\n")
}

func TestAudioLinksCarryTheirOwnRegion(t *testing.T) {
	got := convert(t, `.pron > a{display:block} .ipa:before,.ipa:after{content:"/"}`,
		`<div class="pron">`+
			`<a href="sound://c/en_gb_wexal.mp3"><span class="ipa">ˈwɛksl</span><span class="icon-speak-uk"></span></a>`+
			`<a href="sound://c/en_us_wexal.mp3"><span class="ipa">ˈwɛksəl</span></a>`+
			`<a href="sound://c/12345.mp3"><span class="ipa">wɛks</span></a>`+
			`</div><p>An example.<a class="speaker exafile" href="sound://ex/p1.mp3"> </a></p>`)
	expect(t, got, "/ˈwɛksl/ [🔊 UK](http://127.0.0.1:15321/v2/resource/AUDIO)\n\n"+
		"/ˈwɛksəl/ [🔊 US](http://127.0.0.1:15321/v2/resource/AUDIO)\n\n"+
		"/wɛks/ [🔊](http://127.0.0.1:15321/v2/resource/AUDIO)\n\n"+
		"An example. [🔊](http://127.0.0.1:15321/v2/resource/AUDIO)")
}

func TestIconFontGlyphsInTextAreDropped(t *testing.T) {
	got := convert(t, ``, "<p><span>/ˈwɛksl/</span> <span class=\"icon\">\uea27</span> <a href=\"sound://uk/w.mp3\"></a></p>")
	expect(t, got, "/ˈwɛksl/ [🔊 UK](http://127.0.0.1:15321/v2/resource/AUDIO)")
}

// visibility is inherited and can be set back: a visible child of a hidden
// element is shown, and a hidden label between words still separates them.
func TestVisibilityIsInherited(t *testing.T) {
	got := convert(t,
		`.panel{visibility:hidden} .panel .shown{visibility:visible} .gap{visibility:hidden}`,
		`<div class="panel">toggle <span class="shown">kept definition</span><img src="icon.png"></div>`+
			`<p>abandon ship<span class="gap">ESCAPE</span>to leave</p>`)
	expect(t, got, "kept definition\n\nabandon ship to leave")
}

// Generated text is added to an element that has no children at all.
func TestGeneratedContentInAnEmptyElement(t *testing.T) {
	got := convert(t, `.num:before{content:"1."} .sep:after{content:"; "}`,
		`<p><span class="num"></span> a hook<span class="sep"></span>a fastening</p>`)
	expect(t, got, "1\\. a hook; a fastening")
}

func TestSourceMarkupWithNoMarkdownEquivalent(t *testing.T) {
	got := convert(t, "", `<object data="remote"><param name="movie" value="no"><script>bad</script><h2>Origin</h2><p>the older form</p></object>`+
		`<p>山<ruby>川<rt>かわ</rt></ruby>と<ruby>空<rp>(</rp><rt>そら</rt><rp>)</rp></ruby></p>`+
		`<p>A <img src="missing.png" alt="β"> particle <span hidden>duplicate</span></p>`)
	expect(t, got, "## Origin\n\nthe older form\n\n山川（かわ）と空(そら)\n\nA β particle")
}

func TestMissingLayoutRecoversRepeatedRows(t *testing.T) {
	page := `<link rel="stylesheet" href="unavailable.css"><div><span class="r"><i>1.</i>pin</span><span class="r"><i>2.</i>peg</span></div>` +
		`<div><line>Fasten the rope to the upper rail.</line><line>Release the rope before leaving.</line></div>` +
		`<p>Parts <span class="t">a fairly lengthy piece of running text</span><span class="t">and the rest of that same sentence.</span></p>`
	got := htmlmd.Convert([]byte(page), htmlmd.Options{})
	expect(t, got, "*1.* pin\n\n*2.* peg\n\nFasten the rope to the upper rail.\n\nRelease the rope before leaving.\n\nParts a fairly lengthy piece of running text and the rest of that same sentence.")
	// Actual stylesheet layout always wins, including an intentional inline run.
	got = htmlmd.Convert([]byte(page), htmlmd.Options{Resources: fakeResources{sheets: map[string]string{"unavailable.css": ".r,line{display:inline}"}}})
	if strings.Contains(got, "rail.\n\nRelease") {
		t.Fatalf("overrode authored inline layout: %s", got)
	}
}

func TestPositionedSenseMarkersStayWithFirstBlock(t *testing.T) {
	got := convert(t, `.n{float:left;display:block}`, `<div><strong class="n">2</strong><div><div></div><p><i>technical</i> a fastener</p><p>an example</p></div></div>`+
		`<div><p class="n">①</p><p>第一义</p></div>`)
	expect(t, got, "**2** *technical* a fastener\n\nan example\n\n① 第一义")
}

func TestIconOnlySndReference(t *testing.T) {
	body := `<p><a href="snd://uk/123"><span>🔊</span></a> <a href="snd://missing">🔊</a></p>`
	got := convert(t, "", body)
	expect(t, got, "[🔊 UK](http://127.0.0.1:15321/v2/resource/AUDIO)")
}

func TestStaticPresentationShowsToggleContent(t *testing.T) {
	tests := []struct{ profile, css, body, want string }{
		{
			"ldoce5pp", `.cn_txt,.BoxHide .BoxPanel{display:none}`,
			`<div class="ldoceEntry"><p>a fitting <span class="cn_txt">配件</span></p><div class="BoxHide"><span class="LDOCEVERSIONLOGO_new">n</span><div class="BoxPanel">informal use</div></div></div>`,
			"a fitting 配件\n\ninformal use",
		},
		{
			"collins-cobuild-overhaul", `.caption .cn_before,.def_cn,.example li p:last-child{display:none}`,
			`<div class="caption"><span class="def_cn cn_before">钉</span>a pin <span class="def_cn cn_after">钉</span></div><div class="example"><ul><li><p>a sample</p><p>例句</p></li></ul></div>`,
			"a pin 钉\n\n- a sample\n\n  例句",
		},
		{
			"ode-living-online", `.examples .moreInfo{display:inline}.moreInfo + .exg{display:none}`,
			`<div class="examples"><div class="moreInfo"><span class="buttoncaption normal">Examples</span><span class="buttoncaption mini">More</span></div><div class="exg"><p>A sample.</p></div></div>`,
			"**Examples**\n\nA sample.",
		},
	}
	for _, tc := range tests {
		t.Run(tc.profile, func(t *testing.T) {
			profile := profiles.ByID(tc.profile)
			out := htmlmd.Convert([]byte("<style>"+tc.css+"</style>"+tc.body), htmlmd.Options{
				Stylesheets: []*htmlmd.Stylesheet{htmlmd.ParseStylesheet([]byte(profile.PresentationCSS))},
			})
			expect(t, out, tc.want)
		})
	}
}

func TestGeneratedListBulletGroupsTranslations(t *testing.T) {
	got := convert(t, `ul{list-style:none} li:before{content:"●"}`, `<ul><li><p>a pin</p><p>一根针</p></li><li><p>a peg</p><p>一个钉子</p></li></ul>`)
	expect(t, got, "- a pin\n\n  一根针\n- a peg\n\n  一个钉子")
}

func TestMissingListStylesKeepPrintedNumber(t *testing.T) {
	got := htmlmd.Convert([]byte(`<link rel="stylesheet" href="absent.css"><ol><li><i>3</i><p>a fastener</p></li></ol><ol><li><b>2</b> hooks</li></ol>`), htmlmd.Options{})
	expect(t, got, "*3* a fastener\n\n1. **2** hooks")
}
