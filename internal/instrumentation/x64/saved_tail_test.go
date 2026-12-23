package x64

import (
	"bytes"
	"encoding/binary"
	"errors"
	"testing"
)

func savedTailFixture(biased, far bool, kind byte) (image, code, info []byte, restoration int, literals []int) {
	code = []byte{0x48, 0x83, 0xec, 72, 0x48, 0x89, 0x5c, 0x24, 48, 0xf3, 0x0f, 0x7f, 0x74, 0x24, 32}
	info = []byte{1, 15, 0, 0}
	xmmEnd, gprEnd := byte(15), byte(9)
	if biased {
		code = []byte{0x55, 0x48, 0x83, 0xec, 64, 0x48, 0x8d, 0x6c, 0x24, 32, 0x48, 0x89, 0x5d, 16, 0xf3, 0x0f, 0x7f, 0x75, 0}
		info = []byte{1, 19, 0, 0x25}
		xmmEnd, gprEnd = 19, 14
	}
	if far {
		info = append(info, xmmEnd, 0x69, 32, 0, 0, 0, gprEnd, 0x35, 48, 0, 0, 0)
	} else {
		info = append(info, xmmEnd, 0x68, 2, 0, gprEnd, 0x34, 6, 0)
	}
	if biased {
		info = append(info, 10, 3, 5, 0x72, 1, 0x50)
	} else {
		info = append(info, 4, 0x82)
	}
	info[2] = byte((len(info) - 4) / 2)
	if info[2]&1 != 0 {
		info = append(info, 0, 0)
	}
	code = append(code, 0xbb, 7, 0, 0, 0, 0x66, 0x0f, 0xef, 0xf6) // clobber saved RBX/XMM6
	if kind != 0 {
		literals = append(literals, len(code)+2)
		code = append(code, 0x49, 0xbb)
		code = binary.LittleEndian.AppendUint64(code, testTableImageBase+0x1080)
	}
	if kind == 2 {
		literals = append(literals, len(code)+2)
		code = append(code, 0x49, 0xba)
		code = binary.LittleEndian.AppendUint64(code, testTableImageBase+0x10a0)
		code = append(code, 0x4d, 0x0f, 0x45, 0xda)
	}
	restoration = len(code)
	if biased {
		code = append(code, 0xf3, 0x0f, 0x6f, 0x75, 0, 0x48, 0x8b, 0x5d, 16, 0x48, 0x8d, 0x65, 32, 0x5d)
	} else {
		code = append(code, 0xf3, 0x0f, 0x6f, 0x74, 0x24, 32, 0x48, 0x8b, 0x5c, 0x24, 48, 0x48, 0x83, 0xc4, 72)
	}
	if kind == 0 {
		code = append(code, 0xe9, 0, 0, 0, 0)
		binary.LittleEndian.PutUint32(code[len(code)-4:], 0x1080-peLeafRVA-uint32(len(code)))
	} else {
		code = append(code, 0x41, 0xff, 0xe3)
	}
	image = literalPE(code, literals...)
	copy(image[0x480:], info)
	return
}

func TestSavedRegisterTailFramesPreserveEveryReloadAndDestination(t *testing.T) {
	for _, biased := range []bool{false, true} {
		for _, far := range []bool{false, true} {
			for kind := byte(0); kind < 3; kind++ {
				image, code, info, restoration, _ := savedTailFixture(biased, far, kind)
				p, err := NewPEImage(image)
				if err != nil {
					t.Fatal(err)
				}
				plan, err := p.BuildSelectedFunction(peLeafRVA, uint32(len(code)), 0x150000000, 0x150180000, 0x150300000, 0x150300100, 0x150300200, 1, []uint32{0x1080, 0x10a0})
				if err != nil {
					t.Fatal("saved-register tail rejected", biased, far, kind, err)
				}
				body := plan.Image[plan.BodyRVA:plan.Functions[1].End]
				jumpBytes, shift, copies := 3, 0, 1
				if kind == 0 {
					jumpBytes = 5
				}
				if kind == 2 {
					shift, copies = 6, 2
				}
				wanted := code[restoration : len(code)-jumpBytes]
				for i := 0; i < copies; i++ {
					start := restoration + shift + i*(len(wanted)+5)
					if !bytes.Equal(body[start:start+len(wanted)], wanted) || body[start+len(wanted)] != 0xe9 {
						t.Fatal("saved tail lost a reload or recognized epilogue", body)
					}
					jump := start + len(wanted)
					target := int64(0x150180000+uint64(plan.BodyRVA)+uint64(jump+5)) + int64(int32(binary.LittleEndian.Uint32(body[jump+1:])))
					if target != 0x150001080+int64(i)*0x20 {
						t.Fatal("saved tail changed its selected destination", target)
					}
				}
				copied := plan.Image[plan.Functions[1].Unwind:]
				if copied[0] != 17 || !bytes.Equal(copied[1:len(info)], info[1:]) {
					t.Fatal("tail changed original save/unwind actions")
				}
			}
		}
	}
}

func TestSavedRegisterTailFramesRejectAliasedSaveSlots(t *testing.T) {
	for _, far := range []bool{false, true} {
		image, code, _, restoration, _ := savedTailFixture(false, far, 0)
		// Keep the stores, reloads and metadata consistent with each other,
		// but overlap RBX's eight bytes with half of XMM6's sixteen bytes.
		image[0x220+8] = 40
		image[0x220+restoration+10] = 40
		if far {
			w32(image, 0x480+12, 40)
		} else {
			binary.LittleEndian.PutUint16(image[0x480+10:], 5)
		}
		p, err := NewPEImage(image)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := p.BuildSelectedFunction(peLeafRVA, uint32(len(code)), 0x150000000, 0x150180000, 0x150300000, 0x150300100, 0x150300200, 1, []uint32{0x1080}); !errors.Is(err, ErrUnsupported) {
			t.Fatal("overlapping primary save slots authorized a tail", far, err)
		}
	}
}

func TestSavedRegisterTailFramesRejectSkippedOrChangedReloads(t *testing.T) {
	for _, biased := range []bool{false, true} {
		for _, far := range []bool{false, true} {
			image, code, _, restoration, _ := savedTailFixture(biased, far, 0)
			check := func(b []byte, extent int) {
				t.Helper()
				p, err := NewPEImage(b)
				if err != nil {
					t.Fatal(err)
				}
				if _, err := p.BuildSelectedFunction(peLeafRVA, uint32(extent), 0x150000000, 0x150180000, 0x150300000, 0x150300100, 0x150300200, 1, []uint32{0x1080}); !errors.Is(err, ErrUnsupported) {
					t.Fatal("saved tail bypassed a required restore", biased, far, err)
				}
			}
			bad := bytes.Clone(image)
			bad[0x220+restoration+3] ^= 8 // reload XMM7 instead of XMM6
			check(bad, len(code))
			bad = bytes.Clone(image)
			displacement := restoration + 5
			if biased {
				displacement--
			}
			bad[0x220+displacement] += 16 // wrong XMM slot
			check(bad, len(code))
			// A branch may enter the first reload, never its remaining suffix.
			badCode := append(bytes.Clone(code[:restoration]), 0x75, byte(displacement-restoration+1))
			badCode = append(badCode, code[restoration:]...)
			binary.LittleEndian.PutUint32(badCode[len(badCode)-4:], 0x1080-peLeafRVA-uint32(len(badCode)))
			bad = bytes.Clone(image)
			copy(bad[0x220:], badCode)
			w32(bad, 0x404, peLeafRVA+uint32(len(badCode)))
			check(bad, len(badCode))
		}
	}
}
