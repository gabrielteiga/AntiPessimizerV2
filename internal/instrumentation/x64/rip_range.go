package x64

import "golang.org/x/arch/x86/x86asm"

// RIP operands must retain their entire memory span, not just their first byte.
// LEA computes an address and NOP does not dereference its encoded operand;
// preserve their existing point-address policy without inventing a memory read.
type ripRange struct{ begin, end uint64 }

func checkedRIPRange(inst x86asm.Inst, target uint64) (ripRange, bool) {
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
	if width <= 0 || target == 0 || target >= maxUserAddress || uint64(width) > maxUserAddress-target {
		return ripRange{}, false
	}
	return ripRange{target, target + uint64(width)}, true
}

func (r ripRange) overlaps(begin, end uint64) bool { return r.begin < end && begin < r.end }
