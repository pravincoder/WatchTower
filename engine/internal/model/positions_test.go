package model

import "testing"

func TestEditorOffsets(t *testing.T) {
	text := "α\r\n🙂x"
	for _, offset := range []int{0, 2, 4, 8, 9} {
		pos := PositionAt(text, offset)
		a, b, ok := ByteRange(text, LSPRange{Start: pos, End: pos})
		if !ok || a != offset || b != offset {
			t.Fatalf("offset %d, position %+v, got %d:%d", offset, pos, a, b)
		}
	}
	for _, pos := range []LSPPosition{{1, 1}, {2, 0}, {1, 4}} {
		if _, _, ok := ByteRange(text, LSPRange{End: pos}); ok {
			t.Errorf("accepted invalid position %+v", pos)
		}
	}
}
