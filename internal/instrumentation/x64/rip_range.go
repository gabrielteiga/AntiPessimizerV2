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

// Prove a register-indexed bit access stays in one word only when the
// immediately preceding AND masks that exact register on every incoming path.
// External entries into procedure interiors remain forbidden by the installer.
func checkedBodyMemoryRange(instructions []leafInstruction, index int, target uint64, resumeEntries map[int]bool) (ripRange, bool) {
	inst := instructions[index].inst
	switch inst.Op {
	case x86asm.BT, x86asm.BTS, x86asm.BTR, x86asm.BTC:
		reg, dynamic := inst.Args[1].(x86asm.Reg)
		if dynamic && index > 0 {
			previous, current := instructions[index-1], instructions[index]
			mask, constant := previous.inst.Args[1].(x86asm.Imm)
			bounded := !resumeEntries[current.offset] && previous.kind == 0 && previous.inst.Op == x86asm.AND && previous.inst.Args[0] == reg && constant && mask >= 0 && int64(mask) < int64(inst.MemBytes)*8 && previous.offset+previous.inst.Len == current.offset
			for _, branch := range instructions {
				if (branch.kind == 2 || branch.kind == 3) && branch.target == current.offset {
					bounded = false
					break
				}
			}
			if bounded {
				inst.Args[1] = x86asm.Imm(0)
			} // proof-only copy; emitted bytes retain the register
		}
	}
	return checkedStaticMemoryRange(inst, target)
}
