package djvu

import "testing"

func TestSliceTextUTF8Boundaries(t *testing.T) {
	text := "A你好B"
	tests := []struct {
		name   string
		start  int
		length int
		want   string
	}{
		{name: "whole rune from middle byte", start: 2, length: 1, want: "你"},
		{name: "multiple runes", start: 2, length: 4, want: "你好"},
		{name: "clamp at end", start: 4, length: 100, want: "好B"},
		{name: "negative start", start: -2, length: 2, want: "A你"},
		{name: "past end", start: len(text) + 1, length: 1, want: ""},
		{name: "zero length", start: 0, length: 0, want: ""},
		{name: "negative length", start: 0, length: -1, want: ""},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := sliceText(text, tt.start, tt.length); got != tt.want {
				t.Fatalf("sliceText(%q, %d, %d) = %q, want %q", text, tt.start, tt.length, got, tt.want)
			}
		})
	}
}
