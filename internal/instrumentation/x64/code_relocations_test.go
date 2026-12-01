package x64

import (
	"bytes"
	"encoding/binary"
	"errors"
	"sync"
	"testing"
)

func literalPE(code []byte, offsets ...int) []byte {
	image := scalarImage(code)
	binary.LittleEndian.PutUint64(image[peOptional+24:], testTableImageBase)
	size := 8 + ((len(offsets)+1)&^1)*2
	w32(image, peOptional+152, 0x20f0)
	w32(image, peOptional+156, uint32(size))
	w32(image, 0x4f0, 0x1000)
	w32(image, 0x4f4, uint32(size))
	for i, offset := range offsets {
		binary.LittleEndian.PutUint16(image[0x4f8+i*2:], 0xa000|uint16(peLeafRVA+uint32(offset)-0x1000))
	}
	return image
}

func literalGetterCode() []byte {
	code := []byte{0x48, 0xb8, 0, 0, 0, 0, 0, 0, 0, 0, 0xc3}
	binary.LittleEndian.PutUint64(code[2:], testTableImageBase+0x1080)
	return code
}

func TestCodeLiteralsFollowLoaderASLRWithoutChangingPreparedImage(t *testing.T) {
	image := literalPE(literalGetterCode(), 2)
	original := bytes.Clone(image)
	p, err := NewPEImage(image)
	if err != nil {
		t.Fatal(err)
	}
	clear(image)
	build := func(loaded uint64) {
		t.Helper()
		plan, err := p.BuildFunction(peLeafRVA, 11, loaded, loaded+0x180000, loaded+0x300000, loaded+0x300100, loaded+0x300200, 1)
		if err != nil {
			t.Error(err)
			return
		}
		for _, field := range [][]byte{plan.Source[2:], plan.Original[2:], plan.Image[plan.BodyRVA+2:]} {
			if got := binary.LittleEndian.Uint64(field); got != loaded+0x1080 {
				t.Errorf("literal %#x does not match loaded image %#x", got, loaded)
			}
		}
	}
	for _, base := range []uint64{testTableImageBase, testTableImageBase - 0x10000000, testTableImageBase + 0x10000000} {
		build(base)
	}
	var wg sync.WaitGroup
	for i := range 16 {
		wg.Go(func() { build(testTableImageBase + uint64(i+1)*0x1000000) })
	}
	wg.Wait()
	if !bytes.Equal(p.data, original) {
		t.Fatal("planning rewrote the prepared image")
	}
}

func TestLegacyPELeafRebasesOnlyItsCodeLiteral(t *testing.T) {
	code := literalGetterCode()
	code = append(bytes.Clone(code[:10]), bytes.Repeat([]byte{0x90}, 8)...)
	code = append(code, 0xc3)
	image := literalPE(code, 2)
	plan, err := BuildPELeaf(image, peLeafRVA, uint32(len(code)), testTableImageBase+0x10000000, testTableImageBase+0x10180000, testTableImageBase+0x10300000, testTableImageBase+0x10300100, 1)
	if err != nil || binary.LittleEndian.Uint64(plan.Source[2:]) != testTableImageBase+0x10001080 {
		t.Fatal("legacy source literal lost loader rebasing", err)
	}
}

func TestCodeLiteralRelocationsRejectPartialAmbiguousAndNonPointerFields(t *testing.T) {
	for name, change := range map[string]func([]byte){
		"opcode":            func(b []byte) { binary.LittleEndian.PutUint16(b[0x4f8:], 0xa020) },
		"partial operand":   func(b []byte) { binary.LittleEndian.PutUint16(b[0x4f8:], 0xa023) },
		"unknown kind":      func(b []byte) { binary.LittleEndian.PutUint16(b[0x4f8:], 0x3022) },
		"duplicate":         func(b []byte) { copy(b[0x4fa:], b[0x4f8:0x4fa]) },
		"overlap":           func(b []byte) { binary.LittleEndian.PutUint16(b[0x4fa:], 0xa023) },
		"outside image":     func(b []byte) { binary.LittleEndian.PutUint64(b[0x222:], testTableImageBase+0x3000) },
		"below preferred":   func(b []byte) { binary.LittleEndian.PutUint64(b[0x222:], testTableImageBase-1) },
		"stack pointer":     func(b []byte) { b[0x221] = 0xbc },
		"wrong width":       func(b []byte) { b[0x220] = 0x40 },
		"block length":      func(b []byte) { w32(b, 0x4f4, 10) },
		"unaligned page":    func(b []byte) { w32(b, 0x4f0, 0x1001) },
		"partial directory": func(b []byte) { w32(b, peOptional+156, 9) },
		"missing directory": func(b []byte) { w32(b, peOptional+152, 0) },
	} {
		t.Run(name, func(t *testing.T) {
			image := literalPE(literalGetterCode(), 2)
			change(image)
			if _, err := BuildPEFunction(image, peLeafRVA, 11, 0x150000000, 0x150180000, 0x150300000, 0x150300100, 0x150300200, 1); !errors.Is(err, ErrUnsupported) {
				t.Fatal("unsafe literal accepted", err)
			}
		})
	}
}

func TestUnrelatedRelocationDoesNotAuthorizeAnImmediate(t *testing.T) {
	code := literalGetterCode()
	image := literalPE(code, 2)
	binary.LittleEndian.PutUint16(image[0x4f8:], 0xa080)
	plan, err := BuildPEFunction(image, peLeafRVA, uint32(len(code)), 0x150000000, 0x150180000, 0x150300000, 0x150300100, 0x150300200, 1)
	if err != nil || binary.LittleEndian.Uint64(plan.Source[2:]) != testTableImageBase+0x1080 {
		t.Fatal("an unrelated relocation changed a constant", err)
	}
}

func TestAbsoluteMemoryOperandsFollowImageRelocations(t *testing.T) {
	for _, opcode := range []byte{0xa1, 0xa3} {
		code := literalGetterCode()
		code[1] = opcode
		image := literalPE(code, 2)
		p, err := NewPEImage(image)
		if err != nil {
			t.Fatal(err)
		}
		for _, base := range []uint64{testTableImageBase - 0x10000000, testTableImageBase + 0x10000000} {
			plan, err := p.BuildFunction(peLeafRVA, uint32(len(code)), base, base+0x180000, base+0x300000, base+0x300100, base+0x300200, 1)
			if err != nil {
				t.Fatal("absolute memory operand rejected", opcode, err)
			}
			if binary.LittleEndian.Uint64(plan.Source[2:]) != base+0x1080 || binary.LittleEndian.Uint64(plan.Image[plan.BodyRVA+2:]) != base+0x1080 {
				t.Fatal("absolute memory did not follow the loader", opcode, plan.Source)
			}
		}
	}
}

func TestAbsoluteMemoryRejectsNarrowSegmentedAndPartialFields(t *testing.T) {
	for name, code := range map[string][]byte{
		"narrow operand": append([]byte{0x40, 0xa1}, make([]byte, 8)...),
		"narrow address": append([]byte{0x67, 0x48, 0xa1}, make([]byte, 8)...),
		"segmented":      append([]byte{0x65, 0x48, 0xa1}, make([]byte, 8)...),
		"byte operand":   append([]byte{0x48, 0xa0}, make([]byte, 8)...),
	} {
		t.Run(name, func(t *testing.T) {
			offset := len(code) - 8
			binary.LittleEndian.PutUint64(code[offset:], testTableImageBase+0x1080)
			code = append(code, 0xc3)
			if _, err := BuildPEFunction(literalPE(code, offset), peLeafRVA, uint32(len(code)), 0x150000000, 0x150180000, 0x150300000, 0x150300100, 0x150300200, 1); !errors.Is(err, ErrUnsupported) {
				t.Fatal("unproven absolute memory encoding accepted", err)
			}
		})
	}
	for _, offset := range []int{0, 1, 3} {
		code := literalGetterCode()
		code[1] = 0xa1
		if _, err := BuildPEFunction(literalPE(code, offset), peLeafRVA, uint32(len(code)), 0x150000000, 0x150180000, 0x150300000, 0x150300100, 0x150300200, 1); !errors.Is(err, ErrUnsupported) {
			t.Fatal("partial absolute memory relocation accepted", offset, err)
		}
	}
}

func TestSavedNonvolatileAddressLiteralsRetainFrameAndRebasing(t *testing.T) {
	for _, register := range []byte{3, 5, 6, 7, 12, 13, 14, 15} {
		code, image, literal, prologue := savedLiteralFixture(register)
		plan, err := BuildPEFunction(image, peLeafRVA, uint32(len(code)), 0x150000000, 0x150180000, 0x150300000, 0x150300100, 0x150300200, 1)
		if err != nil {
			t.Fatal("saved nonvolatile literal rejected", register, err)
		}
		if binary.LittleEndian.Uint64(plan.Source[literal:]) != 0x150001080 || binary.LittleEndian.Uint64(plan.Image[int(plan.BodyRVA)+literal:]) != 0x150001080 {
			t.Fatal("saved register lost rebasing", register)
		}
		// Rebasing does not authorize nonvolatile writes in a leaf.
		leaf := append(bytes.Clone(code[prologue:len(code)-prologue-1]), 0xc3)
		if _, err := BuildPEFunction(literalPE(leaf, 2), peLeafRVA, uint32(len(leaf)), 0x150000000, 0x150180000, 0x150300000, 0x150300100, 0x150300200, 1); !errors.Is(err, ErrUnsupported) {
			t.Fatal("nonvolatile leaf write accepted", register, err)
		}
	}
}

func savedLiteralFixture(register byte) (code, image []byte, literal, prologue int) {
	push := []byte{0x50 | register&7}
	pop := []byte{0x58 | register&7}
	rex := byte(0x48)
	if register >= 8 {
		push = append([]byte{0x41}, push...)
		pop = append([]byte{0x41}, pop...)
		rex = 0x49
	}
	code = append(bytes.Clone(push), rex, 0xb8|register&7)
	literal = len(code)
	code = append(code, make([]byte, 8)...)
	binary.LittleEndian.PutUint64(code[literal:], testTableImageBase+0x1080)
	moveREX := byte(0x48)
	if register >= 8 {
		moveREX |= 4
	}
	code = append(code, moveREX, 0x89, 0xc0|((register&7)<<3)) // MOV RAX, saved register
	code = append(code, pop...)
	code = append(code, 0xc3)
	image = literalPE(code, literal)
	copy(image[0x480:], []byte{1, byte(len(push)), 1, 0, byte(len(push)), register << 4, 0, 0})
	return code, image, literal, len(push)
}
