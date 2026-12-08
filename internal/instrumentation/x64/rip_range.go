package x64

import "golang.org/x/arch/x86/x86asm"

// Static memory operands must retain their entire span, not just their first byte.
// LEA computes an address and NOP does not dereference its encoded operand;
// preserve their existing point-address policy without inventing a memory read.
type ripRange struct {
	begin, end  uint64
	addressOnly bool
}

func checkedStaticMemoryRange(inst x86asm.Inst, target uint64) (ripRange, bool) {
	width := inst.MemBytes
	// A register bit index addresses a signed bit string, not one memory word.
	// It can reach patched code from an otherwise disjoint RIP displacement.
	switch inst.Op {
	case x86asm.BT, x86asm.BTS, x86asm.BTR, x86asm.BTC:
		bit, constant := inst.Args[1].(x86asm.Imm)
		if !constant || bit < 0 || int64(bit) >= int64(width)*8 {
			return ripRange{}, false
		}
	}
	if inst.Op == x86asm.LEA || inst.Op == x86asm.NOP {
		width = 1
	}
	if width <= 0 || target >= maxUserAddress || uint64(width) > maxUserAddress-target {
		return ripRange{}, false
	}
	return ripRange{target, target + uint64(width), inst.Op == x86asm.LEA || inst.Op == x86asm.NOP}, true
}

func (r ripRange) overlaps(begin, end uint64) bool { return r.begin < end && begin < r.end }

// All incoming branches and exception resumes must execute the index producer.
func checkedBodyMemoryRange(instructions []leafInstruction, index int, target uint64, resumeEntries map[int]bool) (ripRange, bool) {
	inst := instructions[index].inst
	switch inst.Op {
	case x86asm.BT, x86asm.BTS, x86asm.BTR, x86asm.BTC:
		reg, dynamic := inst.Args[1].(x86asm.Reg)
		if dynamic {
			maximum, ok := staticBitIndexBound(instructions, index, reg, resumeEntries)
			if !ok {
				maximum, ok = scannedBitIndexBound(instructions, index, reg, resumeEntries)
			}
			if !ok {
				maximum, ok = joinedBitIndexBound(instructions, index, reg, resumeEntries)
			}
			if !ok {
				return ripRange{}, false
			}
			// Register-indexed BT addresses whole words, even for the last partial word.
			inst.MemBytes = int((maximum/uint64(inst.MemBytes*8) + 1) * uint64(inst.MemBytes))
			inst.Args[1] = x86asm.Imm(0) // proof-only copy; original instruction is emitted
		}
	}
	return checkedStaticMemoryRange(inst, target)
}

func sameBitIndexRegister(producer x86asm.Arg, index x86asm.Reg) bool {
	if producer == index {
		return true
	}
	// A 32-bit GPR destination clears the high half of the same 64-bit register.
	return index >= x86asm.RAX && index <= x86asm.R15 && producer == x86asm.EAX+(index-x86asm.RAX)
}

func staticBitIndexBound(instructions []leafInstruction, index int, reg x86asm.Reg, resumeEntries map[int]bool) (uint64, bool) {
	current := instructions[index]
	width := current.inst.MemBytes
	if index == 0 || (width != 2 && width != 4 && width != 8) || resumeEntries[current.offset] {
		return 0, false
	}
	previous := instructions[index-1]
	if previous.kind != 0 || previous.offset+previous.inst.Len != current.offset || !sameBitIndexRegister(previous.inst.Args[0], reg) {
		return 0, false
	}
	for _, branch := range instructions {
		if (branch.kind == 2 || branch.kind == 3) && branch.target == current.offset {
			return 0, false
		}
	}
	var maximum uint64
	switch previous.inst.Op {
	case x86asm.AND:
		mask, ok := previous.inst.Args[1].(x86asm.Imm)
		if !ok || mask < 0 || mask > 65535 {
			return 0, false
		}
		maximum = uint64(mask)
	case x86asm.MOVZX:
		sourceBytes := previous.inst.MemBytes
		if source, ok := previous.inst.Args[1].(x86asm.Reg); ok {
			switch {
			case source >= x86asm.AL && source <= x86asm.R15B:
				sourceBytes = 1
			case source >= x86asm.AX && source <= x86asm.R15W:
				sourceBytes = 2
			default:
				return 0, false
			}
		}
		if sourceBytes == 2 && width == 2 {
			return 0, false
		}
		if sourceBytes != 1 && sourceBytes != 2 {
			return 0, false
		}
		maximum = uint64(1)<<(sourceBytes*8) - 1
		maximum = guardedZeroExtendBound(instructions, index, resumeEntries, maximum)
	default:
		return 0, false
	}
	// A 16-bit index is signed. The 8/16-bit bounds above are positive for
	// 32/64-bit indices; a 16-bit destination must also exclude its sign bit.
	if width == 2 && maximum >= 1<<15 {
		return 0, false
	}
	return maximum, true
}

// CMP source,limit; JA past-access; MOVZX index,source proves an unsigned
// character bound only if no branch/resume can bypass CMP or reuse stale flags.
func guardedZeroExtendBound(instructions []leafInstruction, index int, resumeEntries map[int]bool, maximum uint64) uint64 {
	if index < 3 {
		return maximum
	}
	compare, branch, producer, current := instructions[index-3], instructions[index-2], instructions[index-1], instructions[index]
	source, register := producer.inst.Args[1].(x86asm.Reg)
	limit, constant := compare.inst.Args[1].(x86asm.Imm)
	if !register || compare.inst.Op != x86asm.CMP || compare.inst.Args[0] != source || !constant || limit < 0 || uint64(limit) >= maximum || branch.kind != 3 || branch.inst.Op != x86asm.JA || branch.target < current.offset+current.inst.Len {
		return maximum
	}
	for _, jump := range instructions {
		if (jump.kind == 2 || jump.kind == 3) && jump.target > compare.offset && jump.target <= producer.offset {
			return maximum
		}
	}
	for entry := range resumeEntries {
		if entry > compare.offset && entry <= producer.offset {
			return maximum
		}
	}
	return uint64(limit)
}
