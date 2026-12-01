package mdict

import (
	"bufio"
	"encoding/binary"
	"fmt"
	"io"
	"os"
	"strings"

	"github.com/lib-x/mdx"
	"golang.org/x/text/encoding/unicode"
)

// MDX 1.x stores its key-block directory as plain bytes, with 32-bit sizes
// and one-byte first/last key lengths. The compressed key blocks themselves
// use the same checksummed envelope as record blocks.
func readLegacyKeys(path string, metaOffset int64, utf16 bool) ([]*mdx.MDictKeywordEntry, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	if _, err := f.Seek(metaOffset, io.SeekStart); err != nil {
		return nil, err
	}
	var meta struct{ Blocks, Entries, DirectorySize, BlocksSize uint32 }
	if err := binary.Read(f, binary.BigEndian, &meta); err != nil {
		return nil, err
	}
	info, err := f.Stat()
	if err != nil {
		return nil, err
	}
	blockOffset := metaOffset + 16 + int64(meta.DirectorySize)
	endOffset := blockOffset + int64(meta.BlocksSize)
	if endOffset > info.Size() {
		return nil, fmt.Errorf("incomplete v1 key index")
	}
	reader := bufio.NewReader(io.LimitReader(f, int64(meta.DirectorySize)))
	width := 1
	if utf16 {
		width = 2
	}
	access := mdx.MdictAccessor{Filepath: path, IsMDD: true} // raw block bytes
	var entries []*mdx.MDictKeywordEntry
	for range meta.Blocks {
		var count uint32
		if err := binary.Read(reader, binary.BigEndian, &count); err != nil {
			return nil, err
		}
		for range 2 { // first and last headword
			size, err := reader.ReadByte()
			if err != nil {
				return nil, err
			}
			if _, err := reader.Discard(int(size) * width); err != nil {
				return nil, err
			}
		}
		var sizes struct{ Compressed, Plain uint32 }
		if err := binary.Read(reader, binary.BigEndian, &sizes); err != nil {
			return nil, err
		}
		// The index describes individual blocks, normally only ~16 KiB.
		if sizes.Compressed < 8 || sizes.Plain > 64<<20 || blockOffset+int64(sizes.Compressed) > endOffset {
			return nil, fmt.Errorf("invalid v1 key block size")
		}
		block, err := access.RetrieveDefByIndex(&mdx.MDictKeywordIndex{RecordBlock: mdx.MDictKeywordIndexRecordBlock{
			DataStartOffset:          blockOffset,
			CompressSize:             int64(sizes.Compressed),
			DeCompressSize:           int64(sizes.Plain),
			KeyWordPartDataEndOffset: int64(sizes.Plain),
		}})
		if err != nil {
			return nil, err
		}
		keys, err := splitLegacyKeys(block, width)
		if err != nil {
			return nil, err
		}
		if len(keys) != int(count) {
			return nil, fmt.Errorf("v1 key block contains %d entries, expected %d", len(keys), count)
		}
		entries = append(entries, keys...)
		blockOffset += int64(sizes.Compressed)
	}
	if len(entries) != int(meta.Entries) || blockOffset != endOffset {
		return nil, fmt.Errorf("inconsistent v1 key index totals")
	}
	// PrepareForResolve indexes one pair of 32-bit sizes per record block.
	// Reject a truncated directory before handing it to the engine.
	var records struct{ Blocks, Entries, DirectorySize, BlocksSize uint32 }
	if _, err = f.Seek(endOffset, io.SeekStart); err != nil {
		return nil, err
	}
	if err = binary.Read(f, binary.BigEndian, &records); err != nil {
		return nil, err
	}
	if records.Blocks == 0 || records.Entries != meta.Entries || int64(records.Blocks)*8 != int64(records.DirectorySize) ||
		endOffset+16+int64(records.DirectorySize)+int64(records.BlocksSize) > info.Size() {
		return nil, fmt.Errorf("invalid v1 record directory")
	}
	return entries, nil
}

func splitLegacyKeys(block []byte, width int) ([]*mdx.MDictKeywordEntry, error) {
	var entries []*mdx.MDictKeywordEntry
	for len(block) > 0 {
		if len(block) < 4+width {
			return nil, io.ErrUnexpectedEOF
		}
		offset := binary.BigEndian.Uint32(block)
		block = block[4:]
		end := 0
		for ; end+width <= len(block); end += width {
			if block[end] == 0 && (width == 1 || block[end+1] == 0) {
				break
			}
		}
		if end+width > len(block) {
			return nil, io.ErrUnexpectedEOF
		}
		key := block[:end]
		if width == 2 {
			var err error
			key, err = unicode.UTF16(unicode.LittleEndian, unicode.IgnoreBOM).NewDecoder().Bytes(key)
			if err != nil {
				return nil, err
			}
		}
		// Some v1 compilers pad every key with ASCII spaces.
		entries = append(entries, &mdx.MDictKeywordEntry{KeyWord: strings.Trim(string(key), " "), RecordStartOffset: int64(offset)})
		block = block[end+width:]
	}
	return entries, nil
}
