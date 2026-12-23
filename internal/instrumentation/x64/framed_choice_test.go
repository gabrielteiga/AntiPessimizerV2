package x64

import (
	"bytes"
	"encoding/binary"
	"errors"
	"testing"
)

// Two complete address loads and CMOV precede a verified ADD/LEA + POP
// epilogue. These are owned encodings, not evidence of a Delphi compiler.
func framedChoiceCode(biased bool, pair [2]byte, condition byte) (code, info []byte, literals []int, epilogue int) {
	code = []byte{0x53, 0x48, 0x83, 0xec, 0x20}
	info = []byte{1, 5, 2, 0, 5, 0x32, 1, 0x30}
	if biased {
		code = []byte{0x55, 0x48, 0x83, 0xec, 0x28, 0x48, 0x8d, 0x6c, 0x24, 0x20}
		info = []byte{1, 10, 3, 0x25, 10, 3, 5, 0x42, 1, 0x50, 0, 0}
	}
	for i, register := range pair {
		rex := byte(0x48)
		if register >= 8 {
			rex = 0x49
		}
		literals = append(literals, len(code)+2)
		code = append(code, rex, 0xb8|(register&7))
		var word [8]byte
		binary.LittleEndian.PutUint64(word[:], testTableImageBase+0x1080+uint64(i)*0x20)
		code = append(code, word[:]...)
	}
	rex := byte(0x48)
	if pair[0] >= 8 {
		rex |= 4
	}
	if pair[1] >= 8 {
		rex |= 1
	}
	code = append(code, rex, 0x0f, 0x40|condition, 0xc0|((pair[0]&7)<<3)|(pair[1]&7))
	epilogue = len(code)
	if biased {
		code = append(code, 0x48, 0x8d, 0x65, 8, 0x5d)
	} else {
		code = append(code, 0x48, 0x83, 0xc4, 0x20, 0x5b)
	}
	if pair[0] >= 8 {
		code = append(code, 0x41)
	}
	code = append(code, 0xff, 0xe0|(pair[0]&7))
	return
}

func TestFramedConditionalTailsKeepBothAddressesAcrossRestoration(t *testing.T) {
	for _, biased := range []bool{false, true} {
		for condition := byte(0); condition < 16; condition++ {
			for _, pair := range [][2]byte{{0, 10}, {10, 0}, {11, 10}, {9, 8}} {
				code, info, literals, epilogue := framedChoiceCode(biased, pair, condition)
				image := literalPE(code, literals...)
				copy(image[0x480:], info)
				p, err := NewPEImage(image)
				if err != nil {
					t.Fatal(err)
				}
				plan, err := p.BuildSelectedFunction(peLeafRVA, uint32(len(code)), 0x150000000, 0x150180000, 0x150300000, 0x150300100, 0x150300200, 1, []uint32{0x1080, 0x10a0})
				if err != nil {
					t.Fatal("framed conditional transfer rejected", biased, pair, condition, err)
				}
				body := plan.Image[plan.BodyRVA:plan.Functions[1].End]
				if len(plan.TailTargets) != 2 || plan.TailTargets[0] != 0x1080 || plan.TailTargets[1] != 0x10a0 ||
					binary.LittleEndian.Uint64(plan.Source[literals[0]:]) != 0x150001080 || binary.LittleEndian.Uint64(plan.Source[literals[1]:]) != 0x1500010a0 {
					t.Fatal("transfer lost destinations, ASLR or epilogue", plan.TailTargets)
				}
				// Both epilogues must end in a direct E9 that Windows v1 can
				// unwind. JMP reg after POP would apply the frame a second time.
				firstJump, secondJump := epilogue+11, epilogue+21
				if !bytes.Equal(body[epilogue-4:epilogue], code[epilogue-4:epilogue]) || body[epilogue] != 0x0f || body[epilogue+1] != 0x80|condition ||
					int64(epilogue+6)+int64(int32(binary.LittleEndian.Uint32(body[epilogue+2:]))) != int64(firstJump+5) {
					t.Fatal("conditional dispatch changed flags or selected register", body)
				}
				for i, jump := range []int{firstJump, secondJump} {
					destination := int64(0x150180000+uint64(plan.BodyRVA)+uint64(jump+5)) + int64(int32(binary.LittleEndian.Uint32(body[jump+1:])))
					if !bytes.Equal(body[jump-5:jump], code[epilogue:epilogue+5]) || body[jump] != 0xe9 || destination != 0x150001080+int64(i)*0x20 {
						t.Fatal("conditional epilogue changed caller or destination", body)
					}
				}
				for _, selection := range [][]uint32{nil, {0x1080}, {0x10a0}, {0x1080, 0x10a1}} {
					if _, err := p.BuildSelectedFunction(peLeafRVA, uint32(len(code)), 0x150000000, 0x150180000, 0x150300000, 0x150300100, 0x150300200, 1, selection); !errors.Is(err, ErrUnsupported) {
						t.Fatal("incomplete physical selection accepted", err)
					}
				}
			}
		}
	}
}

func TestFramedConditionalTailsRejectBypassesAndIncompleteRestoration(t *testing.T) {
	for _, biased := range []bool{false, true} {
		code, info, literals, epilogue := framedChoiceCode(biased, [2]byte{11, 10}, 5)
		prologue := int(info[1])
		checkRejected := func(code []byte, offsets []int) {
			t.Helper()
			image := literalPE(code, offsets...)
			copy(image[0x480:], info)
			p, err := NewPEImage(image)
			if err != nil {
				t.Fatal(err)
			}
			if _, err := p.BuildSelectedFunction(peLeafRVA, uint32(len(code)), 0x150000000, 0x150180000, 0x150300000, 0x150300100, 0x150300200, 1, []uint32{0x1080, 0x10a0}); !errors.Is(err, ErrUnsupported) {
				t.Fatal("unproved framed choice accepted", biased, err)
			}
		}
		for _, target := range []int{prologue + 10, epilogue - 4, epilogue, epilogue + 4, epilogue + 5} {
			bypass := append(bytes.Clone(code[:prologue]), 0x75, byte(target-prologue))
			bypass = append(bypass, code[prologue:]...)
			checkRejected(bypass, []int{literals[0] + 2, literals[1] + 2})
		}
		bad := bytes.Clone(code)
		bad[epilogue+3]-- // wrong ADD size / frame-pointer bias
		checkRejected(bad, literals)
		bad = bytes.Clone(code)
		bad[epilogue+4] = 0x90 // missing POP
		checkRejected(bad, literals)
	}
}
