package parser

import (
	"regexp"
	"strings"

	"golang.org/x/net/html"

	"github.com/wakewon/bob-plugin-mdict/internal/entryir"
)

// followingElement skips layout whitespace between sibling fields.
func followingElement(node *html.Node) *html.Node {
	if node == nil {
		return nil
	}
	for next := node.NextSibling; next != nil; next = next.NextSibling {
		if next.Type == html.ElementNode {
			return next
		}
		if next.Type == html.TextNode && Normalize(next.Data) != "" {
			return nil
		}
	}
	return nil
}

var languageMarker = regexp.MustCompile(`^【[中英德法俄阿西葡日意韩朝](?:语|文)?】$`)

// Terminology banks print the lookup term and the target-language equivalent
// as consecutive headings. The explicit language tag and matching source key
// distinguish this from an article which simply has several headings.
func (s *parseState) parseParallelTitles() bool {
	titles := QueryAll(s.doc, ParseSelector("h1"))
	if len(titles) != 2 {
		return false
	}
	source, target := titles[0], titles[1]
	if followingElement(source) != target && (followingElement(source.Parent) != target.Parent ||
		s.textOf(source.Parent) != s.textOf(source) || s.textOf(target.Parent) != s.textOf(target)) {
		return false
	}
	tag := Query(source, ParseSelector("span"))
	if tag == nil || !languageMarker.MatchString(s.textOf(tag)) {
		return false
	}
	term := Text(source, TextOptions{SkipNodes: map[*html.Node]struct{}{tag: {}}, SkipHidden: true})
	translated := s.textOf(target)
	if !strings.EqualFold(term, Normalize(s.opts.Headword)) || translated == "" {
		return false
	}
	s.entry.Headword = term
	s.appendPart(entryir.Part{Rule: "generic:parallelTitles", Confidence: .9, Senses: []entryir.Sense{{
		Translation: translated, Labels: []string{s.textOf(tag)}, Rule: "generic:parallelTitles", Confidence: .9,
	}}})
	source.Parent.RemoveChild(source)
	target.Parent.RemoveChild(target)
	// Definition, provenance and example headings were extracted earlier.
	// Preserve any additional, unlabelled body the publisher supplied.
	s.genericSectionFrom(s.doc)
	return true
}

// Web dictionary exports group meanings into level blocks, with optional
// numbered headings, POS labels and separate example lists. Read the siblings
// of each article together so examples and readings stay with their article.
func (s *parseState) parseLevelledArticles() {
	seen := make(map[*html.Node]bool)
	for _, level := range QueryAll(s.doc, ParseSelector(".level0")) {
		root := level.Parent
		if seen[root] || Query(root, ParseSelector(".level0 .lvlB")) == nil {
			continue
		}
		seen[root] = true
		if s.readLevelledArticle(root) {
			// The publisher heading and printed lemma are outside the body.
			// Preserve a differing printed form on a romanized lookup.
			prev := root.PrevSibling
			for prev != nil && prev.Type != html.ElementNode {
				prev = prev.PrevSibling
			}
			if prev != nil && classTokenMatches(prev, []string{"midashigo"}) {
				if title := s.textOf(prev); title != "" && title != s.opts.Headword {
					s.entry.Sections = append(s.entry.Sections, entryir.Section{Title: "見出し", Body: title})
				}
				prev.Parent.RemoveChild(prev)
			}
			root.Parent.RemoveChild(root)
		}
	}
	if len(s.entry.Parts) > 0 {
		RemoveMatching(s.doc, ParseSelector("table.wrp .dictNm"))
	}
}

func (s *parseState) readLevelledArticle(root *html.Node) bool {
	const rule = "generic:levelBlocks"
	var parts []entryir.Part
	var notes []entryir.Section
	var pos, grammar string
	var current *entryir.Sense
	var readingLabel string
	for node := root.FirstChild; node != nil; node = node.NextSibling {
		if node.Type != html.ElementNode {
			continue
		}
		text := s.textOf(node)
		if text == "" {
			continue
		}
		if text == "ピンイン" {
			readingLabel = text
			continue
		}
		if readingLabel != "" {
			notes = append(notes, entryir.Section{Title: readingLabel, Body: text})
			readingLabel = ""
			continue
		}
		if head := Query(node, ParseSelector("[class$=SubPos]")); head != nil {
			pos = s.textOf(head)
			grammar = s.firstText(node, ParseSelector("[class$=SubPosSm]"))
			current = nil
			continue
		}
		bodies := QueryAll(node, ParseSelector(".lvlB"))
		if classTokenMatches(node, []string{"level0"}) && len(bodies) > 0 {
			var definitions []string
			for _, body := range bodies {
				// An unnumbered level can contain just the shared POS.
				wordClass := Query(body, ParseSelector("[class$=Pos]"))
				if wordClass != nil {
					pos = s.textOf(wordClass)
				}
				if heading := Query(body, ParseSelector("span")); heading != nil && s.textOf(heading) == "活用" {
					notes = append(notes, entryir.Section{Title: "活用", Body: strings.TrimPrefix(s.textOf(body), "活用")})
					continue
				}
				bodyText := Text(body, TextOptions{SkipHidden: true, SkipNodes: map[*html.Node]struct{}{wordClass: {}}})
				if bodyText != "" {
					definitions = append(definitions, bodyText)
				}
			}
			if len(definitions) == 0 {
				current = nil
				continue
			}
			if len(parts) == 0 || parts[len(parts)-1].POS != pos || parts[len(parts)-1].Grammar != grammar {
				parts = append(parts, entryir.Part{POS: pos, Grammar: grammar, Confidence: .85, Rule: rule})
			}
			part := &parts[len(parts)-1]
			number := s.firstText(node, ParseSelector(".lvlNH, .lvlNHN"))
			sense := entryir.Sense{Number: number, Definition: strings.Join(definitions, " "), Rule: rule, Confidence: .85}
			part.Senses = append(part.Senses, sense)
			current = &part.Senses[len(part.Senses)-1]
			continue
		}
		// Some editions print a citation, a quotation and its explicitly
		// labelled translation in three consecutive level blocks.
		if current != nil && strings.HasPrefix(text, "出典") {
			quote := followingElement(node)
			translation := followingElement(quote)
			if quote != nil && translation != nil && Query(quote, ParseSelector(".lvlBGBG")) != nil {
				line := s.firstText(translation, ParseSelector(".lvlBGBG"))
				if meaning, ok := strings.CutPrefix(line, "[訳]"); ok {
					if len(current.Examples) < s.opts.MaxExamplesPerSense {
						current.Examples = append(current.Examples, entryir.Example{
							Text: s.textOf(quote) + " (" + text + ")", Translation: strings.TrimSpace(meaning),
						})
					}
					node = translation
					continue
				}
			}
		}
		if current != nil && s.readLevelExamples(current, node) {
			continue
		}
		// Other material, including conjugation headings and citation
		// paragraphs, stays readable when it has no explicit example boundary.
		notes = append(notes, entryir.Section{Title: FallbackSectionTitle, Body: text})
	}
	if len(parts) == 0 {
		return false
	}
	for _, part := range parts {
		s.appendPart(part)
	}
	s.entry.Sections = append(s.entry.Sections, notes...)
	return true
}

func (s *parseState) readLevelExamples(sense *entryir.Sense, node *html.Node) bool {
	label := Query(node, ParseSelector("span"))
	if label == nil || s.textOf(label) != "用例" {
		return false
	}
	items := QueryAll(node, ParseSelector("li"))
	for _, item := range items {
		if len(sense.Examples) >= s.opts.MaxExamplesPerSense {
			break
		}
		source, translation, _ := strings.Cut(s.textOf(item), "＝")
		if source != "" {
			sense.Examples = append(sense.Examples, entryir.Example{Text: strings.TrimSpace(source), Translation: strings.TrimSpace(translation)})
		}
	}
	return len(items) != 0
}

// A source explicitly labelled as such, or two spans separated by a
// translation-divider image, states a bilingual pair even for two CJK texts.
func pairedSpanText(node *html.Node) (string, string) {
	if node == nil {
		return "", ""
	}
	for _, source := range QueryAll(node, ParseSelector(".example-source, .divide-imgs")) {
		target := followingElement(source)
		if target == nil || target.Data != "span" {
			continue
		}
		if classTokenMatches(source, []string{"divide-imgs"}) {
			source = source.PrevSibling
			for source != nil && (source.Type == html.CommentNode || source.Type == html.TextNode && Normalize(source.Data) == "") {
				source = source.PrevSibling
			}
			if source == nil || source.Type != html.ElementNode || source.Data != "span" {
				continue
			}
		}
		left, right := Text(source, TextOptions{SkipHidden: true}), Text(target, TextOptions{SkipHidden: true})
		rest := Text(node, TextOptions{SkipHidden: true, SkipNodes: map[*html.Node]struct{}{source: {}, target: {}}})
		if left != "" && right != "" && strings.Trim(rest, " ⇒→•") == "" {
			return left, right
		}
	}
	return "", ""
}

var declaredExampleBlock = ParseSelector("p.ex, .example, .examp, .sentence, .example-sentence")

// Both flat bilingual phrase/gloss pairs and full phrase blocks name their
// lemma explicitly. Consume them before sibling-run inference can file the
// entire phrase under the previous numbered sense as an example.
func (s *parseState) parseGenericPhraseBlocks() {
	for _, block := range QueryAll(s.doc, ParseSelector(".maybe_phrase, .phrase-block")) {
		lemma := Query(block, ParseSelector(".mphr_en, .phrase-title, .phrase"))
		if lemma == nil || s.textOf(lemma) == "" {
			continue
		}
		name := s.textOf(lemma)
		var items []entryir.PhraseEntry
		for _, def := range QueryAll(block, lexicalSenseBlock) {
			sense := s.genericSense(def, "")
			body := firstNonEmpty(sense.Definition, sense.Translation)
			if sense.Definition != "" && sense.Translation != "" {
				body = sense.Definition + " — " + sense.Translation
			}
			if body != "" {
				items = append(items, entryir.PhraseEntry{Phrase: name, Definition: body, Examples: sense.Examples})
			}
		}
		if len(items) == 0 {
			_, body := s.splitTranslation(block)
			if body == "" {
				continue
			}
			items = append(items, entryir.PhraseEntry{Phrase: name, Definition: body})
		}
		s.takeFollowingPhraseExamples(block, &items[len(items)-1])
		s.entry.Phrases = append(s.entry.Phrases, items...)
		block.Parent.RemoveChild(block)
	}

	// Some exports identify a whole idiom group by its opening label,
	// then use ordinary sense containers for each phrase/gloss pair.
	for _, block := range QueryAll(s.doc, lexicalSenseBlock) {
		parent := block.Parent
		heading := parent.FirstChild
		for heading != nil && heading.Type != html.ElementNode {
			heading = heading.NextSibling
		}
		if heading == nil || !isTextLeaf(heading) || ClassifySemanticLabel(s.textOf(heading)) != LabelIdiom {
			continue
		}
		source, translation := s.splitTranslation(block)
		source = strings.TrimLeft(source, "◆◇♦ ")
		if source == "" || translation == "" {
			continue
		}
		phrase := entryir.PhraseEntry{Phrase: source, Definition: translation}
		s.takeFollowingPhraseExamples(block, &phrase)
		s.entry.Idioms = append(s.entry.Idioms, phrase)
		parent.RemoveChild(block)
		if s.textOf(parent) == s.textOf(heading) {
			parent.RemoveChild(heading)
		}
	}
}

func (s *parseState) takeFollowingPhraseExamples(block *html.Node, phrase *entryir.PhraseEntry) {
	for next := followingElement(block); next != nil && declaredExampleBlock.Matches(next); next = followingElement(block) {
		if len(phrase.Examples) < s.opts.MaxExamplesPerSense {
			text, translation := s.splitExample(next)
			if text != "" {
				phrase.Examples = append(phrase.Examples, entryir.Example{Text: text, Translation: translation, Audio: s.resolveAudioFrom(next, audioAttrs)})
			}
		}
		next.Parent.RemoveChild(next)
	}
}
