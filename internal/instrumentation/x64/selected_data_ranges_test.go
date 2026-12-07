package x64

import (
	"bytes"
	"encoding/binary"
	"errors"
	"strings"
	"testing"
)

func TestSelectedEntryPatchesCannotChangeAnotherProceduresStaticData(t *testing.T) {
	const loaded, clone = uint64(0x150000000), uint64(0x150180000)
	build := func(image, code []byte, targets []uint32) error {
		_, err := BuildPEFunction(image, peLeafRVA, uint32(len(code)), loaded, clone, loaded+0x300000, loaded+0x300100, loaded+0x300200, 1)
		if err != nil {
			return err
		}
		p, err := NewPEImage(image)
		if err != nil {
			return err
		}
		_, err = p.BuildSelectedFunction(peLeafRVA, uint32(len(code)), loaded, clone, loaded+0x300000, loaded+0x300100, loaded+0x300200, 1, targets)
		return err
	}
	for _, target := range []uint32{0x1078, 0x1079, 0x1080, 0x1081, 0x109b, 0x109c} {
		for _, opcode := range []byte{0x8b, 0x89, 0x8d} {
			code := []byte{0x48, opcode, 0x05}
			code = binary.LittleEndian.AppendUint32(code, target-peLeafRVA-7)
			code = append(code, bytes.Repeat([]byte{0x90}, 16)...)
			code = append(code, 0xc3)
			image := scalarImage(code)
			// An unselected procedure remains unchanged, so these accesses stay valid.
			if err := build(image, code, []uint32{peLeafRVA}); err != nil {
				t.Fatal("single selection", err)
			}
			err := build(image, code, []uint32{peLeafRVA, 0x1080})
			overlaps := opcode != 0x8d && target < 0x109c && target+8 > 0x1080
			if overlaps && !errors.Is(err, ErrUnsupported) || !overlaps && err != nil {
				t.Errorf("RIP opcode=%x target=%x err=%v", opcode, target, err)
			}
		}
		for _, opcode := range []byte{0xb8, 0xa1, 0xa3} {
			code := literalGetterCode()
			code[1] = opcode
			binary.LittleEndian.PutUint64(code[2:], testTableImageBase+uint64(target))
			image := literalPE(code, 2)
			err := build(image, code, []uint32{peLeafRVA, 0x1080})
			overlaps := opcode != 0xb8 && target < 0x109c && target+8 > 0x1080
			if overlaps && !errors.Is(err, ErrUnsupported) || !overlaps && err != nil {
				t.Errorf("absolute opcode=%x target=%x err=%v", opcode, target, err)
			}
		}
	}
}

func TestHandlerCannotDiscardSelectionDataAliasProof(t *testing.T) {
	image, original := cleanupPE()
	code := append(bytes.Clone(original[:5]), 0x48, 0x8b, 0x05)
	code = binary.LittleEndian.AppendUint32(code, 0x1081-peLeafRVA-12)
	code = append(code, original[len(original)-6:]...)
	copy(image[0x220:], code)
	binary.LittleEndian.PutUint32(image[0x404:], peLeafRVA+uint32(len(code)))
	p, err := NewPEImage(image)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := p.BuildFunction(peLeafRVA, uint32(len(code)), 0x100000, 0x180000, 0x300000, 0x400000, 0x500000, 1); err != nil {
		t.Fatal("valid single handler", err)
	}
	_, err = p.BuildSelectedFunction(peLeafRVA, uint32(len(code)), 0x100000, 0x180000, 0x300000, 0x400000, 0x500000, 1, []uint32{peLeafRVA, 0x1080})
	if !errors.Is(err, ErrUnsupported) || !strings.Contains(err.Error(), "selected entry patch window") {
		t.Fatal("handler lost selection proof", err)
	}
}
