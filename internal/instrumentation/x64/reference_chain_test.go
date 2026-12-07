package x64

import (
	"bytes"
	"crypto/sha256"
	"debug/pe"
	"encoding/binary"
	"errors"
	"fmt"
	"os"
	"testing"

	"github.com/gabrielteiga/AntiPessimizerV2/internal/testfixture"
)

func TestReferenceDelphiInheritedScopeChainsPreserveCode(t *testing.T) {
	path := os.Getenv("AP_REFERENCE_DELPHI_DLL")
	if path == "" {
		t.Skip("pinned reference is downloaded separately")
	}
	source, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	originalHash := sha256.Sum256(source)
	if fmt.Sprintf("%x", originalHash) != referenceDLLSHA {
		t.Fatal("original hash changed")
	}
	for _, c := range []struct {
		rva, size, style uint32
		splits           []uint32
	}{{0xa930, 155, 2, []uint32{24, 44}}, {0x191700, 673, 3, []uint32{28, 48}}} {
		t.Run(fmt.Sprintf("%x", c.rva), func(t *testing.T) {
			derived, err := testfixture.InheritedImage(source, c.rva, c.splits)
			if err != nil {
				t.Fatal(err)
			}
			file, err := pe.NewFile(bytes.NewReader(source))
			if err != nil {
				t.Fatal(err)
			}
			defer file.Close()
			for _, s := range file.Sections {
				if s.Characteristics&pe.IMAGE_SCN_MEM_EXECUTE != 0 && !bytes.Equal(source[s.Offset:s.Offset+s.Size], derived[s.Offset:s.Offset+s.Size]) {
					t.Fatal("fixture changed executable bytes", s.Name)
				}
			}
			p, err := NewPEImage(derived)
			if err != nil {
				t.Fatal(err)
			}
			plan, err := p.BuildFunction(c.rva, c.size, 0x100000000, 0x130000000, 0x140000000, 0x140000100, 0x140000200, 17)
			if err != nil {
				t.Fatal("reviewed inherited Delphi scopes rejected", err)
			}
			if !plan.InheritedHandler || !plan.RelocatedHandler || plan.HandlerScopeStyle != c.style || len(plan.Functions) != 3 {
				t.Fatal("chain lost handler/frame", plan.HandlerScopeStyle)
			}
			code, ok := p.mapped(c.rva, c.size, true)
			if !ok || !bytes.Equal(code, plan.Source) {
				t.Fatal("source code changed")
			}
			// Every source chain link must still match exactly; mutating a
			// source reference must never authorize the original alias plan.
			for i := 0; i < len(p.table); i += 12 {
				if binary.LittleEndian.Uint32(p.table[i:]) != c.rva+c.splits[1] {
					continue
				}
				entry := binary.LittleEndian.Uint32(p.table[i+8:])
				for _, s := range file.Sections {
					if entry < s.VirtualAddress || uint64(entry-s.VirtualAddress)+16 > uint64(s.Size) {
						continue
					}
					bad := bytes.Clone(derived)
					at := int(s.Offset + entry - s.VirtualAddress)
					bad[at+4] ^= 1
					if _, err := BuildPEFunction(bad, c.rva, c.size, 0x100000000, 0x130000000, 0x140000000, 0x140000100, 0x140000200, 17); err == nil {
						t.Fatal("changed chain reference accepted")
					}
				}
			}
			for _, splits := range [][]uint32{nil, {1}, {c.splits[0] + 1}, {c.splits[1], c.splits[0]}, {c.splits[0], c.splits[0]}, {c.size}} {
				if _, err := testfixture.InheritedImage(source, c.rva, splits); err == nil {
					t.Fatal("invalid derived split accepted", splits)
				}
			}
		})
	}
	if sha256.Sum256(source) != originalHash {
		t.Fatal("derivation modified the pinned input")
	}
}

func TestReferenceDelphiPaddedInheritedScopesPreserveCode(t *testing.T) {
	path := os.Getenv("AP_REFERENCE_DELPHI_DLL")
	if path == "" {
		t.Skip("pinned reference downloaded separately")
	}
	source, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if fmt.Sprintf("%x", sha256.Sum256(source)) != referenceDLLSHA {
		t.Fatal("reference hash changed")
	}
	for _, c := range []struct{ rva, size, split, style uint32 }{{0xa930, 155, 99, 2}, {0x191700, 673, 538, 3}} {
		derived, err := testfixture.PaddedInheritedImage(source, c.rva, c.split, 1)
		if err != nil {
			t.Fatal(err)
		}
		f, err := pe.NewFile(bytes.NewReader(source))
		if err != nil {
			t.Fatal(err)
		}
		for _, s := range f.Sections {
			if s.Characteristics&pe.IMAGE_SCN_MEM_EXECUTE != 0 && !bytes.Equal(source[s.Offset:s.Offset+s.Size], derived[s.Offset:s.Offset+s.Size]) {
				t.Fatal("executable bytes changed")
			}
		}
		f.Close()
		p, err := NewPEImage(derived)
		if err != nil {
			t.Fatal(err)
		}
		plan, err := p.BuildFunction(c.rva, c.size, 0x100000000, 0x130000000, 0x140000000, 0x140000100, 0x140000200, 17)
		if err != nil {
			t.Fatalf("%x padded scopes: %v", c.rva, err)
		}
		if !plan.PaddedHandler || !plan.InheritedHandler || !plan.RelocatedHandler || plan.HandlerScopeStyle != c.style {
			t.Fatal("padded handler identity lost")
		}

		var metadata functionUnwind
		if _, _, err := p.readCode(c.rva, c.size, &metadata); err != nil {
			t.Fatal(err)
		}
		rawAt := func(rva uint32) int {
			for _, section := range f.Sections {
				if rva >= section.VirtualAddress && rva < section.VirtualAddress+section.Size {
					return int(section.Offset + rva - section.VirtualAddress)
				}
			}
			t.Fatal("missing mapped fixture address")
			return 0
		}
		gap := rawAt(c.rva + c.split - 1)
		for name, change := range map[string]func([]byte){
			"fallthrough":             func(b []byte) { b[gap-2], b[gap-1] = 0x90, 0x90 },
			"branch into padding":     func(b []byte) { b[gap-1] = 0 },
			"scope begins in padding": func(b []byte) { binary.LittleEndian.PutUint32(b[rawAt(metadata.handlerDataRVA)+4:], c.rva+c.split-1) },
		} {
			bad := bytes.Clone(derived)
			change(bad)
			if _, err := BuildPEFunction(bad, c.rva, c.size, 0x100000000, 0x130000000, 0x140000000, 0x140000100, 0x140000200, 17); !errors.Is(err, ErrUnsupported) {
				t.Fatalf("%x %s accepted: %v", c.rva, name, err)
			}
		}
		for _, padding := range []uint32{0, 2, 17, c.split} {
			if _, err := testfixture.PaddedInheritedImage(source, c.rva, c.split, padding); err == nil {
				t.Fatal("unverified fixture padding", padding)
			}
		}
	}
}
