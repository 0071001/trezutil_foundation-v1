package whatsapp

import (
	"reflect"
	"strings"
	"testing"
	"unicode/utf8"
)

func TestSplitText(t *testing.T) {
	cases := []struct {
		name, text string
		want       []string
	}{
		{"short", "bonjour", []string{"bonjour"}},
		{"at a line break", "aaaaaa\nbbbbbb", []string{"aaaaaa\n", "bbbbbb"}},
		{"at a space", "aaaaaa bbbbbb", []string{"aaaaaa ", "bbbbbb"}},
		{"no break", "aaaaaaaaaaaaa", []string{"aaaaaaaaaa", "aaa"}},
		{"characters, not bytes", "éééééééééé", []string{"éééééééééé"}},
	}
	for _, c := range cases {
		if got := splitText(c.text, 10); !reflect.DeepEqual(got, c.want) {
			t.Errorf("%s: got %q, want %q", c.name, got, c.want)
		}
	}
	long := strings.Repeat("é mot\n", 2000)
	parts := splitText(long, maxTextLength)
	for _, p := range parts {
		if utf8.RuneCountInString(p) > maxTextLength {
			t.Fatalf("a part of %d characters is too long", utf8.RuneCountInString(p))
		}
	}
	if strings.Join(parts, "") != long {
		t.Error("splitting must lose nothing")
	}
}
