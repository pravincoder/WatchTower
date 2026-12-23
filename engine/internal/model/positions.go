package model

import (
	"strings"
	"unicode/utf16"
)

// PositionAt translates a UTF-8 byte offset into the UTF-16 units used by VS Code.
func PositionAt(text string, offset int) LSPPosition {
	prefix := text[:offset]
	return LSPPosition{Line: uint32(strings.Count(prefix, "\n")), Character: UTF16Column(prefix[strings.LastIndexByte(prefix, '\n')+1:])}
}

func UTF16Column(line string) uint32 {
	var units uint32
	for _, r := range line {
		units += uint32(utf16.RuneLen(r))
	}
	return units
}

// ByteRange rejects stale ranges, including positions inside surrogate pairs.
func ByteRange(text string, r LSPRange) (int, int, bool) {
	offset := func(p LSPPosition) int {
		start := 0
		for i := uint32(0); i < p.Line; i++ {
			n := strings.IndexByte(text[start:], '\n')
			if n < 0 {
				return -1
			}
			start += n + 1
		}
		units := uint32(0)
		for i, ch := range text[start:] {
			if units == p.Character {
				return start + i
			}
			if ch == '\n' || ch == '\r' || units > p.Character {
				return -1
			}
			units += uint32(utf16.RuneLen(ch))
		}
		if units == p.Character {
			return len(text)
		}
		return -1
	}
	a, b := offset(r.Start), offset(r.End)
	return a, b, a >= 0 && b >= a
}
