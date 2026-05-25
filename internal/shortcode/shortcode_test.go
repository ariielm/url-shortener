package shortcode

import (
	"testing"
)

func TestNew_Length(t *testing.T) {
	code, err := New()
	if err != nil {
		t.Fatalf("New() error: %v", err)
	}
	if len(code) != length {
		t.Errorf("want length %d, got %d", length, len(code))
	}
}

func TestNew_Charset(t *testing.T) {
	code, err := New()
	if err != nil {
		t.Fatalf("New() error: %v", err)
	}
	for _, ch := range code {
		if !isValidChar(ch) {
			t.Errorf("invalid char in code: %c", ch)
		}
	}
}

func TestNew_Unique(t *testing.T) {
	seen := make(map[string]bool)
	for i := 0; i < 100; i++ {
		code, err := New()
		if err != nil {
			t.Fatalf("New() error: %v", err)
		}
		if seen[code] {
			t.Errorf("duplicate code generated: %s", code)
		}
		seen[code] = true
	}
}

func isValidChar(ch rune) bool {
	if ch >= 'A' && ch <= 'Z' {
		return true
	}
	if ch >= 'a' && ch <= 'z' {
		return true
	}
	if ch >= '0' && ch <= '9' {
		return true
	}
	return false
}
