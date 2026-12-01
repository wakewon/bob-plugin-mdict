package mdict

import (
	"bytes"
	"encoding/binary"
	"encoding/xml"
	"fmt"
	"io"
	"os"
	"regexp"
	"strconv"
	"strings"

	"github.com/lib-x/mdx"
	"golang.org/x/text/encoding"
	"golang.org/x/text/encoding/simplifiedchinese"
	"golang.org/x/text/encoding/traditionalchinese"
	"golang.org/x/text/encoding/unicode"
)

// The engine returns Unicode for UTF-16 but passes other key and record bytes
// through. MDict also allows the header to define inline style substitutions.
// Both belong at the record boundary so all consumers see the same HTML.
type recordFormat struct {
	name    string
	charset encoding.Encoding
	styles  map[string][2]string
}

func readRecordFormat(path string) (recordFormat, int64, error) {
	f, err := os.Open(path)
	if err != nil {
		return recordFormat{}, 0, err
	}
	defer f.Close()
	var size uint32
	if err := binary.Read(f, binary.BigEndian, &size); err != nil {
		return recordFormat{}, 0, err
	}
	if info, err := f.Stat(); err != nil || int64(size)+8 > info.Size() {
		return recordFormat{}, 0, fmt.Errorf("incomplete MDict header")
	}
	utf16 := unicode.UTF16(unicode.LittleEndian, unicode.UseBOM)
	reader := utf16.NewDecoder().Reader(io.LimitReader(f, int64(size)))
	// Only the attributes on the opening element are needed. A terminating
	// UTF-16 NUL after it is conventional and need not be parsed as XML.
	decoder := xml.NewDecoder(reader)
	for {
		token, err := decoder.Token()
		if err != nil {
			return recordFormat{}, 0, err
		}
		root, ok := token.(xml.StartElement)
		if !ok {
			continue
		}
		var format recordFormat
		for _, a := range root.Attr {
			switch strings.ToLower(a.Name.Local) {
			case "encoding":
				format.name = strings.ToUpper(strings.TrimSpace(a.Value))
				switch format.name {
				case "GBK", "GB2312", "GB18030":
					format.charset = simplifiedchinese.GB18030
				case "BIG5", "BIG-5":
					format.charset = traditionalchinese.Big5
				}
			case "stylesheet":
				format.styles = parseInlineStyles(a.Value)
			}
		}
		return format, int64(size) + 8, nil
	}
}

func parseInlineStyles(source string) map[string][2]string {
	if strings.TrimSpace(source) == "" {
		return nil
	}
	lines := strings.Split(strings.ReplaceAll(strings.ReplaceAll(source, "\r\n", "\n"), "\r", "\n"), "\n")
	styles := make(map[string][2]string)
	for i := 0; i+2 < len(lines); {
		id := strings.TrimSpace(lines[i])
		if _, err := strconv.ParseUint(id, 10, 32); err != nil {
			i++
			continue
		}
		styles[id] = [2]string{lines[i+1], lines[i+2]}
		i += 3
	}
	return styles
}

var styleMarker = regexp.MustCompile("`([0-9]+)`")

func (f recordFormat) expandStyles(raw []byte) []byte {
	if len(f.styles) == 0 || bytes.IndexByte(raw, '`') < 0 {
		return raw
	}
	var out bytes.Buffer
	last := 0
	closeStyle := ""
	for _, m := range styleMarker.FindAllSubmatchIndex(raw, -1) {
		style, ok := f.styles[string(raw[m[2]:m[3]])]
		if !ok {
			continue
		}
		out.Write(raw[last:m[0]])
		out.WriteString(closeStyle)
		out.WriteString(style[0])
		closeStyle = style[1]
		last = m[1]
	}
	if last == 0 {
		return raw
	}
	out.Write(bytes.TrimRight(raw[last:], "\x00"))
	out.WriteString(closeStyle)
	return out.Bytes()
}

// openIndexed leaves record decompression and caching with the MDX engine.
// Only v1 needs an external reader for its uncompressed key directory.
func openIndexed(path string) (*mdx.Mdict, []*mdx.MDictKeywordEntry, recordFormat, error) {
	dict, err := mdx.New(path)
	if err != nil {
		return nil, nil, recordFormat{}, fmt.Errorf("open container: %w", err)
	}
	format, metaOffset, err := readRecordFormat(path)
	if err != nil {
		return nil, nil, recordFormat{}, fmt.Errorf("read record format: %w", err)
	}
	version, err := strconv.ParseFloat(dict.GeneratedByEngineVersion(), 64)
	if err != nil {
		return nil, nil, recordFormat{}, err
	}
	var entries []*mdx.MDictKeywordEntry
	if version < 2 {
		entries, err = readLegacyKeys(path, metaOffset, dict.IsUTF16())
		if err == nil {
			err = dict.PrepareForResolve()
		}
	} else {
		err = dict.PrepareForExternalIndex()
		if err == nil {
			entries, err = dict.GetKeyWordEntries()
		}
	}
	if err != nil {
		return nil, nil, recordFormat{}, fmt.Errorf("build index: %w", err)
	}
	return dict, entries, format, nil
}
