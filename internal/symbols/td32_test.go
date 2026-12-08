package symbols

import (
	"bytes"
	"encoding/binary"
	"github.com/gabrielteiga/AntiPessimizerV2/internal/symbols/td32"
	"testing"
)

func TestFromTD32(t *testing.T) {
	b := make([]byte, 110)
	p16 := func(n int, v uint16) { binary.LittleEndian.PutUint16(b[n:], v) }
	p32 := func(n int, v uint32) { binary.LittleEndian.PutUint32(b[n:], v) }
	copy(b, "FB09")
	p32(4, 8)
	p16(8, 16)
	p16(10, 12)
	p32(12, 2)
	p16(24, 0x125)
	p32(28, 48)
	p32(32, 48)
	p16(36, 0x130)
	p32(40, 96)
	p32(44, 7)
	p32(48, 1)
	p16(52, 42)
	p16(54, 0x204)
	p32(68, 16)
	p32(80, 32)
	p16(84, 2)
	p32(92, 1)
	p32(96, 1)
	b = append(b[:100], 1, 'H', 0, 'F', 'B', '0', '9', 0, 0, 0, 0)
	p32(44, 7)
	p32(len(b)-4, uint32(len(b)))
	index, err := FromTD32("lab", "lab.exe", 0x9000, b, map[uint16]Segment{2: {0x5000, 0x100}})
	if err != nil {
		t.Fatal(err)
	}
	for _, base := range []uint64{0x140000000, 0x7ff000000000} {
		loc, ok := index.Resolve(base, base+0x502f)
		if !ok || loc.Procedure != "H" {
			t.Fatalf("%+v", loc)
		}
		loc, ok = index.Resolve(base, base+0x5030)
		if !ok || loc.Status != "unknown" {
			t.Fatalf("%+v", loc)
		}
	}
	for _, segments := range []map[uint16]Segment{nil, {2: {0x5000, 40}}, {2: {0x8fff, 100}}} {
		if _, err := FromTD32("lab", "lab.exe", 0x9000, b, segments); err == nil {
			t.Fatal("accepted invalid mapping")
		}
	}
}

func TestUnicodeNameLengthsReachCatalogAndASLRWithoutChangingRawSymbols(t *testing.T) {
	for _, raw := range []string{"_ZN4Ação7TÁrvore3RunEv", "_ZN6Ação8TÁrvore3RunEv"} {
		// Same checked FB09 framing as TestFromTD32; procedure identity stays segment2,
		// offset32,size16. The UTF-8 name record length is always measured in bytes.
		b := make([]byte, 100)
		p16 := func(at int, v uint16) { binary.LittleEndian.PutUint16(b[at:], v) }
		p32 := func(at int, v uint32) { binary.LittleEndian.PutUint32(b[at:], v) }
		copy(b, "FB09")
		p32(4, 8)
		p16(8, 16)
		p16(10, 12)
		p32(12, 2)
		p16(24, 0x125)
		p32(28, 48)
		p32(32, 48)
		p16(36, 0x130)
		p32(40, 96)
		p32(44, uint32(6+len(raw)))
		p32(48, 1)
		p16(52, 42)
		p16(54, 0x204)
		p32(68, 16)
		p32(80, 32)
		p16(84, 2)
		p32(92, 1)
		p32(96, 1)
		b = append(b, byte(len(raw)))
		b = append(b, raw...)
		b = append(b, 0, 'F', 'B', '0', '9', 0, 0, 0, 0)
		p32(len(b)-4, uint32(len(b)))
		before := bytes.Clone(b)
		parsed, err := td32.Parse(b)
		if err != nil || len(parsed) != 1 || parsed[0].Name != raw {
			t.Fatal(parsed, err)
		}
		index, err := FromTD32("lab", "lab.exe", 0x9000, b, map[uint16]Segment{2: {0x5000, 0x100}})
		if err != nil {
			t.Fatal(err)
		}
		catalog := index.Procedures()
		if len(catalog) != 1 || catalog[0].Name != "Ação.TÁrvore.Run" || catalog[0].RVA != 0x5020 || catalog[0].Size != 16 {
			t.Fatal(catalog)
		}
		for _, base := range []uint64{0x140000000, 0x7ff600000000} {
			location, ok := index.Resolve(base, base+0x502f)
			if !ok || location.Procedure != "Ação.TÁrvore.Run" || location.RVA != "0x0000000000005020" {
				t.Fatal(location, ok)
			}
		}
		if !bytes.Equal(before, b) {
			t.Fatal("display decoding changed the TD32 payload")
		}
	}
}
