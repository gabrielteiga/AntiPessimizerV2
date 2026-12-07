package x64

import (
	"bytes"
	"encoding/binary"
	"errors"
	"testing"
)

func literalTailCode(register byte, framed bool) ([]byte, int) {
	var code []byte
	if framed {
		code = []byte{0x53, 0x48, 0x83, 0xec, 32}
	}
	rex := byte(0x48)
	if register >= 8 {
		rex = 0x49
	}
	offset := len(code) + 2
	code = append(code, rex, 0xb8|(register&7))
	code = append(code, make([]byte, 8)...)
	binary.LittleEndian.PutUint64(code[offset:], testTableImageBase+0x1080)
	if framed {
		code = append(code, 0x48, 0x83, 0xc4, 32, 0x5b)
	}
	if register >= 8 {
		code = append(code, 0x41)
	}
	code = append(code, 0xff, 0xe0|(register&7))
	return code, offset
}

func TestSelectedAbsoluteTailsVerifyAllVolatileRegistersAndRestoration(t *testing.T) {
	for _, register := range []byte{0, 1, 2, 8, 9, 10, 11} {
		for _, framed := range []bool{false, true} {
			code, offset := literalTailCode(register, framed)
			image := literalPE(code, offset)
			if framed {
				copy(image[0x480:], []byte{1, 5, 2, 0, 5, 0x32, 1, 0x30})
			}
			p, err := NewPEImage(image)
			if err != nil {
				t.Fatal(err)
			}
			build := func(selection []uint32) (FunctionPlan, error) {
				return p.BuildSelectedFunction(peLeafRVA, uint32(len(code)), 0x150000000, 0x150180000, 0x150300000, 0x150300100, 0x150300200, 1, selection)
			}
			plan, err := build([]uint32{0x1080})
			if err != nil {
				t.Fatal("static register tail rejected", register, framed, err)
			}
			body := plan.Image[plan.BodyRVA:plan.Functions[1].End]
			end := len(body)
			destination := int64(0x150180000+uint64(plan.BodyRVA)+uint64(end)) + int64(int32(binary.LittleEndian.Uint32(body[end-4:])))
			if body[end-5] != 0xe9 || destination != 0x150001080 || len(plan.TailTargets) != 1 || plan.TailTargets[0] != 0x1080 || binary.LittleEndian.Uint64(plan.Source[offset:]) != 0x150001080 {
				t.Fatal("static transfer or live source changed", body, plan.TailTargets)
			}
			for _, selection := range [][]uint32{nil, {0x1081}} {
				if _, err := build(selection); !errors.Is(err, ErrUnsupported) {
					t.Fatal("unselected literal tail accepted", err)
				}
			}
		}
	}
}

func TestStaticRegisterPairKeepsBothConditionalDestinations(t *testing.T) {
	for condition := byte(0); condition < 16; condition++ {
		for _, pair := range [][2]byte{{0, 10}, {10, 0}, {11, 10}, {9, 8}} {
			code, first := literalTailCode(pair[0], false)
			code = code[:10]
			second := len(code) + 2
			rex := byte(0x48)
			if pair[1] >= 8 {
				rex = 0x49
			}
			code = append(code, rex, 0xb8|(pair[1]&7))
			code = append(code, make([]byte, 8)...)
			binary.LittleEndian.PutUint64(code[second:], testTableImageBase+0x10a0)
			rex = 0x48
			if pair[0] >= 8 {
				rex |= 4
			}
			if pair[1] >= 8 {
				rex |= 1
			}
			code = append(code, rex, 0x0f, 0x40|condition, 0xc0|((pair[0]&7)<<3)|(pair[1]&7))
			if pair[0] >= 8 {
				code = append(code, 0x41)
			}
			code = append(code, 0xff, 0xe0|(pair[0]&7))
			image := literalPE(code, first, second)
			p, err := NewPEImage(image)
			if err != nil {
				t.Fatal(err)
			}
			plan, err := p.BuildSelectedFunction(peLeafRVA, uint32(len(code)), 0x150000000, 0x150180000, 0x150300000, 0x150300100, 0x150300200, 1, []uint32{0x1080, 0x10a0})
			if err != nil {
				t.Fatal("conditional literal pair rejected", pair, err)
			}
			body := plan.Image[plan.BodyRVA:plan.Functions[1].End]
			if len(plan.TailTargets) != 2 || !bytes.Equal(body[20:], code[20:]) {
				t.Fatal("conditional register transfer changed", body)
			}
			if _, err := p.BuildSelectedFunction(peLeafRVA, uint32(len(code)), 0x150000000, 0x150180000, 0x150300000, 0x150300100, 0x150300200, 1, []uint32{0x1080}); !errors.Is(err, ErrUnsupported) {
				t.Fatal("missing conditional target accepted", err)
			}
			// A branch into the second load, CMOV or JMP must not bypass the proof.
			jumpStart := len(code) - 2
			if pair[0] >= 8 {
				jumpStart--
			}
			for _, target := range []int{10, 20, jumpStart} {
				bypass := append([]byte{0x75, byte(target)}, code...)
				bad := literalPE(bypass, first+2, second+2)
				badPE, err := NewPEImage(bad)
				if err != nil {
					t.Fatal(err)
				}
				if _, err := badPE.BuildSelectedFunction(peLeafRVA, uint32(len(bypass)), 0x150000000, 0x150180000, 0x150300000, 0x150300100, 0x150300200, 1, []uint32{0x1080, 0x10a0}); !errors.Is(err, ErrUnsupported) {
					t.Fatal("bypass accepted", err)
				}
			}
		}
	}
}
