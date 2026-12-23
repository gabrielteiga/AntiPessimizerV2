package x64

import (
	"bytes"
	"encoding/binary"
	"fmt"
	"testing"
)

func TestFramedConditionalTailsMatchCPUForEveryCondition(t *testing.T) {
	path := compileCPUOracle(t)
	var inputs [][6]uint64
	for _, pair := range [][2]uint64{{0, 0}, {0, 1}, {1, 0}, {0, ^uint64(0)}, {^uint64(0), 0}, {1 << 63, 1}, {1<<63 - 1, ^uint64(0)}, {3, 1}, {4, 1}, {0x55, 0x22}, {1 << 63, 1 << 63}, {^uint64(0), ^uint64(0)}} {
		inputs = append(inputs, [6]uint64{pair[0], pair[1], 3, 5, 7, 11})
	}
	for _, biased := range []bool{false, true} {
		for condition := byte(0); condition < 16; condition++ {
			for _, registers := range [][2]byte{{0, 10}, {10, 0}, {11, 10}} {
				t.Run(fmt.Sprintf("frame%t-condition%d-registers%v", biased, condition, registers), func(t *testing.T) {
					runCPUOracle(t, path, 4096, inputs, func(base, _ uint64) cpuOracleProgram {
						code, info, literals, _ := framedChoiceCode(biased, registers, condition)
						prologue := int(info[1])
						code = append(append(bytes.Clone(code[:prologue]), 0x48, 0x39, 0xd1), code[prologue:]...) // CMP RCX,RDX
						image := literalPE(code, literals[0]+3, literals[1]+3)
						copy(image[0x480:], info)
						p, err := NewPEImage(image)
						if err != nil {
							t.Fatal(err)
						}
						plan, err := p.BuildSelectedFunction(peLeafRVA, uint32(len(code)), base-uint64(peLeafRVA), base+8192, base+32768, base+32768, base+32768, 1, []uint32{0x1080, 0x10a0})
						if err != nil {
							t.Fatal(err)
						}
						// The original procedure and both distinct callees occupy the
						// oracle's RX source page. The mutable data pool stays empty.
						code = bytes.Clone(plan.Source)
						for i, offset := range []int{0x1080 - peLeafRVA, 0x10a0 - peLeafRVA} {
							code = append(code, bytes.Repeat([]byte{0xcc}, offset-len(code))...)
							code = append(code, 0x48, 0x89, 0xc8, 0x48, 0x01, 0xd0, 0x4c, 0x01, 0xc0, 0x4c, 0x01, 0xc8,
								0x48, 0x03, 0x44, 0x24, 40, 0x48, 0x03, 0x44, 0x24, 48, 0x48, 0x05)
							code = binary.LittleEndian.AppendUint32(code, uint32(100+i*100))
							code = append(code, 0xc3)
						}
						return cpuOracleProgram{code: code, image: plan.Image, model: func(args [6]uint64) (uint64, []byte) {
							value := uint64(100)
							if differentialCondition(condition, args[0], args[1]) {
								value = 200
							}
							for _, arg := range args {
								value += arg
							}
							return value, nil
						}}
					})
				})
			}
		}
	}
	// This executes native instructions through ms_abi, not Windows unwinding.
	t.Log("1152 original/clone CPU comparisons, six Win64 arguments, all 16 CMP conditions and two restored frames")
}
