package symbols

import (
	"strconv"
	"strings"
	"testing"
	"unicode/utf16"
	"unicode/utf8"
)

func TestDisplayName(t *testing.T) {
	for raw, want := range map[string]string{"_ZN3Lab7HotspotEv": "Lab.Hotspot", "_ZN3Lab6TClass3RunEii": "Lab.TClass.Run", "Lab.Original": "Lab.Original", "_ZN999x": "_ZN999x", "_ZN0": "_ZN0", "_ZN3LabIbad": "_ZN3LabIbad"} {
		if got := DisplayName(raw); got != want {
			t.Fatalf("%q: %q != %q", raw, got, want)
		}
	}
	a := DisplayName(strings.Repeat("ação", 100))
	b := DisplayName(strings.Repeat("ação", 100) + "x")
	if len(a) > 256 || !utf8.ValidString(a) || a == b {
		t.Fatal(a, b)
	}
}

func TestDisplayNameAcceptsUnicodeStringComponentLengths(t *testing.T) {
	for _, c := range []struct{ raw, want string }{
		{"_ZN4Ação7TÁrvore3RunEv", "Ação.TÁrvore.Run"},
		{"_ZN6Ação8TÁrvore3RunEv", "Ação.TÁrvore.Run"},
		{"_ZN2東京2実行Ev", "東京.実行"},
		{"_ZN6東京6実行Ev", "東京.実行"},
		{"_ZN2🚀3RunEv", "🚀.Run"},
		{"_ZN4🚀3RunEv", "🚀.Run"},
		{"_ZN2A\u03013RunEv", "A\u0301.Run"},
		{"_ZN1🚀Ev", "_ZN1🚀Ev"}, // half a UTF-16 surrogate pair is invalid
		{"_ZN1\xffEv", "_ZN1\xffEv"},
		{"_ZN999東京Ev", "_ZN999東京Ev"},
		{"_ZN4294967296東京Ev", "_ZN4294967296東京Ev"},
		{"_ZN2ÁEEv", "Á"}, // preserve the established byte interpretation if ambiguous
	} {
		if got := DisplayName(c.raw); got != c.want {
			t.Errorf("%q: %q != %q", c.raw, got, c.want)
		}
	}
	// Lengths and clipping must not split UTF-8 even when the source convention
	// counts UTF-16 units rather than encoded bytes.
	raw := "_ZN300" + strings.Repeat("東京", 150) + "Ev"
	got := DisplayName(raw)
	if len(got) > 256 || !utf8.ValidString(got) || !strings.HasPrefix(got, "東京") || !strings.Contains(got, "…#") {
		t.Fatal(got)
	}
}

func TestDisplayNameBothLengthConventionsAcrossUnicodeComponents(t *testing.T) {
	alphabet := []string{"Lab", "Ação", "東京", "🚀", "TÁrvore", "Run"}
	for _, first := range alphabet {
		for _, second := range alphabet {
			for _, wide := range []bool{false, true} {
				raw := "_ZN"
				for _, part := range []string{first, second} {
					length := len(part)
					if wide {
						length = len(utf16.Encode([]rune(part)))
					}
					raw += strconv.Itoa(length) + part
				}
				raw += "Ev"
				if got, want := DisplayName(raw), first+"."+second; got != want {
					t.Fatalf("%q: %q != %q", raw, got, want)
				}
			}
		}
	}
}

func FuzzDisplayNameUnicodeBounds(f *testing.F) {
	for _, raw := range []string{"_ZN4Ação7TÁrvore3RunEv", "_ZN2🚀3RunEv", "_ZN1🚀Ev", "_ZN4294967296LabEv", "_ZN2ÁEEv", strings.Repeat("東京", 150), "_ZN0000000", "_ZN3Lab"} {
		f.Add(raw)
	}
	f.Fuzz(func(t *testing.T, raw string) {
		got := DisplayName(raw)
		if len(got) > 256 {
			t.Fatal("display exceeded snapshot bound", len(got))
		}
		if utf8.ValidString(raw) && !utf8.ValidString(got) {
			t.Fatalf("valid UTF-8 became invalid: %q -> %q", raw, got)
		}
		if len(raw) <= 256 && !strings.HasPrefix(raw, "_ZN") && got != raw {
			t.Fatal("plain name changed")
		}
		if DisplayUnit(raw) != raw && len(raw) <= 256 {
			t.Fatal("unit name was interpreted as a procedure")
		}
	})
}
