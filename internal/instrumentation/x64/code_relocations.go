package x64

import (
	"encoding/binary"
	"fmt"
	"sort"

	"golang.org/x/arch/x86/x86asm"
)

type imageRelocation struct {
	rva  uint32
	kind uint16
}

func (r imageRelocation) width() uint32 {
	switch r.kind {
	case 1, 2, 4:
		return 2
	case 3:
		return 4
	default:
		return 8
	}
}

// Keep a detached, bounded index for reuse across a selection. Unknown relocation
// kinds outside the selected code do not license interpreting them as DIR64.
func (p *PEImage) indexRelocations() error {
	fail := func() error { return fmt.Errorf("%w: invalid PE base relocation directory", ErrUnsupported) }
	if p.relocRVA == 0 && p.relocSize == 0 {
		return nil
	}
	if p.relocRVA == 0 || p.relocSize < 8 || p.relocSize > 8<<20 {
		return fail()
	}
	data, ok := p.mapped(p.relocRVA, p.relocSize, false)
	if !ok {
		return fail()
	}
	for len(data) > 0 {
		if len(data) < 8 {
			return fail()
		}
		page, size := binary.LittleEndian.Uint32(data), binary.LittleEndian.Uint32(data[4:])
		if page%4096 != 0 || size < 8 || size%4 != 0 || uint64(size) > uint64(len(data)) {
			return fail()
		}
		for at := uint32(8); at < size; at += 2 {
			entry := binary.LittleEndian.Uint16(data[at:])
			kind := entry >> 12
			if kind == 0 {
				continue
			}
			target := uint64(page) + uint64(entry&0xfff)
			record := imageRelocation{uint32(target), kind}
			if target+uint64(record.width()) > uint64(p.imageSize) {
				return fail()
			}
			p.relocations = append(p.relocations, record)
			// HIGHADJ's next word is an adjustment, not another relocation entry.
			if kind == 4 {
				at += 2
				if at >= size {
					return fail()
				}
			}
		}
		data = data[size:]
	}
	sort.Slice(p.relocations, func(i, j int) bool { return p.relocations[i].rva < p.relocations[j].rva })
	return nil
}

func volatileTailRegister(reg x86asm.Reg) bool {
	return reg == x86asm.RAX || reg == x86asm.RCX || reg == x86asm.RDX || reg >= x86asm.R8 && reg <= x86asm.R11
}

func absoluteMoveLiteral(code []byte, inst x86asm.Inst) bool {
	reg, ok := inst.Args[0].(x86asm.Reg)
	return ok && reg >= x86asm.RAX && reg <= x86asm.R15 && reg != x86asm.RSP && inst.Op == x86asm.MOV && inst.Len == 10 &&
		len(code) >= 10 && (code[0] == 0x48 || code[0] == 0x49) && code[1] >= 0xb8 && code[1] <= 0xbf
}

// The accumulator-only moffs64 form encodes an absolute address, not a RIP
// displacement. Address-size/segment overrides and narrow forms are not covered.
func absoluteMoveMemory(code []byte, inst x86asm.Inst) bool {
	if len(code) < 10 || inst.Len != 10 || inst.Op != x86asm.MOV || inst.MemBytes != 8 || code[0] != 0x48 {
		return false
	}
	memoryOperand := 1
	if code[1] == 0xa3 {
		memoryOperand = 0
	} else if code[1] != 0xa1 {
		return false
	}
	mem, ok := inst.Args[memoryOperand].(x86asm.Mem)
	return ok && mem.Base == 0 && mem.Index == 0 && mem.Segment == 0 && inst.Args[1-memoryOperand] == x86asm.RAX
}

// Windows rebases instruction immediates before the installer compares Source.
// Admit only a whole MOV r64,imm64 or accumulator moffs64 operand with one
// exact DIR64 entry and an image-relative pointer. Relocations in opcode/RIP-displacement/partial operands
// are rejected. Verified embedded tables retain their own relocation path.
func (p *PEImage) rebaseCodeLiterals(rva uint32, code, body []byte, loaded uint64, prefix int, table *indexedJumpTable) error {
	if len(p.relocations) == 0 {
		return nil
	}
	fail := func() error {
		return fmt.Errorf("%w: code relocation requires a complete image-relative MOV imm64/moffs64 DIR64 operand", ErrUnsupported)
	}
	lower := uint32(0)
	if rva >= 7 {
		lower = rva - 7
	}
	first := sort.Search(len(p.relocations), func(i int) bool { return p.relocations[i].rva >= lower })
	pending := make(map[int]bool)
	previousEnd := -1
	for _, rel := range p.relocations[first:] {
		offset := int64(rel.rva) - int64(rva)
		if offset >= int64(len(code)) {
			break
		}
		if offset+int64(rel.width()) <= 0 {
			continue
		}
		if rel.kind != 10 || offset < 0 || offset+8 > int64(len(code)) || int(offset) < previousEnd {
			return fail()
		}
		previousEnd = int(offset) + 8
		if table != nil && int(offset) >= table.data && int(offset)+8 <= table.data+len(table.targets)*8 && (int(offset)-table.data)%8 == 0 {
			continue
		}
		pending[int(offset)] = true
	}
	if len(pending) == 0 {
		return nil
	}
	if !p.validPreferredBase() {
		return fail()
	}
	for at := 0; at < len(body); {
		inst, err := x86asm.Decode(body[at:], 64)
		if err != nil || inst.Op == 0 || inst.Len < 1 || inst.Len > len(body)-at {
			return fail()
		}
		offset := at - prefix + 2
		if pending[offset] && (absoluteMoveLiteral(body[at:], inst) || absoluteMoveMemory(body[at:], inst)) {
			old := binary.LittleEndian.Uint64(code[offset:])
			if old < p.preferredBase || old-p.preferredBase >= uint64(p.imageSize) {
				return fail()
			}
			live := loaded + (old - p.preferredBase)
			binary.LittleEndian.PutUint64(code[offset:], live)
			binary.LittleEndian.PutUint64(body[at+2:], live)
			delete(pending, offset)
		}
		at += inst.Len
	}
	if len(pending) != 0 {
		return fail()
	}
	return nil
}
