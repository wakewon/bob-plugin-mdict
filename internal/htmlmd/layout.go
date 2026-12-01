package htmlmd

import (
	"regexp"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/wakewon/bob-plugin-mdict/internal/parser"
	"golang.org/x/net/html"
)

// Bare MDX files frequently refer to a missing stylesheet that puts every
// sense and example on a line. Recover that boundary from repeated containers
// of prose. Running text around those containers is contrary evidence: a word
// split into styled spans, or a list of references inside a sentence, is inline.
func recoverGroupLayout(root *html.Node, computed *styles) {
	walk(root, func(parent *html.Node) bool {
		if parent.Type != html.ElementNode || parent.Data == "ruby" || parent.Data == "a" {
			return true
		}
		// Some pages use one ol per sense and print "1", "2", … in the
		// first child. Without their list-style reset every row gets an
		// additional Markdown "1." even when the source says "2".
		if isElement(parent, "ol") && hasPrintedNumbers(parent) {
			if computed.of(parent) == nil {
				computed.element[parent] = computedStyle{}
			}
			computed.of(parent)["list-style-type"] = "none"
		}
		type shape struct{ tag, class string }
		groups := make(map[shape][]*html.Node)
		for child := parent.FirstChild; child != nil; child = child.NextSibling {
			if child.Type == html.TextNode && strings.TrimSpace(child.Data) != "" {
				return true
			}
			if child.Type != html.ElementNode || (child.Data != "span" && child.DataAtom != 0) ||
				computed.of(child)["display"] != "" {
				continue
			}
			key := shape{child.Data, attr(child, "class")}
			if key.tag != "span" || key.class != "" {
				groups[key] = append(groups[key], child)
			}
		}
		for _, group := range groups {
			if len(group) < 2 {
				continue
			}
			prose := 0
			for _, node := range group {
				// A short label, a pronunciation, or a syllable does not
				// establish a group. Two substantial containers do.
				if utf8.RuneCountInString(textOf(node)) >= 24 || leadingNumber(node) != nil {
					prose++
					if prose == 2 {
						break
					}
				}
			}
			if prose >= 2 {
				for _, node := range group {
					rename(node, "div")
				}
			}
		}
		return true
	})
}

// Numerical labels are also evidence for a row when the gloss is short.
var marginNumber = regexp.MustCompile(`^[（(]?(?:[0-9]{1,2}(?:[.][0-9]{1,2}|[a-z])?|[①-⑳❶-❿])[.)）、．]?$`)

// Markers are short leaf elements. Checking the leaf directly avoids
// collecting an entire entry's text merely to rule it out as a number.
func numberedLeaf(node *html.Node) bool {
	child := node.FirstChild
	return child != nil && child == node.LastChild && child.Type == html.TextNode &&
		marginNumber.MatchString(strings.TrimSpace(child.Data))
}

func leadingNumber(node *html.Node) *html.Node {
	child := node.FirstChild
	for child != nil && child.Type == html.TextNode && strings.TrimSpace(child.Data) == "" {
		child = child.NextSibling
	}
	if child != nil && child.Type == html.ElementNode && child.NextSibling != nil &&
		child.Data != "sub" && child.Data != "sup" && numberedLeaf(child) {
		return child
	}
	return nil
}

func hasPrintedNumbers(list *html.Node) bool {
	found := false
	for child := list.FirstChild; child != nil; child = child.NextSibling {
		if !isElement(child, "li") {
			continue
		}
		marker := leadingNumber(child)
		if marker == nil {
			return false
		}
		// Only a label standing apart from a following block counts. A
		// quantity followed by prose is just part of the list item's text.
		next := marker.NextSibling
		for next != nil && next.Type == html.TextNode && strings.TrimSpace(next.Data) == "" {
			next = next.NextSibling
		}
		if next == nil || !flowBlocks[next.Data] {
			return false
		}
		found = true
	}
	return found
}

// Numbered rows often give the number its own fixed-width span or bold tag.
// Its trailing punctuation alone cannot separate Markdown emphasis from text.
func spaceLeadingNumber(root *html.Node) {
	walk(root, func(parent *html.Node) bool {
		marker := leadingNumber(parent)
		if marker == nil {
			return true
		}
		next := marker.NextSibling
		first := edgeRune(next, false, nil)
		if unicode.IsLetter(first) || strings.ContainsRune("([（【", first) {
			parent.InsertBefore(&html.Node{Type: html.TextNode, Data: " "}, next)
		}
		return true
	})
}

// A label in a float or positioned box is on the same visual line as the
// first words of its neighbour, even when that neighbour wraps several blocks.
func (c *conversion) attachMarginMarkers(root *html.Node) {
	walk(root, func(node *html.Node) bool {
		if node.Type != html.ElementNode || node.Parent == nil {
			return true
		}
		style := c.styles.of(node)
		if style["float"] != "left" && style["position"] != "absolute" && !isElement(node.Parent, "li") {
			return true
		}
		if !numberedLeaf(node) {
			return true
		}
		next := node.NextSibling
		for next != nil && next.Type == html.TextNode && strings.TrimSpace(next.Data) == "" {
			next = next.NextSibling
		}
		if next == nil || !flowBlocks[next.Data] {
			return true
		}
		// Empty containers may precede the first visible line. Place the
		// marker at the front of its block, outside any word-level emphasis.
		var first *html.Node
		walk(next, func(child *html.Node) bool {
			if first != nil {
				return false
			}
			if (child.Type == html.TextNode && strings.TrimSpace(child.Data) != "") || isElement(child, "img") {
				first = child
				return false
			}
			return true
		})
		if first == nil {
			return true
		}
		for first.Parent != next && !flowBlocks[first.Parent.Data] {
			first = first.Parent
		}
		if style != nil {
			style["display"] = "inline"
		}
		if flowBlocks[node.Data] {
			rename(node, "span")
		}
		detach(node)
		first.Parent.InsertBefore(node, first)
		first.Parent.InsertBefore(&html.Node{Type: html.TextNode, Data: " "}, first)
		return true
	})
}

// An authored list sometimes suppresses native markers and supplies a bullet
// with li::before. Keep the Markdown list so translations or other blocks in
// the item stay attached, instead of leaving the glyph in its own paragraph.
func (c *conversion) restoreBullets(list *html.Node) {
	var items []*html.Node
	for child := list.FirstChild; child != nil; child = child.NextSibling {
		if !isElement(child, "li") {
			continue
		}
		text, _ := generated(c.styles.before[child])
		switch strings.TrimSpace(text) {
		case "•", "●", "◦", "▪":
			items = append(items, child)
		default:
			return
		}
	}
	if len(items) == 0 {
		return
	}
	for _, item := range items {
		delete(c.styles.before[item], "content")
	}
	style := c.styles.of(list)
	delete(style, "list-style")
	delete(style, "list-style-type")
}

// An interactive word-class tab bar shows all labels above the active panel.
// Put each label next to its panel in the static document, and expose only
// those collapsed panels the ARIA links identify as lexical content.
func (c *conversion) expandLexicalTabs(root *html.Node) {
	for _, tab := range parser.LexicalTabs(root) {
		detach(tab.Label)
		if hasText(tab.Label) {
			tab.Panel.InsertBefore(tab.Label, tab.Panel.FirstChild)
			c.showTabElement(tab.Label, "h4")
		}
		c.showTabElement(tab.Panel, "div")
		for _, sense := range tab.Senses {
			c.showTabElement(sense.Label, "div")
			walk(sense.Label, func(child *html.Node) bool {
				if isElement(child, "button") {
					c.showTabElement(child, "span")
				}
				return true
			})
			if sense.Panel != nil {
				c.showTabElement(sense.Panel, "div")
			}
		}
	}
}

func (c *conversion) showTabElement(node *html.Node, tag string) {
	rename(node, tag)
	style := c.styles.of(node)
	if style == nil {
		style = computedStyle{}
		c.styles.element[node] = style
	}
	style["display"] = "block"
	style["visibility"] = "visible"
}
