package x64

import (
	"bytes"
	"encoding/binary"
	"math"
	"math/bits"
	"math/rand"
	"testing"
)

type differentialOperation struct {
	kind      int
	immediate uint32
	constant  uint64
}

// Fixed-seed programs use only defined Win64/SSE2 operations. Their model
// evaluates semantics, independently of instruction decoding and relocation.
func differentialProgram(seed int64, floating bool) ([]byte, []byte, func([6]uint64) uint64) {
	random := rand.New(rand.NewSource(seed))
	code := bytes.Repeat([]byte{0x90}, 16)
	constants := make([]byte, 0, 256)
	var ops []differentialOperation
	append32 := func(op []byte, value uint32) {
		code = append(code, op...)
		code = binary.LittleEndian.AppendUint32(code, value)
	}
	readConstant := func(op []byte, value uint64) {
		displacement := 4096 + len(constants) - (len(code) + len(op) + 4)
		append32(op, uint32(int32(displacement)))
		constants = binary.LittleEndian.AppendUint64(constants, value)
	}
	if floating {
		// Convert two bounded integers exactly, then apply scalar binary64 ops.
		code = append(code, 0x89, 0xc8, 0x25, 0xff, 0xff, 0x0f, 0, 0xf2, 0x48, 0x0f, 0x2a, 0xc0)
		code = append(code, 0x89, 0xd0, 0x25, 0xff, 0xff, 0x0f, 0, 0xf2, 0x48, 0x0f, 0x2a, 0xc8, 0xf2, 0x0f, 0x58, 0xc1)
	} else {
		// All six arguments participate; fifth/sixth live beyond home slots.
		code = append(code, 0x48, 0x89, 0xc8, 0x48, 0x01, 0xd0, 0x4c, 0x31, 0xc0, 0x49, 0x0f, 0xaf, 0xc1)
		code = append(code, 0x48, 0x03, 0x44, 0x24, 40, 0x48, 0x33, 0x44, 0x24, 48)
	}
	for i, count := 0, 8+random.Intn(17); i < count; i++ {
		op := differentialOperation{kind: random.Intn(11), immediate: random.Uint32(), constant: random.Uint64()}
		if !floating && i == 0 {
			op.kind = 10
			op.immediate = op.immediate&0x0fffffff | uint32((seed-0x5eed)/2&15)<<28
		}
		if floating {
			op.kind %= 3
			values := []float64{0.1, 0.25, 0.75, 1.25, 1.5, 3.1}
			op.constant = math.Float64bits(values[random.Intn(len(values))])
			opcode := byte(0x58)
			if op.kind == 1 {
				opcode = 0x59
			} else if op.kind == 2 {
				opcode = 0x5c
			}
			readConstant([]byte{0xf2, 0x0f, opcode, 0x05}, op.constant)
		} else {
			switch op.kind {
			case 0:
				append32([]byte{0x48, 0x35}, op.immediate) // XOR
			case 1:
				append32([]byte{0x48, 0x05}, op.immediate) // ADD
			case 2:
				append32([]byte{0x48, 0x2d}, op.immediate) // SUB
			case 3:
				append32([]byte{0x48, 0x69, 0xc0}, op.immediate) // IMUL
			case 4:
				code = append(code, 0x48, 0xc1, 0xc0, byte(op.immediate&63)) // ROL
			case 5:
				code = append(code, 0x48, 0xc1, 0xc8, byte(op.immediate&63)) // ROR
			case 6:
				append32([]byte{0x48, 0xa9}, 1) // TEST, conditional ADD
				code = append(code, 0x74, 6)
				append32([]byte{0x48, 0x05}, op.immediate)
			case 7:
				append32([]byte{0x48, 0x05}, op.immediate)
				code = append(code, 0x48, 0x83, 0xd0, 0) // ADC RAX,0 consumes carry
			case 8:
				readConstant([]byte{0x48, 0x33, 0x05}, op.constant)
			case 9:
				code = append(code, 0x48, 0x89, 0xc1, 0x48, 0x81, 0xe1, 0xff, 0, 0, 0) // MOV RCX,RAX; AND RCX,255
				readConstant([]byte{0x48, 0x0f, 0xa3, 0x0d}, op.constant)              // BT [RIP+pool],RCX
				for word := 0; word < 3; word++ {
					constants = binary.LittleEndian.AppendUint64(constants, op.constant)
				}
				code = append(code, 0x48, 0x83, 0xd0, 0) // ADC RAX,0 consumes the selected bit
			case 10:
				code = append(code, 0x48, 0xba)
				code = binary.LittleEndian.AppendUint64(code, op.constant) // MOV RDX,comparison
				code = append(code, 0x48, 0x39, 0xd0)                      // CMP RAX,RDX
				append32([]byte{0x48, 0xc7, 0xc1}, op.immediate)           // MOV RCX,sign-extended replacement; preserves flags
				code = append(code, 0x48, 0x0f, 0x40|byte(op.immediate>>28), 0xc1)
			default:
				panic("unhandled differential integer operation")
			}
		}
		ops = append(ops, op)
	}
	if floating {
		code = append(code, 0x66, 0x48, 0x0f, 0x7e, 0xc0)
	} // return float bits via RAX
	code = append(code, 0xc3)
	model := func(a [6]uint64) uint64 {
		if floating {
			value := float64(a[0]&0xfffff) + float64(a[1]&0xfffff)
			for _, op := range ops {
				constant := math.Float64frombits(op.constant)
				switch op.kind {
				case 0:
					value = float64(value + constant)
				case 1:
					value = float64(value * constant)
				case 2:
					value = float64(value - constant)
				}
			}
			return math.Float64bits(value)
		}
		value := (((a[0]+a[1])^a[2])*a[3] + a[4]) ^ a[5]
		for _, op := range ops {
			immediate := uint64(int64(int32(op.immediate)))
			switch op.kind {
			case 0:
				value ^= immediate
			case 1:
				value += immediate
			case 2:
				value -= immediate
			case 3:
				value *= immediate
			case 4:
				value = bits.RotateLeft64(value, int(op.immediate&63))
			case 5:
				value = bits.RotateLeft64(value, -int(op.immediate&63))
			case 6:
				if value&1 != 0 {
					value += immediate
				}
			case 7:
				var carry uint64
				value, carry = bits.Add64(value, immediate, 0)
				value += carry
			case 8:
				value ^= op.constant
			case 9:
				value += (op.constant >> (value & 63)) & 1
			case 10:
				if differentialCondition(byte(op.immediate>>28), value, op.constant) {
					value = immediate
				}
			}
		}
		return value
	}
	return code, constants, model
}

func TestGeneratedDifferentialProgramsHaveCheckedLeafPlans(t *testing.T) {
	for i := int64(0); i < 64; i++ {
		code, _, _ := differentialProgram(0x5eed+i, i%2 != 0)
		plan, err := BuildLeaf(code, 0x100000, 0x180000, 0x300000, 0x400000, uint32(i+1))
		if err != nil || !bytes.Equal(plan.Source, code) {
			t.Fatal("generated program plan", i, err)
		}
	}
}

// Predicates use Go signed/unsigned comparisons independently of the decoder.
// Overflow and parity are defined from the subtraction performed by CMP.
func differentialCondition(condition byte, a, b uint64) bool {
	result := a - b
	overflow := (int64(a) < 0) != (int64(b) < 0) && (int64(result) < 0) != (int64(a) < 0)
	parity := bits.OnesCount8(byte(result))%2 == 0
	return [16]bool{overflow, !overflow, a < b, a >= b, a == b, a != b, a <= b, a > b, int64(result) < 0, int64(result) >= 0, parity, !parity, int64(a) < int64(b), int64(a) >= int64(b), int64(a) <= int64(b), int64(a) > int64(b)}[condition]
}

// A stress helper deliberately changes volatile state and MXCSR control bits.
func differentialClobberCode() []byte {
	var code []byte
	for _, reg := range []byte{0, 1, 2, 8, 9, 10, 11} {
		rex := byte(0x48)
		if reg >= 8 {
			rex = 0x49
		}
		code = append(code, rex, 0xb8|reg&7)
		code = binary.LittleEndian.AppendUint64(code, 0xbadf00d123456789)
	}
	for reg := byte(0); reg < 6; reg++ {
		code = append(code, 0x66, 0x0f, 0xef, 0xc0|reg<<3|reg)
	}
	code = append(code, 0x0f, 0xae, 0x15, 1, 0, 0, 0, 0xc3)
	return binary.LittleEndian.AppendUint32(code, 0x7f80)
}
