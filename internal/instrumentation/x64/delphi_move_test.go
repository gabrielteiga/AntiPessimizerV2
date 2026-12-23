package x64

import (
	"bytes"
	"crypto/sha256"
	"encoding/binary"
	"errors"
	"fmt"
	"os"
	"testing"

	"golang.org/x/arch/x86/x86asm"
)

func referenceMoveImage(t *testing.T) (*PEImage, []byte) {
	t.Helper()
	path := os.Getenv("AP_REFERENCE_DELPHI_DLL")
	if path == "" {
		t.Skip("pinned original DLL downloaded separately")
	}
	b, err := os.ReadFile(path)
	if err != nil || fmt.Sprintf("%x", sha256.Sum256(b)) != referenceDLLSHA {
		t.Fatal("pinned Move image", err)
	}
	p, err := NewPEImage(b)
	if err != nil {
		t.Fatal(err)
	}
	code, ok := p.mapped(0x98c0, delphiMoveSize, true)
	if !ok {
		t.Fatal("reviewed Move is not mapped")
	}
	return p, bytes.Clone(code)
}

func TestReferenceDelphiMoveRequiresCompleteSelectionAndExactBody(t *testing.T) {
	p, code := referenceMoveImage(t)
	for at := 0; at < len(code); {
		inst, err := decodeDelphiMove(code[at:])
		if err != nil || inst.Len == 0 {
			t.Fatalf("Move decode at %x bytes=%x: %v", at, code[at:min(at+12, len(code))], err)
		}
		at += inst.Len
	}
	digest, ok := delphiMoveDigest(code)
	t.Logf("reviewed Move digest=%x decoded=%t", digest, ok)
	loaded := uint64(0x100000000)
	allocation := loaded + ((uint64(p.ImageSize()) + 65535) &^ 65535) + 65536
	plan, err := p.BuildSelectedFunction(0x98c0, delphiMoveSize, loaded, allocation, allocation+65536, allocation+65792, allocation+66048, 17, []uint32{0x98c0, 0x9880})
	if err != nil {
		t.Fatal("reviewed SSE/AVX Move rejected", err)
	}
	if !bytes.Equal(plan.Source, code) || len(plan.TailTargets) != 1 || plan.TailTargets[0] != 0x9880 {
		t.Fatal("Move changed source or lost selected scalar tail")
	}
	for _, selected := range [][]uint32{nil, {0x98c0}, {0x98c0, 0x9881}} {
		if _, err := p.BuildSelectedFunction(0x98c0, delphiMoveSize, loaded, allocation, allocation+65536, allocation+65792, allocation+66048, 17, selected); !errors.Is(err, ErrUnsupported) {
			t.Fatal("Move accepted missing exact scalar destination", selected, err)
		}
	}
	for _, offset := range []int{0, 7, 0x120, 0x123, 0x179, 0x190, 0x249, 0x260} {
		changed := bytes.Clone(code)
		changed[offset] ^= 1
		if reviewedDelphiMove(changed) {
			t.Fatalf("changed Move instruction at %x obtained reviewed permission", offset)
		}
	}
	// The signature masks data addresses, but the usual full-span and selected
	// patch-window proofs must still reject a flag read from the patched helper.
	derived := bytes.Clone(p.data)
	for at := 0; at < len(code); {
		inst, _ := decodeDelphiMove(code[at:])
		if inst.Op == x86asm.TEST && inst.PCRel == 4 {
			for _, s := range p.sections {
				if 0x98c0 >= s.rva && 0x98c0+delphiMoveSize <= s.rva+s.raw {
					field := int(s.offset+0x98c0-s.rva) + at + inst.PCRelOff
					binary.LittleEndian.PutUint32(derived[field:], uint32(int32(0x9881-int(0x98c0+at+inst.Len))))
				}
			}
			break
		}
		at += inst.Len
	}
	changedImage, err := NewPEImage(derived)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := changedImage.BuildSelectedFunction(0x98c0, delphiMoveSize, loaded, allocation, allocation+65536, allocation+65792, allocation+66048, 17, []uint32{0x98c0, 0x9880}); !errors.Is(err, ErrUnsupported) {
		t.Fatal("reviewed flag read overlapped selected entry patch", err)
	}
}

func TestReviewedMoveVectorProofKeepsFullWidthAndGlobalRejection(t *testing.T) {
	for _, form := range delphiMoveVectors {
		code := []byte(form.raw)
		inst, err := decodeDelphiMove(code)
		if err != nil || inst.Len != len(code) {
			t.Fatal("reviewed vector length", form, inst, err)
		}
		if inst.Op != x86asm.NOP {
			if inst.MemBytes != 32 {
				t.Fatal("YMM operation lost half of its memory span", inst)
			}
		} else if form.raw != "\xc5\xf8\x77" {
			t.Fatal("memory operation became padding", form)
		}
		if _, err := decodeX64(code); !errors.Is(err, ErrUnsupported) {
			t.Fatal("reviewed vector escaped into general decoding", err)
		}
		standalone := append(bytes.Repeat([]byte{0x90}, 16), code...)
		standalone = append(standalone, 0xc3)
		if _, err := BuildPEFunction(scalarImage(standalone), peLeafRVA, uint32(len(standalone)), 0x100000, 0x180000, 0x300000, 0x400000, 0x500000, 1); !errors.Is(err, ErrUnsupported) {
			t.Fatal("unreviewed function inherited Move permissions", err)
		}
	}
}
