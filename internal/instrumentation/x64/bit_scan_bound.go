package x64

import "golang.org/x/arch/x86/x86asm"

// BSF/BSR yield a bounded index only for nonzero input. Keep the proof local:
// a straight-line region, at most 32 instructions, no calls or implicit writes,
// and no incoming branch/exception continuation after its defining guard.
func scannedBitIndexBound(instructions []leafInstruction, access int, index x86asm.Reg, resumes map[int]bool) (uint64, bool) {
	end := instructions[access].offset + instructions[access].inst.Len
	for at := access - 1; at >= 0 && access-at <= 32; at-- {
		d := instructions[at]
		if d.kind == 0 && (d.inst.Op == x86asm.BSF || d.inst.Op == x86asm.BSR) && sameBitIndexRegister(d.inst.Args[0], index) {
			bits := bitScanRegisterBits(d.inst.Args[0])
			if bits == 0 {
				return 0, false
			}
			start := d.offset
			guarded := at+1 < access && instructions[at+1].kind == 3 && instructions[at+1].inst.Op == x86asm.JE && instructions[at+1].target >= end
			if !guarded && at >= 2 {
				test, branch := instructions[at-2], instructions[at-1]
				source, register := d.inst.Args[1].(x86asm.Reg)
				if register && test.kind == 0 && branch.kind == 3 && branch.inst.Op == x86asm.JE && branch.target >= end && test.inst.Args[0] == source {
					switch test.inst.Op {
					case x86asm.TEST:
						guarded = test.inst.Args[1] == source
					case x86asm.CMP:
						guarded = test.inst.Args[1] == x86asm.Imm(0)
					case x86asm.AND:
						guarded = true // ZF describes the entire destination/source value
					}
					if guarded {
						start = test.offset
					}
				}
			}
			if !guarded {
				return 0, false
			}
			for _, branch := range instructions {
				if (branch.kind == 2 || branch.kind == 3) && branch.target > start && branch.target < end {
					return 0, false
				}
			}
			for entry := range resumes {
				if entry > start && entry < end {
					return 0, false
				}
			}
			return uint64(bits - 1), true
		}
		if !preservesBitIndex(d, index) {
			return 0, false
		}
	}
	return 0, false
}

func bitScanRegisterBits(arg x86asm.Arg) int {
	r, ok := arg.(x86asm.Reg)
	if !ok {
		return 0
	}
	switch {
	case r >= x86asm.AX && r <= x86asm.R15W:
		return 16
	case r >= x86asm.EAX && r <= x86asm.R15L:
		return 32
	case r >= x86asm.RAX && r <= x86asm.R15:
		return 64
	}
	return 0
}

func bitIndexFamily(arg x86asm.Arg) x86asm.Reg {
	r, ok := arg.(x86asm.Reg)
	if !ok {
		return 0
	}
	switch {
	case r >= x86asm.AL && r <= x86asm.BL:
		return x86asm.RAX + r - x86asm.AL
	case r >= x86asm.AH && r <= x86asm.BH:
		return x86asm.RAX + r - x86asm.AH
	case r >= x86asm.SPB && r <= x86asm.R15B:
		return x86asm.RSP + r - x86asm.SPB
	case r >= x86asm.AX && r <= x86asm.R15W:
		return x86asm.RAX + r - x86asm.AX
	case r >= x86asm.EAX && r <= x86asm.R15L:
		return x86asm.RAX + r - x86asm.EAX
	case r >= x86asm.RAX && r <= x86asm.R15:
		return r
	}
	return 0
}

func preservesBitIndex(d leafInstruction, index x86asm.Reg) bool {
	if d.kind == 3 {
		return true // incoming edges are checked separately; outgoing edges skip access
	}
	if d.kind != 0 {
		return false
	}
	switch d.inst.Op {
	case x86asm.NOP, x86asm.CMP, x86asm.TEST, x86asm.BT:
		return true
	case x86asm.MOV, x86asm.MOVZX, x86asm.MOVSX, x86asm.MOVSXD, x86asm.LEA,
		x86asm.AND, x86asm.OR, x86asm.XOR, x86asm.ADD, x86asm.SUB, x86asm.ADC, x86asm.SBB,
		x86asm.SHL, x86asm.SHR, x86asm.SAR, x86asm.ROL, x86asm.ROR, x86asm.BSF, x86asm.BSR:
		return bitIndexFamily(d.inst.Args[0]) != bitIndexFamily(index)
	}
	return false // implicit destinations and unknown operations invalidate the proof
}
