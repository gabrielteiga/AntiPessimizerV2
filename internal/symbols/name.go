package symbols

import (
	"crypto/sha256"
	"fmt"
	"strconv"
	"strings"
	"unicode/utf8"
)

// DisplayName recognizes byte/UTF-16 length-prefixed _ZN names handled by the original
// JclPeImage CPU64 implementation. Unknown/malformed encodings remain verbatim.
// Parameter encodings are not decoded; RVA remains the procedure's identity.
func DisplayName(raw string) string {
	name := raw
	if strings.HasPrefix(raw, "_ZN") {
		if decoded, ok := decodeNestedName(raw[3:], false); ok {
			name = decoded
		} else if decoded, ok := decodeNestedName(raw[3:], true); ok {
			// JclPeImage's CPU64 Copy/Length use UTF-16 code units. Keep the
			// existing byte interpretation first when both encodings are plausible.
			name = decoded
		}
	}
	// Snapshot v1 limits display strings to 256 bytes. Keep full raw names in
	// td32dump; a stable suffix distinguishes shortened names without splitting UTF-8.
	if len(name) > 256 {
		hash := sha256.Sum256([]byte(raw))
		suffix := fmt.Sprintf("…#%x", hash[:6])
		end := 256 - len(suffix)
		for end > 0 && !utf8.RuneStart(name[end]) {
			end--
		}
		name = name[:end] + suffix
	}
	return name
}

// DisplayUnit uses the snapshot-safe display length without interpreting Pascal
// unit names as mangled procedure names.
func DisplayUnit(raw string) string {
	if len(raw) <= 256 {
		return raw
	}
	hash := sha256.Sum256([]byte(raw))
	suffix := fmt.Sprintf("…#%x", hash[:6])
	end := 256 - len(suffix)
	for end > 0 && !utf8.RuneStart(raw[end]) {
		end--
	}
	return raw[:end] + suffix
}

// The symbol-name table itself remains UTF-8. Only each decimal component's
// declared length may use the UnicodeString units of the reviewed CPU64 parser.
func decodeNestedName(rest string, utf16Lengths bool) (string, bool) {
	var parts []string
	for len(rest) > 0 && rest[0] >= '0' && rest[0] <= '9' {
		digits := 0
		for digits < len(rest) && rest[digits] >= '0' && rest[digits] <= '9' {
			digits++
		}
		n, err := strconv.ParseUint(rest[:digits], 10, 32)
		if err != nil || n == 0 || n > uint64(len(rest)-digits) {
			return "", false
		}
		rest = rest[digits:]
		end := int(n)
		if utf16Lengths {
			end = 0
			for remaining := n; remaining > 0; {
				r, size := utf8.DecodeRuneInString(rest[end:])
				if size == 0 || r == utf8.RuneError && size == 1 {
					return "", false
				}
				units := uint64(1)
				if r > 0xffff {
					units = 2
				}
				if units > remaining {
					return "", false
				} // never split a surrogate pair
				remaining -= units
				end += size
			}
		}
		part := rest[:end]
		if !utf8.ValidString(part) {
			return "", false
		}
		parts = append(parts, part)
		rest = rest[end:]
	}
	if len(parts) == 0 || rest != "" && !strings.HasPrefix(rest, "E") {
		return "", false
	}
	return strings.Join(parts, "."), true
}
