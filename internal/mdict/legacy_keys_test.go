package mdict

import (
	"bytes"
	"encoding/binary"
	"fmt"
	"hash/adler32"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"golang.org/x/text/encoding"
	"golang.org/x/text/encoding/simplifiedchinese"
	"golang.org/x/text/encoding/traditionalchinese"
	"golang.org/x/text/encoding/unicode"
)

// A v1 fixture with padded keys, a local redirect, and an inline style.
// Raw blocks keep the fixture independent of any dictionary-building tool.
func legacyFixture(t *testing.T, charset string, enc encoding.Encoding, width int) string {
	t.Helper()
	encode := func(enc encoding.Encoding, text string) []byte {
		data, err := enc.NewEncoder().Bytes([]byte(text))
		if err != nil {
			t.Fatal(err)
		}
		return data
	}
	var file bytes.Buffer
	writeUint := func(n int) { file.Write(binary.BigEndian.AppendUint32(nil, uint32(n))) }
	block := func(data []byte) []byte {
		return append(binary.BigEndian.AppendUint32(make([]byte, 4), adler32.Checksum(data)), data...)
	}
	utf16 := unicode.UTF16(unicode.LittleEndian, unicode.IgnoreBOM)
	header := encode(utf16, fmt.Sprintf("<Dictionary GeneratedByEngineVersion=\"1.2\" Encoding=\"%s\" StyleSheet=\"1\n&lt;i&gt;\n&lt;/i&gt;\n2\n&lt;br&gt;\n\n\"/>\x00", charset))
	writeUint(len(header))
	file.Write(header)
	file.Write(binary.LittleEndian.AppendUint32(nil, adler32.Checksum(header)))
	key1, key2 := encode(enc, " 乙 "), encode(enc, " 別名 ")
	first := encode(enc, "`1`文字`2`正文\x00")
	defs := append(append([]byte{}, first...), encode(enc, "@@@LINK=乙\x00")...)
	var keys bytes.Buffer
	for i, key := range [][]byte{key1, key2} {
		offset := 0
		if i > 0 {
			offset = len(first)
		}
		keys.Write(binary.BigEndian.AppendUint32(nil, uint32(offset)))
		keys.Write(key)
		keys.Write(make([]byte, width))
	}
	// One key block with two entries. V1 boundary keys have 8-bit
	// lengths in characters and no terminating NUL.
	keyBlock := block(keys.Bytes())
	recordBlock := block(defs)
	dir := binary.BigEndian.AppendUint32(nil, 2)
	for _, key := range [][]byte{key1, key2} {
		dir = append(dir, byte(len(key)/width))
		dir = append(dir, key...)
	}
	dir = binary.BigEndian.AppendUint32(dir, uint32(len(keyBlock)))
	dir = binary.BigEndian.AppendUint32(dir, uint32(keys.Len()))
	for _, n := range []int{1, 2, len(dir), len(keyBlock)} {
		writeUint(n)
	}
	file.Write(dir)
	file.Write(keyBlock)
	for _, n := range []int{1, 2, 8, len(recordBlock), len(recordBlock), len(defs)} {
		writeUint(n)
	}
	file.Write(recordBlock)
	path := filepath.Join(t.TempDir(), "lexicon.mdx")
	if err := os.WriteFile(path, file.Bytes(), 0600); err != nil {
		t.Fatal(err)
	}
	return path
}

func TestLegacyIndexEncodingAndStyles(t *testing.T) {
	for _, tc := range []struct {
		name  string
		enc   encoding.Encoding
		width int
	}{
		{"UTF-16", unicode.UTF16(unicode.LittleEndian, unicode.IgnoreBOM), 2},
		{"GBK", simplifiedchinese.GBK, 1},
		{"Big5", traditionalchinese.Big5, 1},
	} {
		t.Run(tc.name, func(t *testing.T) {
			d := &Dictionary{mdxPath: legacyFixture(t, tc.name, tc.enc, tc.width)}
			for _, key := range []string{"乙", "別名"} {
				result, err := d.Lookup(key)
				if err != nil {
					t.Fatal(err)
				}
				if result.MatchedKey != "乙" || string(result.HTML) != "<i>文字</i><br>正文" {
					t.Fatalf("unexpected legacy record %q: %q", result.MatchedKey, result.HTML)
				}
			}
			if d.Info().EntryCount != 2 || !strings.EqualFold(d.Info().Encoding, tc.name) || len(d.SampleKeys(2)) != 2 || len(d.Prefix("別", 4)) != 1 {
				t.Fatalf("index metadata or key enumeration failed: %+v", d.Info())
			}
		})
	}
}

func TestInlineStylesPreserveUndeclaredMarkers(t *testing.T) {
	format := recordFormat{styles: parseInlineStyles("3\r\n<b>\r\n</b>\r\n")}
	if got := string(format.expandStyles([]byte("lead`3`word `77` tail"))); got != "lead<b>word `77` tail</b>" {
		t.Fatal(got)
	}
}

func TestLegacyTruncatedDirectory(t *testing.T) {
	path := legacyFixture(t, "GBK", simplifiedchinese.GBK, 1)
	info, err := os.Stat(path)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.Truncate(path, info.Size()-1); err != nil {
		t.Fatal(err)
	}
	d := &Dictionary{mdxPath: path}
	if d.Load() == nil || d.Info().Health != HealthUnavailable {
		t.Fatal("truncated v1 dictionary accepted")
	}
}
