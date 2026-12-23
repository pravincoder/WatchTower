package llm

import "testing"

func TestReviewLines(t *testing.T) {
	allowed := map[int]bool{7: true}
	notes, err := decodeReview(`[{"line":7,"message":"test"},{"line":7,"message":"test"},{"line":2,"message":"wrong line"}]`, allowed)
	if err != nil || len(notes) != 1 || notes[0].Line != 7 {
		t.Fatalf("%v %v", notes, err)
	}
	for _, raw := range []string{"null", "invalid", `[{"line":3,"message":"wrong"}]`} {
		if _, err := decodeReview(raw, allowed); err == nil {
			t.Errorf("accepted %s", raw)
		}
	}
}
