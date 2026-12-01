package ai

import (
	"errors"
	"slices"
	"strings"
	"testing"
	"testing/iotest"
)

func TestReadSSE(t *testing.T) {
	tests := []struct {
		name  string
		input string
		want  []string
	}{
		{"stops after DONE", "data: a\n\ndata: b\n\ndata: [DONE]\n\ndata: c\n\n", []string{"a", "b"}},
		{"no space and CRLF", "data:a\r\n\r\n", []string{"a"}},
		{"comment line", ": keep-alive\n\ndata: a\n\n", []string{"a"}},
		{"other fields and multibyte", "event: x\ndata: 你好\n\n", []string{"你好"}},
		{"no DONE", "data: a\n\n", []string{"a"}},
		{"unterminated last line is dropped", "data: a\n\ndata: b", []string{"a"}},
		{"line longer than the Scanner limit", "data: " + strings.Repeat("x", 200_000) + "\n\n", []string{strings.Repeat("x", 200_000)}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			var got []string
			for payload, err := range readSSE(iotest.OneByteReader(strings.NewReader(tt.input))) {
				if err != nil {
					t.Fatalf("unexpected error: %v", err)
				}
				got = append(got, payload)
			}
			if !slices.Equal(got, tt.want) {
				t.Errorf("got %q, want %q", got, tt.want)
			}
		})
	}
}

func TestReadSSEYieldsReadError(t *testing.T) {
	boom := errors.New("boom")
	r := iotest.ErrReader(boom)
	var gotErr error
	for _, err := range readSSE(r) {
		gotErr = err
	}
	if !errors.Is(gotErr, boom) {
		t.Errorf("got %v, want boom", gotErr)
	}
}
