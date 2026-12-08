package x64

import "golang.org/x/arch/x86/x86asm"

// Joining paths must establish a bound independently. This backward proof never
// guesses a value for entry/resume registers, calls or cyclic dependencies.
// The span limit bounds arithmetic and work; it does not allocate target data.
const maxJoinedBitIndex = uint64(1<<20 - 1)

type bitIndexProof struct {
	instructions []leafInstruction
	predecessors [][]int
	resumes      map[int]bool
	register     x86asm.Reg
	state        []byte // 1=visiting, 2=proved, 3=unknown
	bounds       []uint64
	remaining    int
}

func joinedBitIndexBound(instructions []leafInstruction, access int, register x86asm.Reg, resumes map[int]bool) (uint64, bool) {
	width := instructions[access].inst.MemBytes
	if width != 2 && width != 4 && width != 8 {
		return 0, false
	}
	p := bitIndexProof{instructions: instructions, predecessors: make([][]int, len(instructions)), resumes: resumes,
		register: register, state: make([]byte, len(instructions)), bounds: make([]uint64, len(instructions)), remaining: 256}
	offsets := make(map[int]int, len(instructions))
	for i, d := range instructions {
		offsets[d.offset] = i
	}
	for i, d := range instructions {
		if d.kind == 2 || d.kind == 3 {
			target, ok := offsets[d.target]
			if !ok {
				return 0, false
			}
			p.predecessors[target] = append(p.predecessors[target], i)
		}
		if i+1 < len(instructions) && (d.kind == 0 || d.kind == 3 || d.kind == 4 || d.kind == 7) {
			p.predecessors[i+1] = append(p.predecessors[i+1], i)
		}
	}
	maximum, ok := p.before(access)
	if !ok || maximum > maxJoinedBitIndex || width == 2 && maximum >= 1<<15 {
		return 0, false
	}
	return maximum, true
}

func (p *bitIndexProof) before(at int) (uint64, bool) {
	if at == 0 || p.resumes[p.instructions[at].offset] || len(p.predecessors[at]) == 0 {
		return 0, false
	}
	var maximum uint64
	for _, from := range p.predecessors[at] {
		bound, ok := p.edge(from, at)
		if !ok {
			return 0, false
		}
		maximum = max(maximum, bound)
	}
	return maximum, true
}

func (p *bitIndexProof) edge(from, to int) (uint64, bool) {
	d := p.instructions[from]
	// A scan's ZF describes its own memory/register input. Only the nonzero
	// fallthrough of the immediately following JE can use its defined result.
	if from > 0 && to == from+1 && d.kind == 3 && d.inst.Op == x86asm.JE && d.target != p.instructions[to].offset &&
		!p.resumes[d.offset] && p.onlyPredecessor(from, from-1) {
		scan := p.instructions[from-1]
		if scan.kind == 0 && (scan.inst.Op == x86asm.BSF || scan.inst.Op == x86asm.BSR) && sameBitIndexRegister(scan.inst.Args[0], p.register) {
			if bits := bitScanRegisterBits(scan.inst.Args[0]); bits != 0 {
				return uint64(bits - 1), true
			}
		}
	}
	return p.after(from)
}

func (p *bitIndexProof) after(at int) (uint64, bool) {
	if p.state[at] != 0 {
		return p.bounds[at], p.state[at] == 2
	}
	if p.remaining == 0 {
		return 0, false
	}
	p.remaining--
	p.state[at] = 1
	d := p.instructions[at]
	var bound uint64
	var ok bool
	if d.kind == 0 && sameBitIndexRegister(d.inst.Args[0], p.register) && d.inst.Op != x86asm.CMP && d.inst.Op != x86asm.TEST && d.inst.Op != x86asm.BT {
		bound, ok = p.producer(at)
	} else if preservesBitIndex(d, p.register) || d.kind == 2 {
		bound, ok = p.before(at)
	}
	p.state[at] = 3
	if ok && bound <= maxJoinedBitIndex {
		p.bounds[at], p.state[at] = bound, 2
	}
	return p.bounds[at], p.state[at] == 2
}

func (p *bitIndexProof) producer(at int) (uint64, bool) {
	d := p.instructions[at]
	switch d.inst.Op {
	case x86asm.AND:
		mask, ok := d.inst.Args[1].(x86asm.Imm)
		return uint64(mask), ok && mask >= 0 && mask <= 65535
	case x86asm.MOVZX:
		bits := d.inst.MemBytes * 8
		if source, ok := d.inst.Args[1].(x86asm.Reg); ok {
			switch {
			case source >= x86asm.AL && source <= x86asm.R15B:
				bits = 8
			case source >= x86asm.AX && source <= x86asm.R15W:
				bits = 16
			default:
				return 0, false
			}
		}
		// Reject the undocumented non-widening word form, as on the local path.
		if (bits != 8 && bits != 16) || bitScanRegisterBits(d.inst.Args[0]) <= bits {
			return 0, false
		}
		return uint64(1)<<bits - 1, true
	case x86asm.SHR:
		bits := bitScanRegisterBits(d.inst.Args[0])
		shift, immediate := d.inst.Args[1].(x86asm.Imm)
		if bits == 0 || !immediate {
			return 0, false
		}
		countMask := uint64(31)
		if bits == 64 {
			countMask = 63
		}
		value := ^uint64(0)
		if bits < 64 {
			value = uint64(1)<<bits - 1
		}
		value >>= uint64(shift) & countMask
		return value, value <= maxJoinedBitIndex
	case x86asm.BSF, x86asm.BSR:
		if at < 2 || p.resumes[d.offset] || !p.onlyPredecessor(at, at-1) {
			return 0, false
		}
		test, branch := p.instructions[at-2], p.instructions[at-1]
		source, register := d.inst.Args[1].(x86asm.Reg)
		if !register || branch.kind != 3 || branch.inst.Op != x86asm.JE || branch.target == d.offset ||
			p.resumes[branch.offset] || !p.onlyPredecessor(at-1, at-2) || test.kind != 0 || test.inst.Args[0] != source {
			return 0, false
		}
		nonzero := test.inst.Op == x86asm.TEST && test.inst.Args[1] == source ||
			test.inst.Op == x86asm.CMP && test.inst.Args[1] == x86asm.Imm(0) || test.inst.Op == x86asm.AND
		bits := bitScanRegisterBits(d.inst.Args[0])
		return uint64(bits - 1), nonzero && bits != 0
	}
	return 0, false
}

func (p *bitIndexProof) onlyPredecessor(at, from int) bool {
	return len(p.predecessors[at]) == 1 && p.predecessors[at][0] == from
}
