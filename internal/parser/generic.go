package parser

import (
	"strings"

	"golang.org/x/net/html"

	"github.com/wakewon/bob-plugin-mdict/internal/entryir"
)

// senseClassHints are class-name fragments that dictionaries overwhelmingly use
// for a block holding one meaning. They are matched as substrings because every
// publisher spells them differently ("Sense", "dsense", "n-g", "sense-block").
var senseClassHints = []string{"sense", "meaning", "def-g", "n-g", "trg", "dsense", "defblock", "def-block"}

// definitionClassHints mark the definition text inside a sense. "expla" covers
// both "explain" and "explanation", which are different words with the same
// job and no common substring longer than five characters.
var definitionClassHints = []string{"def", "ind", "means", "expla", "d-g"}

// exampleClassHints mark example sentences.
var exampleClassHints = []string{"example", "exa", "x-g", "sent", "cit", "quote"}

// The short abbreviations are whole class tokens: "register", "region" and
// "segment" all contain "eg" but describe other parts of an entry.
func isExampleNode(node *html.Node) bool {
	return classTokenMatches(node, []string{"eg", "ex", "eg-g"}) || classMatchesHint(node, exampleClassHints)
}

// grammarClassHints mark compact argument/usage qualifiers that publishers
// place beside a POS heading rather than inside each sense. Keep the evidence
// class-based: bracketed prose by itself is too common to infer grammar from.
var grammarClassHints = []string{"gram", "grammar"}

// headwordClassHints mark the element holding the entry's own headword. They
// are matched as whole class tokens, not fragments: "hw" is two characters and
// would otherwise match half the class names in existence.
var headwordClassHints = []string{
	"hw", "headword", "orth", "entry_title", "entry_name", "entryhead",
	"entry-title", "entry-name", "keyword", "hword", "hwd",
}

// crossRefClassHints mark a block of pointers to other entries. They are
// matched as whole class tokens: nearly every word in some dictionaries is an
// entry:// link, so the link alone proves nothing — what marks a genuine
// cross-reference is the dictionary saying so.
var crossRefClassHints = []string{
	"xref", "xr", "crossref", "crossreference", "cross-ref", "cross-reference",
	"seealso", "see-also", "see_also",
}

// maxGenericCrossReferences caps a list that would otherwise grow to the size
// of the entry in a dictionary that links every word it prints.
const maxGenericCrossReferences = 20

// maxCrossReferenceBlocks is what separates a "see also" section from a link
// style. One Japanese-Chinese dictionary classes all 288 of its inline word
// links `crosslink`; a real cross-reference block occurs once or twice, and
// detaching hundreds of them would strip the entry of its own text.
const maxCrossReferenceBlocks = 6

// posClassHints mark part-of-speech labels.
var posClassHints = []string{"pos", "ps", "gramgrp", "type-gram", "wordclass", "st"}

// classTokenMatches reports whether one of the node's whole class tokens is
// exactly one of the supplied names.
func classTokenMatches(node *html.Node, names []string) bool {
	classes := ClassSet(node)
	for _, name := range names {
		for class := range classes {
			if strings.EqualFold(class, name) {
				return true
			}
		}
	}
	return false
}

// classMatchesHint reports whether any of the node's classes, or its id,
// contains one of the supplied fragments.
func classMatchesHint(node *html.Node, hints []string) bool {
	descriptor := strings.ToLower(Attr(node, "class") + " " + Attr(node, "id"))
	if descriptor == " " {
		return false
	}
	for _, hint := range hints {
		if strings.Contains(descriptor, hint) {
			return true
		}
	}
	return false
}

// parsePartsGeneric extracts senses from a dictionary with no profile, or when
// the profile produced nothing.
//
// It never falls back to flattening the record into one blob of text: if no
// structure can be recovered, the content is reported as an untyped section so
// the reader still sees it while nothing is mislabelled as a definition.
func (s *parseState) parsePartsGeneric() {
	if s.profile == nil && (s.parseParallelTitles() || s.parsePrintedLines() || s.parseLabelledSenseRows()) {
		return
	}
	if s.parseGenericSenseBlocks() {
		return
	}
	// Class names failed. Visible numbering is the other evidence dictionaries
	// agree on, and unlike class vocabulary it survives obfuscated markup and
	// records with no class attribute at all.
	if s.parseGenericEnumeratedSenses() {
		return
	}
	// Last: a repeated boundary element, for dictionaries that neither wrap a
	// sense nor number it.
	if s.parseGenericGroupedSenses() {
		return
	}
	s.genericFallbackSection()
}

// parseGenericSenseBlocks recovers senses from class-name evidence, reporting
// whether it produced any.
func (s *parseState) parseGenericSenseBlocks() bool {
	senseNodes := s.genericSenseNodes()
	if len(senseNodes) == 0 {
		return false
	}

	// Group senses under the nearest preceding part-of-speech label.
	type group struct {
		pos     string
		grammar string
		senses  []entryir.Sense
	}
	var groups []group
	current := -1

	// A sense located by its class name loses its examples the same way a
	// numbered one does when the dictionary keeps them as siblings rather than
	// children — so the same boundary rule applies, whatever the evidence that
	// found the sense in the first place.
	runs := s.siblingRuns(senseNodes)

	for _, node := range senseNodes {
		pos := s.genericPOSFor(node)
		grammar := s.genericGrammarFor(node)
		pos = posWithGrammar(pos, grammar)
		if current < 0 || (pos != "" && pos != groups[current].pos) ||
			(grammar != "" && grammar != groups[current].grammar) {
			groups = append(groups, group{pos: pos, grammar: grammar})
			current = len(groups) - 1
		}
		sense := s.genericSense(node, "")
		s.appendSiblingExamples(&sense, runs[node])
		if sense.Definition == "" && sense.Translation == "" && len(sense.Examples) == 0 {
			continue
		}
		groups[current].senses = append(groups[current].senses, sense)
	}

	for _, item := range groups {
		if len(item.senses) == 0 {
			continue
		}
		s.appendPart(entryir.Part{
			POS:        item.pos,
			Grammar:    item.grammar,
			Senses:     item.senses,
			Confidence: confidenceForPOS(item.pos) - 0.15,
			Rule:       "generic:senseHints",
		})
	}
	return len(s.entry.Parts) > 0
}

// genericGrammarFor searches the same local/preceding scope used for POS, but
// only accepts nodes whose class explicitly identifies grammatical material.
// This covers templates such as Merriam-Webster's `.labels .gram` without
// treating arbitrary bracketed notes as grammar.
func (s *parseState) genericGrammarFor(node *html.Node) string {
	if grammar := scanForGrammar(node); grammar != "" {
		return grammar
	}
	for current := node; current != nil; current = current.Parent {
		for sibling := current.PrevSibling; sibling != nil; sibling = sibling.PrevSibling {
			if sibling.Type != html.ElementNode {
				continue
			}
			if grammar := scanForGrammar(sibling); grammar != "" {
				return grammar
			}
		}
	}
	return ""
}

func scanForGrammar(node *html.Node) string {
	found := ""
	Walk(node, func(child *html.Node) bool {
		if found != "" {
			return false
		}
		if !classMatchesHint(child, grammarClassHints) {
			return true
		}
		text := Normalize(Text(child, TextOptions{SkipHidden: true}))
		if text != "" && len([]rune(text)) <= 80 && CanonicalPOS(text) == "" {
			found = text
			return false
		}
		return true
	})
	return found
}

func posWithGrammar(pos, grammar string) string {
	if pos != "verb" {
		return pos
	}
	normalized := strings.ToLower(Normalize(grammar))
	switch {
	case strings.Contains(normalized, "- object"), strings.Contains(normalized, "intransitive"):
		return "intransitive verb"
	case strings.Contains(normalized, "+ object"), strings.Contains(normalized, "transitive"):
		return "transitive verb"
	default:
		return pos
	}
}

// genericSenseNodes finds the outermost blocks that look like senses.
func (s *parseState) genericSenseNodes() []*html.Node {
	var found []*html.Node
	Walk(s.doc, func(node *html.Node) bool {
		if node == s.doc {
			return true
		}
		if !classMatchesHint(node, senseClassHints) {
			return true
		}
		if s.textIsAllLinks(node) {
			return true
		}
		// Ignore wrappers that merely contain the real sense blocks.
		if !lexicalSenseBlock.Matches(node) && Query(node, lexicalSenseBlock) != nil {
			return true
		}
		text := Normalize(Text(node, TextOptions{SkipHidden: true}))
		if len([]rune(text)) < 3 && (text == "" || Query(node, s.genericGlossSelector()) == nil) {
			return true
		}
		found = append(found, node)
		return false
	})
	return found
}

// A sense group may wrap several individually glossed blocks.
var lexicalSenseBlock = ParseSelector(".def-block, .sense, .Sense, .dsense")

// These publishers explicitly identify the translated half, including when
// both languages use the same script. A language class alone only gives a
// direction when it differs from the script of the lookup key.
var (
	semanticGloss            = ParseSelector(".trans[lang], .translation, .sentence_t, .example-translation")
	semanticGlossWithChinese = ParseSelector(".trans[lang], .translation, .sentence_t, .example-translation, .zh, .mw_zh")
)

func (s *parseState) genericGlossSelector() Selector {
	if s.entryScript == scriptLatin {
		return semanticGlossWithChinese
	}
	return semanticGloss
}

// looksLikePOSLabel reports whether a node is a plausible part-of-speech
// label, from its class name or from being a leaf that holds nothing else.
//
// The class-name half only works for dictionaries that name their classes
// meaningfully. The leaf half is what covers the rest: an element whose entire
// content is "noun", "vt." or "形容词" is a label, whatever it is called —
// the same evidence-over-convention argument that lets IPA be detected from
// its characters.
func looksLikePOSLabel(node *html.Node) bool {
	if classMatchesHint(node, posClassHints) {
		return true
	}
	if !isTextLeaf(node) {
		return false
	}
	text := Normalize(Text(node, TextOptions{SkipHidden: true}))
	return text != "" && len([]rune(text)) <= 24
}

// genericPOSFor searches a sense block and the elements preceding it for a
// recognisable part-of-speech label.
func (s *parseState) genericPOSFor(node *html.Node) string {
	inside := ""
	Walk(node, func(child *html.Node) bool {
		if inside != "" {
			return false
		}
		if looksLikePOSLabel(child) {
			if pos := CanonicalPOS(Text(child, TextOptions{SkipHidden: true})); pos != "" {
				inside = pos
				return false
			}
		}
		return true
	})
	if inside != "" {
		return inside
	}

	// Walk backwards through preceding siblings and ancestors' siblings, which
	// is where a shared POS heading for a group of senses lives.
	for current := node; current != nil; current = current.Parent {
		for sibling := current.PrevSibling; sibling != nil; sibling = sibling.PrevSibling {
			if sibling.Type != html.ElementNode {
				continue
			}
			if pos := s.scanForPOS(sibling); pos != "" {
				return pos
			}
		}
	}
	return ""
}

func (s *parseState) scanForPOS(node *html.Node) string {
	found := ""
	Walk(node, func(child *html.Node) bool {
		if found != "" {
			return false
		}
		if !looksLikePOSLabel(child) {
			return true
		}
		if pos := CanonicalPOS(Text(child, TextOptions{SkipHidden: true})); pos != "" {
			found = pos
			return false
		}
		return true
	})
	if found == "" {
		if pos := CanonicalPOS(Text(node, TextOptions{SkipHidden: true})); pos != "" {
			return pos
		}
	}
	return found
}

// genericSense builds one sense using class-name evidence.
func (s *parseState) genericSense(node *html.Node, number string) entryir.Sense {
	sense := entryir.Sense{Number: number, Confidence: 0.65, Rule: "generic:senseHints"}

	// A labelled nested list keeps the label's semantic role. Unlabelled lists
	// remain examples for compatibility, but a publisher explicitly calling a
	// list collocations, synonyms, usage, and so on outranks that fallback.
	s.classifyNestedLists(node)

	// Examples first, then detached, so the definition is not polluted by them.
	var exampleNodes []*html.Node
	Walk(node, func(child *html.Node) bool {
		if child == node {
			return true
		}
		if isExampleNode(child) {
			exampleNodes = append(exampleNodes, child)
			return false
		}
		return true
	})
	exampleNodes = append(exampleNodes, listItemExamples(node)...)
	for _, exNode := range exampleNodes {
		text, translation := s.splitExample(exNode)
		if text != "" && len(sense.Examples) < s.opts.MaxExamplesPerSense {
			sense.Examples = append(sense.Examples, entryir.Example{
				Text:        text,
				Translation: translation,
				Audio:       s.resolveAudioFrom(exNode, audioAttrs),
			})
		}
		if exNode.Parent != nil {
			exNode.Parent.RemoveChild(exNode)
		}
	}

	// Read markup-declared labels and numbers before choosing a definition.
	// A short Chinese gloss beside a domain label can otherwise be mistaken
	// for the source and the domain itself for its translation.
	var labels []*html.Node
	Walk(node, func(label *html.Node) bool {
		if label == node || !classMatchesHint(label, []string{"label", "lab", "register", "lbl", "domain"}) {
			return true
		}
		text := s.textOf(label)
		if text == "" || len([]rune(text)) > 36 ||
			(!classTokenMatches(label, []string{"label", "lab", "register", "lbl", "gram-label", "domain"}) && !IsKnownLabel(text)) {
			return true
		}
		sense.Labels = append(sense.Labels, splitList(strings.Trim(text, "()[]【】<>"))...)
		labels = append(labels, label)
		return false
	})
	for _, label := range labels {
		label.Parent.RemoveChild(label)
	}
	for _, number := range QueryAll(node, ParseSelector(".num, .sense-number, .sense_number, [class$=-sense-id]")) {
		if marker, ok := markerOnly(s.textOf(number)); ok && (sense.Number == "" || sense.Number == marker.Text) {
			sense.Number = marker.Text
			number.Parent.RemoveChild(number)
			break
		}
	}

	// Definition: prefer a node explicitly classed as one.
	var definitionNode *html.Node
	if Query(node, s.genericGlossSelector()) != nil {
		definitionNode = Query(node, ParseSelector(".def, .definition, .DEF, .def_text"))
	}
	Walk(node, func(child *html.Node) bool {
		if child == node || definitionNode != nil {
			return definitionNode == nil
		}
		if classMatchesHint(child, definitionClassHints) {
			if text := Normalize(Text(child, TextOptions{SkipHidden: true})); len([]rune(text)) >= 3 {
				definitionNode = child
				return false
			}
		}
		return true
	})
	target := node
	if definitionNode != nil {
		target = definitionNode
		sense.Confidence = 0.75
	}
	sense.Definition, sense.Translation = s.splitTranslation(target)
	if definitionNode != nil && sense.Translation == "" {
		// Example nodes have already been detached. The remaining tagged
		// gloss may be a sibling of the definition in a separate wrapper.
		parts, _ := glossParts(node, s.genericGlossSelector(), true)
		dedupeStrings(&parts)
		sense.Translation = Normalize(strings.Join(parts, " "))
	}

	// Some bilingual layouts use parallel definition elements behind a
	// language toggle. Scope the pair to the same parent.
	if original := Query(node, ParseSelector(".odef")); original != nil {
		next := followingElement(original)
		if next != nil && classTokenMatches(next, []string{"def"}) && s.textOf(next) != "" {
			sense.Definition, sense.Translation = s.textOf(original), s.textOf(next)
		}
	}

	// A leading "1." belongs in the number field, not the definition text.
	if sense.Number == "" {
		if marker, rest, ok := splitEnumMarker(sense.Definition); ok && marker.Kind == markerArabic {
			// Without corroborating markup, require punctuation after the
			// ordinal. Bare quantities and decimals belong to the gloss.
			suffix := strings.TrimPrefix(sense.Definition, marker.Text)
			if strings.HasPrefix(suffix, ".") || strings.HasPrefix(suffix, ")") || strings.HasPrefix(suffix, "、") {
				sense.Number = marker.Text
				sense.Definition = rest
			}
		}
	}
	dedupeStrings(&sense.Labels)
	return sense
}

func (s *parseState) classifyNestedLists(node *html.Node) {
	for _, list := range QueryAll(node, ParseSelector("ul, ol")) {
		role := semanticRoleForList(list)
		if role == "" || role == LabelExamples {
			continue
		}
		var values []string
		for _, item := range QueryAll(list, ParseSelector("li")) {
			if text := Normalize(s.textOf(item)); text != "" {
				values = append(values, text)
			}
		}
		if len(values) == 0 {
			continue
		}
		s.storeSemanticValues(role, values)
		if list.Parent != nil {
			list.Parent.RemoveChild(list)
		}
	}
}

func semanticRoleForList(list *html.Node) SemanticLabel {
	var evidence []string
	for _, node := range append([]*html.Node{list}, Ancestors(list)...) {
		if node == nil {
			continue
		}
		evidence = append(evidence, Attr(node, "class"), Attr(node, "id"), Attr(node, "title"), Attr(node, "aria-label"))
		for sibling := list.PrevSibling; sibling != nil; sibling = sibling.PrevSibling {
			if sibling.Type != html.ElementNode {
				continue
			}
			if text := Normalize(Text(sibling, TextOptions{SkipHidden: true})); len([]rune(text)) <= 60 {
				evidence = append(evidence, text)
			}
			break
		}
		if len(evidence) >= 12 {
			break
		}
	}
	for _, value := range evidence {
		for _, token := range append([]string{value}, strings.Fields(value)...) {
			if role := ClassifySemanticLabel(token); role != "" {
				return role
			}
		}
	}
	return ""
}

func (s *parseState) storeSemanticValues(role SemanticLabel, values []string) {
	joined := strings.Join(values, "; ")
	switch role {
	case LabelCollocations:
		s.entry.Collocations = append(s.entry.Collocations, values...)
	case LabelSynonyms:
		s.entry.Synonyms = append(s.entry.Synonyms, values...)
	case LabelAntonyms:
		s.entry.Antonyms = append(s.entry.Antonyms, values...)
	case LabelCrossReference:
		s.entry.CrossReferences = append(s.entry.CrossReferences, values...)
	case LabelRelated:
		s.entry.Related = append(s.entry.Related, values...)
	case LabelUsage:
		s.entry.UsageNotes = append(s.entry.UsageNotes, entryir.Section{Title: "Usage", Body: joined})
	case LabelGrammar:
		s.entry.GrammarNotes = append(s.entry.GrammarNotes, entryir.Section{Title: "Grammar", Body: joined})
	case LabelPhrase, LabelIdiom, LabelPhrasalVerb, LabelDerivative:
		for _, value := range values {
			lemma, body := splitFirstClause(value)
			switch role {
			case LabelPhrase:
				s.entry.Phrases = appendPhrase(s.entry.Phrases, lemma, body)
			case LabelIdiom:
				s.entry.Idioms = appendPhrase(s.entry.Idioms, lemma, body)
			case LabelPhrasalVerb:
				s.entry.PhrasalVerbs = appendPhrase(s.entry.PhrasalVerbs, lemma, body)
			case LabelDerivative:
				s.entry.Derivatives = appendPhrase(s.entry.Derivatives, lemma, body)
			}
		}
	default:
		s.entry.Sections = append(s.entry.Sections, entryir.Section{Title: "Note", Body: joined})
	}
}

// listItemExamples treats a list nested inside a sense as that sense's
// examples or citations.
//
// A sense that contains a <ul> or <ol> is not describing its meaning in a
// bulleted list; every dictionary in the corpus that nests one uses it for
// citations, corpus sentences or sub-items. Lifting them out is what stops a
// sense definition from swallowing the rest of the record — the single most
// common way a structured parse turns into an unreadable one.
func listItemExamples(node *html.Node) []*html.Node {
	var out []*html.Node
	for _, list := range QueryAll(node, ParseSelector("ul, ol")) {
		if classMatchesHint(list, senseClassHints) {
			continue
		}
		items := QueryAll(list, ParseSelector("li"))
		if len(items) == 0 {
			continue
		}
		out = append(out, items...)
	}
	return out
}

// FallbackSectionTitle labels the untyped section the generic parser emits
// when no structure could be recovered. Diagnostics identify a fallback parse
// by this title rather than by guessing from sense counts.
const FallbackSectionTitle = "Entry"

// genericFallbackSection preserves an entry whose structure could not be
// recovered, labelled honestly rather than presented as parsed definitions.
func (s *parseState) genericFallbackSection() {
	if s.genericSectionFrom(s.doc) {
		s.note("no structure recognised; emitted raw entry text as a section")
	}
}

// fallbackSectionLimit is how much unstructured text is worth showing. Past
// this, a popup is not a reading environment.
const fallbackSectionLimit = 4000

// genericSectionFrom emits a node's text as untyped content.
func (s *parseState) genericSectionFrom(node *html.Node) bool {
	text := Normalize(Text(node, TextOptions{SkipHidden: true}))
	blocks := s.richBlocks(node)
	if text == "" && len(blocks) == 0 {
		return false
	}
	if runes := []rune(text); len(runes) > fallbackSectionLimit {
		text = string(runes[:fallbackSectionLimit]) + " …"
	}
	s.entry.Sections = append(s.entry.Sections, entryir.Section{
		Title:  FallbackSectionTitle,
		Body:   text,
		Blocks: blocks,
	})
	return true
}

// parseGenericCrossReferences lifts "see also" pointers out of an entry with
// no profile, and detaches them so they are not read as part of a definition.
func (s *parseState) parseGenericCrossReferences() {
	if s.profile != nil {
		return
	}
	for _, block := range QueryAll(s.doc, ParseSelector(".reference")) {
		title := Query(block, ParseSelector(".ref_title, .ref-title"))
		if title == nil {
			continue
		}
		label := strings.Trim(strings.ToLower(s.textOf(title)), " :：")
		if label != "见" && label != "參見" && label != "参见" && label != "see" && label != "see also" {
			continue
		}
		links := QueryAll(block, ParseSelector("a"))
		skip := map[*html.Node]struct{}{title: {}}
		var targets, names []string
		for _, link := range links {
			if key := localEntryTarget(link); key != "" {
				targets = append(targets, key)
				skip[link] = struct{}{}
				if name := s.textOf(link); name != "" && name != key {
					names = append(names, name)
				}
			}
		}
		if len(targets) == 0 || len(targets) != len(links) || Text(block, TextOptions{SkipHidden: true, SkipNodes: skip}) != "" {
			continue
		}
		s.entry.CrossReferences = append(s.entry.CrossReferences, targets...)
		if len(names) > 0 {
			s.entry.Sections = append(s.entry.Sections, entryir.Section{Title: "See also", Body: strings.Join(names, "\n")})
		}
		block.Parent.RemoveChild(block)
	}
	var found []*html.Node
	Walk(s.doc, func(node *html.Node) bool {
		if node == s.doc {
			return true
		}
		// An <a> is a link, not a section. The block that holds the links is
		// what names itself a cross-reference.
		if node.Data == "a" || !classTokenMatches(node, crossRefClassHints) {
			return true
		}
		found = append(found, node)
		return false
	})
	if len(found) > maxCrossReferenceBlocks {
		return
	}
	for _, node := range found {
		text := stripLeadingMarker(s.textOf(node))
		for _, item := range splitList(text) {
			if len([]rune(item)) > 60 || len(s.entry.CrossReferences) >= maxGenericCrossReferences {
				continue
			}
			s.entry.CrossReferences = append(s.entry.CrossReferences, item)
		}
		if node.Parent != nil {
			node.Parent.RemoveChild(node)
		}
	}
	if len(found) > 0 {
		s.note("generic: %d cross-reference blocks", len(found))
	}
}
