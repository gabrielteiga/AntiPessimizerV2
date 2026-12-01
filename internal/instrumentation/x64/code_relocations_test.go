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
