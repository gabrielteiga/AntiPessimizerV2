package x64

import (
	"bytes"
	"encoding/binary"
	"errors"
	"strings"
	"testing"
)

type bitStringProgram struct {
	code                              []byte
	compare, branch, producer, access int
}

func makeBitStringProgram(width int, producer []byte, guard bool, opcode byte, source, pool uint64, epilogue []byte) bitStringProgram {
	p := bitStringProgram{code: bytes.Repeat([]byte{0x90}, 16), compare: -1, branch: -1}
	if guard {
		p.compare = len(p.code)
		p.code = append(p.code, 0x66, 0x81, 0xf9, 0xff, 0) // CMP CX,255
		p.branch = len(p.code)
		p.code = append(p.code, 0x77, 0) // JA skip
	}
	p.producer = len(p.code)
	p.code = append(p.code, producer...)
	p.access = len(p.code)
	if width == 16 {
		p.code = append(p.code, 0x66)
	}
	if width == 64 {
		p.code = append(p.code, 0x48)
	}
	p.code = append(p.code, 0x0f, opcode, 0x0d)
	displacement := int64(pool) - int64(source+uint64(len(p.code))+4)
	p.code = binary.LittleEndian.AppendUint32(p.code, uint32(int32(displacement)))
	p.code = append(p.code, 0x0f, 0x92, 0xc0, 0x0f, 0xb6, 0xc0) // SETC AL; MOVZX EAX,AL
	p.code = append(p.code, epilogue...)
	if guard {
		p.code[p.branch+1] = byte(len(p.code) - p.branch - 2)
		p.code = append(p.code, 0x31, 0xc0)
		p.code = append(p.code, epilogue...)
	}
	return p
}

func TestStaticBitStringBoundsCoverTheWholeProvenRange(t *testing.T) {
	for _, c := range []struct {
		name        string
		width, span int
		producer    []byte
		guard       bool
	}{
		{"byte mask", 64, 32, []byte{0x48, 0x81, 0xe1, 0xff, 0, 0, 0}, false},
		{"32-bit mask clears high half", 64, 32, []byte{0x81, 0xe1, 0xff, 0, 0, 0}, false},
		{"byte register", 64, 32, []byte{0x48, 0x0f, 0xb6, 0xc9}, false},
		{"32-bit byte destination", 64, 32, []byte{0x0f, 0xb6, 0xc9}, false},
		{"word register", 64, 8192, []byte{0x48, 0x0f, 0xb7, 0xc9}, false},
		{"32-bit word destination", 64, 8192, []byte{0x0f, 0xb7, 0xc9}, false},
		{"16-bit signed positive mask", 16, 4096, []byte{0x66, 0x81, 0xe1, 0xff, 0x7f}, false},
		{"guarded word", 64, 32, []byte{0x48, 0x0f, 0xb7, 0xc9}, true},
	} {
		t.Run(c.name, func(t *testing.T) {
			p := makeBitStringProgram(c.width, c.producer, c.guard, 0xa3, 0x101020, 0x102020, []byte{0xc3})
			flow, err := rewriteLeafBody(p.code, 0x101020, 0x180000)
			if err != nil || len(flow.dataTargets) != 1 {
				t.Fatal(err, flow.dataTargets)
			}
			span := flow.dataTargets[0]
			if span.begin != 0x102020 || span.end-span.begin != uint64(c.span) {
				t.Fatal("wrong bit-string span", span, c.span)
			}
		})
	}
	for _, producer := range [][]byte{{0x48, 0x81, 0xe1, 0, 0, 1, 0}, {0x66, 0x81, 0xe1, 0, 0x80}, {0x66, 0x0f, 0xb7, 0xc9}} {
		width := 64
		if producer[0] == 0x66 {
			width = 16
		}
		p := makeBitStringProgram(width, producer, false, 0xa3, 0x101020, 0x102020, []byte{0xc3})
		if _, err := BuildLeaf(p.code, 0x101020, 0x180000, 0x300000, 0x400000, 1); !errors.Is(err, ErrUnsupported) {
			t.Fatal("unsupported/signed-negative bound accepted", producer, err)
		}
	}
}

func TestUnsignedGuardCannotBeBypassedByBranchesOrExceptionResumes(t *testing.T) {
	const source, clone = uint64(0x101020), uint64(0x180000)
	p := makeBitStringProgram(64, []byte{0x48, 0x0f, 0xb7, 0xc9}, true, 0xa3, source, clone-32, []byte{0xc3})
	if _, err := BuildLeaf(p.code, source, clone, 0x300000, 0x400000, 1); err != nil {
		t.Fatal("guarded adjacent bitset", err)
	}
	for _, target := range []int{p.branch, p.producer, p.access} {
		bypass := bytes.Clone(p.code)
		bypass[0], bypass[1] = 0xeb, byte(target-2)
		if _, err := BuildLeaf(bypass, source, clone, 0x300000, 0x400000, 1); !errors.Is(err, ErrUnsupported) {
			t.Fatal("guard bypass accepted", target, err)
		}
	}
	image, original := scopesPE()
	framed := makeBitStringProgram(64, []byte{0x48, 0x0f, 0xb7, 0xc9}, true, 0xa3, source, clone-32, original[len(original)-6:])
	copy(framed.code[:5], original[:5])
	copy(image[0x220:], framed.code)
	w32(image, 0x404, peLeafRVA+uint32(len(framed.code)))
	w32(image, 0x494, peLeafRVA+uint32(framed.compare))
	for _, landing := range []int{framed.compare, framed.branch, framed.producer, framed.access} {
		w32(image, 0x49c, peLeafRVA+uint32(landing))
		_, err := BuildPEFunction(image, peLeafRVA, uint32(len(framed.code)), 0x100000, clone, 0x300000, 0x400000, 0x500000, 1)
		if landing == framed.compare && err != nil || landing != framed.compare && !errors.Is(err, ErrUnsupported) {
			t.Fatalf("exception bypass at%d: %v", landing, err)
		}
	}
}

type bitStringCPUCase struct {
	width    int
	mode     string
	opcode   byte
	producer []byte
}

func bitStringCPUCases() []bitStringCPUCase {
	var cases []bitStringCPUCase
	for _, width := range []int{16, 32, 64} {
		for _, mode := range []string{"mask-byte", "mask-word", "zero-byte", "zero-word", "guard-word", "zero-word32"} {
			if width == 16 && (mode == "zero-word" || mode == "guard-word" || mode == "zero-word32") || width != 64 && mode == "zero-word32" {
				continue
			}
			for _, opcode := range []byte{0xa3, 0xab, 0xb3, 0xbb} {
				var producer []byte
				if width == 16 {
					producer = append(producer, 0x66)
				}
				if width == 64 && mode != "zero-word32" {
					producer = append(producer, 0x48)
				}
				switch mode {
				case "mask-byte":
					producer = append(producer, 0x81, 0xe1, 0xff, 0)
					if width != 16 {
						producer = append(producer, 0, 0)
					}
				case "mask-word":
					producer = append(producer, 0x81, 0xe1, 0xff, 0xff)
					if width == 16 {
						producer[len(producer)-1] = 0x7f
					} else {
						producer = append(producer, 0, 0)
					}
				case "zero-byte":
					producer = append(producer, 0x0f, 0xb6, 0xc9)
				default:
					producer = append(producer, 0x0f, 0xb7, 0xc9)
				}
				cases = append(cases, bitStringCPUCase{width, mode, opcode, producer})
			}
		}
	}
	for _, width := range []int{16, 32, 64} {
		for _, mode := range []string{"scan-forward-before", "scan-reverse-before", "scan-forward-after", "scan-reverse-after", "join-forward-before", "join-reverse-before", "join-forward-after", "join-reverse-after"} {
			for _, opcode := range []byte{0xa3, 0xab, 0xb3, 0xbb} {
				cases = append(cases, bitStringCPUCase{width: width, mode: mode, opcode: opcode})
			}
		}
	}
	for _, mode := range []string{"join-wide-before", "join-wide-after"} {
		for _, opcode := range []byte{0xa3, 0xab, 0xb3, 0xbb} {
			cases = append(cases, bitStringCPUCase{width: 32, mode: mode, opcode: opcode})
		}
	}
	return cases
}

func bitStringCPUInputs() [][6]uint64 {
	var inputs [][6]uint64
	for _, v := range []uint64{0, 1, 15, 31, 63, 64, 127, 255, 256, 32767, 32768, 65535, 65536, 1 << 31, 1 << 63, 0xffffff00, 0xffffffffffffff00, ^uint64(0)} {
		inputs = append(inputs, [6]uint64{v})
	}
	return inputs
}

func bitStringCPUData() []byte { return bitStringCPUDataForCase(bitStringCPUCase{}) }
func bitStringCPUDataForCase(c bitStringCPUCase) []byte {
	size := 8192
	if strings.HasPrefix(c.mode, "join-wide-") {
		size = 131072
	}
	data := make([]byte, size)
	// Stable independent contents distinguish words, not a replicated bit mask.
	state := uint64(0x51eed)
	for i := range data {
		state ^= state << 13
		state ^= state >> 7
		state ^= state << 17
		data[i] = byte(state)
	}
	return data
}

func bitStringCPUExpected(initial []byte, mode string, width int, opcode byte, input uint64) (uint64, []byte) {
	if strings.HasPrefix(mode, "join-") {
		return joinedBitStringExpected(initial, bitStringCPUCase{width: width, mode: mode, opcode: opcode}, input)
	}
	if strings.HasPrefix(mode, "scan-") {
		return scannedBitStringExpected(initial, bitStringCPUCase{width: width, mode: mode, opcode: opcode}, input)
	}
	index := input & 255
	if mode == "zero-word" || mode == "zero-word32" || mode == "guard-word" || mode == "mask-word" {
		index = input & 65535
	}
	if mode == "mask-word" && width == 16 {
		index = input & 32767
	}
	if mode == "guard-word" && index > 255 {
		return 0, bytes.Clone(initial)
	}
	return bitStringIndexExpected(initial, opcode, index)
}

func bitStringIndexExpected(initial []byte, opcode byte, index uint64) (uint64, []byte) {
	data := bytes.Clone(initial)
	bit := byte(1 << (index & 7))
	at := index >> 3
	result := uint64(0)
	if data[at]&bit != 0 {
		result = 1
	}
	switch opcode {
	case 0xab:
		data[at] |= bit
	case 0xb3:
		data[at] &^= bit
	case 0xbb:
		data[at] ^= bit
	}
	return result, data
}
