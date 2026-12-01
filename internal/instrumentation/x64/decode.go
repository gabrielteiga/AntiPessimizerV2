package x64

import (
	"fmt"

	"golang.org/x/arch/x86/x86asm"
)

// x86asm can report a VEX instruction's length while assigning legacy scalar
// operands (for example VMOVUPS becomes ADC). That cannot establish register,
// memory-width or control-flow safety. Stop before those encodings reach any
// planner, handler fingerprint or instruction-boundary proof. Do not scan
// immediates/displacements: vector-like bytes there are ordinary data.
func decodeX64(code []byte) (x86asm.Inst, error) {
	for at := 0; at < len(code) && at < 15; at++ {
		prefix := code[at]
		switch prefix {
		case 0xc4, 0xc5, 0x62:
			return x86asm.Inst{}, fmt.Errorf("%w: AVX/extended vector encoding is not supported", ErrUnsupported)
		case 0x8f:
			// XOP reserves map-select values >=8; legacy POP uses /0.
			if at+1 < len(code) && code[at+1]&0x1f >= 8 {
				return x86asm.Inst{}, fmt.Errorf("%w: XOP vector encoding is not supported", ErrUnsupported)
			}
		case 0xf0, 0xf2, 0xf3, 0x2e, 0x36, 0x3e, 0x26, 0x64, 0x65, 0x66, 0x67:
			continue
		default:
			if prefix >= 0x40 && prefix <= 0x4f {
				continue
			}
		}
		break
	}
	inst, err := x86asm.Decode(code, 64)
	if err != nil {
		return inst, fmt.Errorf("%w: invalid instruction: %v", ErrUnsupported, err)
	}
	return inst, nil
}
