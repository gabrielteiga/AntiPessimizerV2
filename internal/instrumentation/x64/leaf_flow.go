package x64

import (
	"bytes"
	"encoding/binary"
	"fmt"

	"golang.org/x/arch/x86/x86asm"
)

type leafInstruction struct {
	absolute uint64

	offset, relocated, length int
	inst                      x86asm.Inst
	kind                      byte // 0=ordinary, 1=return, 2=jump, 3=conditional, 4=call, 5=direct tail, 6=indirect tail, 7=conditional tail
	condition                 byte
	target                    int
	requiresPrevious          bool
	choiceJump                int
	alternative               uint64
	restoration               []byte
}
type leafBody struct {
	code        []byte
	overwrite   int
	exitRVA     uint32
	dataTargets []ripRange
	tailTargets []uint64
	pcMap       []pcMapping
}

type pcMapping struct{ original, relocated uint16 }

// rewriteLeafBody widens internal relative branches and redirects every RET.
// Every target must be a decoded instruction boundary inside this procedure.
// No direct/indirect calls, external branches or implicit stack changes exist in
// this subset. The copied body therefore remains a native leaf for unwind.
func rewriteLeafBody(code []byte, source, base uint64) (leafBody, error) {
	return rewriteFunctionBody(code, source, base, false, 0)
}
func rewriteFunctionBody(code []byte, source, base uint64, framed bool, prologue int) (leafBody, error) {
	return rewriteFunctionWithPatch(code, source, base, framed, prologue, JumpSize, false)
}
func rewriteFunctionWithPatch(code []byte, source, base uint64, framed bool, prologue, patchSize int, nativeFunction bool) (leafBody, error) {
	return rewriteSelectedFunction(code, source, base, framed, prologue, patchSize, nativeFunction, false, false, nil, nil, nil)
}
func rewriteSelectedFunction(code []byte, source, base uint64, framed bool, prologue, patchSize int, nativeFunction, savedRBX, restoreRDI bool, selected map[uint64]bool, restored map[int]int, resumeEntries map[int]bool) (leafBody, error) {
	fail := func(reason string) (leafBody, error) {
		return leafBody{}, fmt.Errorf("%w: leaf: %s", ErrUnsupported, reason)
	}
	if len(code) < patchSize {
		return fail("procedure is smaller than the entry jump")
	}
	var instructions []leafInstruction
	offsets := map[int]int{}
	total, overwrite := 0, 0
	var tailTargets []uint64
	stackProbe := -1
	move := nativeFunction && !framed && prologue == 0 && reviewedDelphiMove(code)
	for offset := 0; offset < len(code); {
		inst, err := decodeX64(code[offset:])
		if move {
			inst, err = decodeDelphiMove(code[offset:])
		}
		if err != nil {
			return leafBody{}, err
		}
		if inst.Op == 0 || inst.Len == 0 || inst.Len > len(code)-offset {
			return fail("invalid instruction")
		}
		for _, p := range inst.Prefix {
			if p&x86asm.PrefixInvalid != 0 || p&0xff == x86asm.PrefixLOCK && (!nativeFunction || !lockedMemoryOperation(inst)) {
				return fail("unsupported prefix")
			}
		}
		if stringOperations[inst.Op.String()] && (!nativeFunction || !framed || inst.AddrSize != 64) {
			return fail("string operation requires a verified native frame and 64-bit addresses")
		}
		d := leafInstruction{offset: offset, relocated: total, length: inst.Len, inst: inst}
		switch {
		case inst.Op == x86asm.RET:
			if inst.Len != 1 || code[offset] != 0xc3 {
				return fail("only near RET is supported")
			}
			d.kind = 1
			d.length = JumpSize
			if restoreRDI {
				d.length++
			}
		case inst.Op == x86asm.JMP && (code[offset] == 0xeb && inst.Len == 2 || code[offset] == 0xe9 && inst.Len == 5):
			d.kind = 2
			d.length = 5
		case nativeFunction && inst.Op == x86asm.JMP && verifiedRegisterTail(code[offset:], inst):
			reg := inst.Args[0].(x86asm.Reg)
			var targets []uint64
			var start int
			if framed || prologue != 0 {
				epilogue, ok := restored[offset]
				if !ok || offsets[epilogue] == 0 {
					return fail("indirect tail jump requires verified stack restoration")
				}
				// Resolve the complete assignment immediately before restoration.
				// ADD/LEA RSP and nonvolatile POPs cannot change this volatile
				// destination. Mark the loads, CMOV and epilogue as one sequence
				// below so no branch can enter after an address was established.
				targets, start = indirectTailTargets(code, source, instructions[:offsets[epilogue]], reg)
				if len(targets) != 0 && instructions[start].offset < prologue {
					return fail("indirect tail destination must be loaded after the prologue")
				}
			} else {
				targets, start = indirectTailTargets(code, source, instructions, reg)
			}
			if len(targets) == 0 {
				return fail("indirect tail jump requires an exact selected destination")
			}
			for _, target := range targets {
				if target >= source && target < source+uint64(len(code)) || !selected[target] {
					return fail("indirect tail jump requires an exact selected destination")
				}
			}
			for i := start + 1; i < len(instructions); i++ {
				instructions[i].requiresPrevious = true
			}
			d.kind, d.requiresPrevious = 6, true
			if len(targets) == 1 {
				d.kind, d.length, d.absolute = 5, 5, targets[0]
			} else if framed || prologue != 0 {
				// Windows v1 does not recognize JMP reg as an epilogue. Keep
				// CMOV's chosen register, then branch on its unchanged flags
				// before restoration to two identical epilogues with direct JMPs.
				// No stack or argument register is added to the dispatch.
				epilogue := restored[offset]
				cmov := offsets[epilogue] - 1
				instructions[cmov].choiceJump = offset
				instructions[cmov].condition = code[instructions[cmov].offset+2] & 15
				instructions[cmov].length += 6
				for i := cmov + 1; i < len(instructions); i++ {
					instructions[i].relocated += 6
				}
				total += 6
				d.relocated += 6
				d.restoration = code[epilogue:offset]
				d.kind, d.length, d.absolute, d.alternative = 5, 10+len(d.restoration), targets[0], targets[1]
			}
			tailTargets = append(tailTargets, targets...)
		case inst.Len == 2 && code[offset] >= 0x70 && code[offset] <= 0x7f:
			d.kind = 3
			d.condition = code[offset] & 15
			d.length = 6
			if nativeFunction && prologue >= 9 && offset <= prologue-9 && verifiedInlineStackProbe(code, offset) {
				stackProbe = offset
				d.length = 2 // unwind offsets inside the prologue must remain exact
			}
		case inst.Len == 6 && code[offset] == 0x0f && code[offset+1] >= 0x80 && code[offset+1] <= 0x8f:
			d.kind = 3
			d.condition = code[offset+1] & 15
			d.length = 6
		case framed && inst.Op == x86asm.CALL && code[offset] == 0xe8 && inst.Len == 5:
			d.kind = 4
			rel, ok := inst.Args[0].(x86asm.Rel)
			if !ok {
				return fail("invalid relative call")
			}
			target, ok := address(source+uint64(offset+inst.Len), int64(rel))
			if !ok || target == 0 || target >= maxUserAddress {
				return fail("invalid call target")
			}
			if target > source && target < source+uint64(len(code)) {
				return fail("call into procedure interior")
			}
			d.absolute = target
		case inst.Op == x86asm.RDTSC:
			// RDTSC produces EDX:EAX without changing stack state. Preserve
			// the precise encoding and keep it in the full native planner.
			if !nativeFunction || inst.Len != 2 || code[offset] != 0x0f || code[offset+1] != 0x31 {
				return fail("unsupported timestamp counter instruction")
			}
		case inst.Op == x86asm.CPUID:
			// CPUID implicitly overwrites EBX and zeroes the high half of RBX.
			if !savedRBX || offset < prologue || inst.Len != 2 || code[offset] != 0x0f || code[offset+1] != 0xa2 {
				return fail("CPUID requires an unprefixed instruction and an unwind-described RBX push")
			}
		case restoreRDI && (inst.Op == x86asm.CLD || inst.Op == x86asm.PSHUFD):
			// Both instructions are part of the exact Delphi fill pattern.
		case inst.Op == x86asm.FNSTCW:
			if !nativeFunction || !framed || inst.Len != 3 || !bytes.Equal(code[offset:offset+3], []byte{0xd9, 0x3c, 0x24}) {
				return fail("FNSTCW requires a verified native stack destination")
			}
		case move && inst.Op == x86asm.SFENCE:
			// The exact streaming-store path ends in this original fence.
		default:
			if !leafOperations[inst.Op.String()] && !scalarOperations[inst.Op.String()] && !(framed && frameOperations[inst.Op.String()]) && !(nativeFunction && (atomicOperations[inst.Op.String()] || mxcsrOperations[inst.Op.String()] || framed && (stringOperations[inst.Op.String()] || wideAtomicOperation(inst)))) {
				return fail("unsupported operation: " + inst.Op.String())
			}
		}
		if d.kind == 2 || d.kind == 3 {
			rel, ok := inst.Args[0].(x86asm.Rel)
			if !ok {
				return fail("invalid branch operand")
			}
			target, ok := address(source+uint64(offset+inst.Len), int64(rel))
			if !ok || target < source || target >= source+uint64(len(code)) {
				if !ok || !nativeFunction || !selected[target] {
					return fail("branch leaves the procedure; direct tail calls require selecting their exact target and verified stack restoration")
				}
				if framed || prologue != 0 {
					if d.kind != 2 || restored[offset] == 0 {
						return fail("external branch requires verified stack restoration")
					}
				}
				if d.kind == 3 {
					d.kind = 7
				} else {
					d.kind = 5
				}
				d.absolute = target
				tailTargets = append(tailTargets, target)
			} else {
				d.target = int(target - source)
			}
		}
		if offset < prologue && d.length != inst.Len {
			return fail("relocation changes original prologue offsets")
		}
		offsets[offset] = len(instructions)
		instructions = append(instructions, d)
		if offset < patchSize {
			overwrite = offset + inst.Len
		}
		total += d.length
		limit := 6144
		if nativeFunction {
			limit = 12288
		}
		if total > limit {
			return fail("expanded body exceeds allocation limit")
		}
		offset += inst.Len
	}
	if len(instructions) == 0 {
		return fail("missing final RET")
	}
	last := instructions[len(instructions)-1].kind
	if last != 1 && last != 5 && last != 6 && !(framed && last == 2) {
		return fail("body falls through its declared extent")
	}
	for _, d := range instructions {
		if d.kind == 2 || d.kind == 3 {
			if stackProbe >= 0 && d.offset != stackProbe && (d.offset < prologue || d.target < prologue) {
				return fail("additional control flow around the inline stack probe")
			}
			i, ok := offsets[d.target]
			if !ok {
				return fail("branch targets the middle of an instruction")
			}
			if instructions[i].requiresPrevious {
				return fail("branch bypasses the indirect tail destination assignment")
			}
		}
	}
	out := leafBody{tailTargets: tailTargets, code: make([]byte, total), overwrite: overwrite, exitRVA: uint32((512 + total + 15) &^ 15)}
	for index, d := range instructions {
		dst := out.code[d.relocated : d.relocated+d.length]
		if d.kind == 1 {
			if restoreRDI {
				dst[0] = 0x5f // POP RDI
				dst = dst[1:]
			}
			copy(dst, jump(base+uint64(out.exitRVA)))
			continue
		}
		if d.kind == 2 || d.kind == 3 {
			target := instructions[offsets[d.target]].relocated
			delta := int32(target - (d.relocated + d.length))
			if d.kind == 3 && d.length == 2 {
				if delta < -128 || delta > 127 {
					return fail("inline stack probe branch is out of range")
				}
				dst[0], dst[1] = 0x70|d.condition, byte(delta)
				continue
			}
			at := 1
			if d.kind == 2 {
				dst[0] = 0xe9
			} else {
				dst[0] = 0x0f
				dst[1] = 0x80 | d.condition
				at = 2
			}
			binary.LittleEndian.PutUint32(dst[at:], uint32(delta))
			continue
		}
		if d.alternative != 0 {
			for i, target := range []uint64{d.absolute, d.alternative} {
				at := 0
				if i != 0 {
					copy(dst[5:], d.restoration)
					at = 5 + len(d.restoration)
				}
				delta := int64(target) - int64(base+512+uint64(d.relocated+at+5))
				if delta < -1<<31 || delta > 1<<31-1 {
					return fail("conditional tail target too far from clone")
				}
				dst[at] = 0xe9
				binary.LittleEndian.PutUint32(dst[at+1:], uint32(int32(delta)))
			}
			continue
		}
		if d.kind == 4 || d.kind == 5 || d.kind == 7 {
			delta := int64(d.absolute) - int64(base+512+uint64(d.relocated+d.length))
			if delta < -1<<31 || delta > 1<<31-1 {
				return fail("call target too far from clone")
			}
			switch d.kind {
			case 4:
				dst[0] = 0xe8
			case 5:
				dst[0] = 0xe9
			case 7:
				dst[0], dst[1] = 0x0f, 0x80|d.condition
			}
			binary.LittleEndian.PutUint32(dst[d.length-4:], uint32(int32(delta)))
			continue
		}
		copy(dst, code[d.offset:d.offset+d.inst.Len])
		if d.choiceJump != 0 {
			tail := instructions[offsets[d.choiceJump]]
			delta := tail.relocated + 5 - (d.relocated + d.length)
			dst[d.inst.Len], dst[d.inst.Len+1] = 0x0f, 0x80|d.condition
			binary.LittleEndian.PutUint32(dst[d.inst.Len+2:], uint32(int32(delta)))
		}
		hasRIP := false
		for operand, arg := range d.inst.Args {
			switch arg := arg.(type) {
			case x86asm.Rel:
				return fail("unsupported relative control flow")
			case x86asm.Reg:
				if !volatileLeafRegister(arg) && !(framed && nativeFrameRegister(arg)) &&
					!(nativeFunction && operand == 1 && nativeContextSnapshot(d.inst, arg)) {
					return fail("stack, nonvolatile or unsupported register")
				}
			case x86asm.Mem:
				flatString := stringOperations[d.inst.Op.String()] && (arg.Segment == x86asm.ES || arg.Segment == x86asm.DS)
				movePadding := move && d.inst.Op == x86asm.LEA && arg.Segment == x86asm.FS // LEA does not dereference a segment
				// The original Delphi leaf reads NT_TIB.StackBase with a single
				// MOV RAX, GS:[8]. This absolute offset is thread-relative.
				threadStackBase := nativeFunction && d.inst.Op == x86asm.MOV && d.inst.Args[0] == x86asm.RAX &&
					arg.Segment == x86asm.GS && arg.Base == 0 && arg.Index == 0 && arg.Disp == 8 &&
					d.inst.Len == 11 && code[d.offset] == 0x65 && code[d.offset+1] == 0x48 && code[d.offset+2] == 0xa1
				if arg.Segment != 0 && !flatString && !threadStackBase && !movePadding && !(framed && (arg.Segment == x86asm.GS || arg.Segment == x86asm.FS)) || arg.Base == x86asm.EIP {
					return fail("segmented/address-size memory")
				}
				if !framed && (arg.Index == x86asm.RSP || arg.Index == x86asm.ESP) {
					return fail("stack index")
				}
				if !framed && arg.Base == x86asm.RSP {
					// The entry probe restores the original stack before the
					// clone runs. A qword MOV can read the caller's return PC.
					readReturnPC := nativeFunction && operand == 1 && d.inst.Op == x86asm.MOV &&
						d.inst.MemBytes == 8 && arg.Disp == 0
					if arg.Index != 0 || arg.Disp < 8 && !readReturnPC {
						return fail("return slot or indexed stack memory")
					}
					readOnly := d.inst.Op == x86asm.CMP || d.inst.Op == x86asm.TEST || d.inst.Op == x86asm.BT || d.inst.Op == x86asm.MUL || d.inst.Op == x86asm.IMUL || d.inst.Op == x86asm.DIV || d.inst.Op == x86asm.IDIV || d.inst.Op == x86asm.LDMXCSR
					writes := operand == 0 && !readOnly || d.inst.Op == x86asm.XCHG
					if writes && (d.inst.Op == x86asm.BTS || d.inst.Op == x86asm.BTR || d.inst.Op == x86asm.BTC) {
						bit, constant := d.inst.Args[1].(x86asm.Imm)
						if !constant || bit < 0 || int64(bit) >= int64(d.inst.MemBytes)*8 {
							return fail("indexed bit write can escape home slots")
						}
					}
					if writes && (!nativeFunction || d.inst.MemBytes <= 0 || arg.Disp+int64(d.inst.MemBytes) > 40) {
						return fail("stack write outside Win64 home slots")
					}
				}
				if arg.Base == x86asm.ESP {
					return fail("address-size stack memory")
				}
				if arg.Base != x86asm.RIP {
					if arg.Base == 0 && arg.Index == 0 && arg.Segment == 0 {
						target := uint64(arg.Disp)
						if d.inst.AddrSize == 32 {
							target = uint64(uint32(arg.Disp))
						}
						span, valid := checkedBodyMemoryRange(instructions, index, target, resumeEntries)
						if !valid || span.overlaps(source, source+uint64(len(code))) {
							return fail("absolute memory overlaps source or escapes user space")
						}
						out.dataTargets = append(out.dataTargets, span)
					}
					continue
				}
				hasRIP = true
				if d.inst.PCRel != 4 || d.inst.PCRelOff < 0 || d.inst.PCRelOff+4 > d.inst.Len {
					return fail("unsupported RIP encoding")
				}
				// x86asm may present disp32 as an unsigned-looking Mem.Disp.
				// The CPU sign extends the encoded displacement in RIP mode.
				disp := int64(int32(binary.LittleEndian.Uint32(code[d.offset+d.inst.PCRelOff:])))
				target, ok := address(source+uint64(d.offset+d.inst.Len), disp)
				span, valid := checkedBodyMemoryRange(instructions, index, target, resumeEntries)
				if !ok || target == 0 || !valid {
					return fail("invalid RIP target")
				}
				// A LEA of the entry produces the original function pointer.
				// Keep its identity across relocation. Reads of patched bytes
				// and pointers into the original body remain unsupported.
				entryAddress := nativeFunction && d.inst.Op == x86asm.LEA && target == source
				if span.overlaps(source, source+uint64(len(code))) && !entryAddress {
					return fail("RIP reference into replaced procedure")
				}
				delta := int64(target) - int64(base+512+uint64(d.relocated+d.inst.Len))
				if delta < -1<<31 || delta > 1<<31-1 {
					return fail("RIP target too far from clone")
				}
				binary.LittleEndian.PutUint32(dst[d.inst.PCRelOff:], uint32(int32(delta)))
				out.dataTargets = append(out.dataTargets, span)
			}
		}
		if d.inst.PCRel != 0 && !hasRIP {
			return fail("unclassified position-dependent operand")
		}
	}
	out.pcMap = []pcMapping{{0, 0}}
	for _, d := range instructions {
		if d.length != d.inst.Len {
			out.pcMap = append(out.pcMap, pcMapping{uint16(d.offset + d.inst.Len), uint16(d.relocated + d.length)})
		}
	}
	return out, nil
}

// Whole static address loads prove every possible destination. A conditional
// pair must use distinct volatile registers; no branch may bypass a load/CMOV.
func indirectTailTargets(code []byte, source uint64, instructions []leafInstruction, register x86asm.Reg) ([]uint64, int) {
	last := len(instructions) - 1
	if last < 0 {
		return nil, 0
	}
	previous := instructions[last]
	if target, ok := staticTailAddress(code, source, previous, register); ok {
		return []uint64{target}, last
	}
	if last < 2 || previous.inst.Len != 4 {
		return nil, 0
	}
	cmov := code[previous.offset:][:4]
	other, ok := previous.inst.Args[1].(x86asm.Reg)
	if !ok || !volatileTailRegister(other) || other == register || previous.inst.Args[0] != register ||
		cmov[0] < 0x48 || cmov[0] > 0x4f || cmov[1] != 0x0f || cmov[2]&0xf0 != 0x40 || cmov[3]&0xc0 != 0xc0 {
		return nil, 0
	}
	first, firstOK := staticTailAddress(code, source, instructions[last-2], register)
	second, secondOK := staticTailAddress(code, source, instructions[last-1], other)
	if !firstOK || !secondOK {
		return nil, 0
	}
	return []uint64{first, second}, last - 2
}

func verifiedRegisterTail(code []byte, inst x86asm.Inst) bool {
	reg, ok := inst.Args[0].(x86asm.Reg)
	if !ok || !volatileTailRegister(reg) || inst.Op != x86asm.JMP {
		return false
	}
	if inst.Len == 2 {
		return code[0] == 0xff && code[1]&0xf8 == 0xe0
	}
	return inst.Len == 3 && code[0] == 0x41 && code[1] == 0xff && code[2]&0xf8 == 0xe0
}

func staticTailAddress(code []byte, source uint64, previous leafInstruction, register x86asm.Reg) (uint64, bool) {
	if previous.inst.Args[0] == register && absoluteMoveLiteral(code[previous.offset:], previous.inst) {
		return binary.LittleEndian.Uint64(code[previous.offset+2:]), true
	}
	return ripTailAddress(code, source, previous, register)
}

// Delphi touches each stack page before the unwind-described SUB RSP. Keep
// its backward JA short only when the exact loop and allocation agree.
func verifiedInlineStackProbe(code []byte, at int) bool {
	if at < 20 || at+9 > len(code) {
		return false
	}
	probe := code[at-20 : at+9]
	if probe[0] != 0xb8 ||
		!bytes.Equal(probe[5:16], []byte{0x48, 0x2d, 0, 0x10, 0, 0, 0x88, 0x04, 0x04, 0x48, 0x3d}) ||
		!bytes.Equal(probe[20:25], []byte{0x77, 0xef, 0x48, 0x81, 0xec}) {
		return false
	}
	initial := int64(binary.LittleEndian.Uint32(probe[1:5]))
	limit := int64(int32(binary.LittleEndian.Uint32(probe[16:20])))
	allocation := int64(binary.LittleEndian.Uint32(probe[25:29]))
	return initial > 0 && initial < 4096 && limit < -4096 &&
		-limit == allocation && (initial-limit)%4096 == 0
}

func ripTailAddress(code []byte, source uint64, previous leafInstruction, register x86asm.Reg) (uint64, bool) {
	inst := previous.inst
	mem, ok := inst.Args[1].(x86asm.Mem)
	if inst.Op != x86asm.LEA || inst.Args[0] != register || !ok || mem.Base != x86asm.RIP ||
		mem.Index != 0 || mem.Segment != 0 || inst.PCRel != 4 || inst.PCRelOff < 0 || inst.PCRelOff+4 > inst.Len {
		return 0, false
	}
	at := previous.offset + inst.PCRelOff
	displacement := int64(int32(binary.LittleEndian.Uint32(code[at:])))
	return address(source+uint64(previous.offset+inst.Len), displacement)
}

var frameOperations = map[string]bool{"PUSH": true, "POP": true, "LEAVE": true, "CALL": true}

func nativeFrameRegister(r x86asm.Reg) bool {
	return r >= x86asm.AL && r <= x86asm.R15B || r >= x86asm.AX && r <= x86asm.R15W || r >= x86asm.EAX && r <= x86asm.R15L || r >= x86asm.RAX && r <= x86asm.R15 || r >= x86asm.X0 && r <= x86asm.X15
}

func nativeContextSnapshot(inst x86asm.Inst, source x86asm.Reg) bool {
	// Entry/exit probes restore the original RSP and preserve ABI nonvolatiles.
	// Reading these into RAX does not change the frame or the caller's state.
	if inst.Op == x86asm.MOV && inst.Args[0] == x86asm.RAX && (source == x86asm.RBP || source == x86asm.RSP) {
		return true
	}
	if _, ok := inst.Args[0].(x86asm.Mem); !ok {
		return false
	}
	switch inst.Op {
	case x86asm.MOV:
		return source == x86asm.RBX || source == x86asm.RBP || source == x86asm.RSI ||
			source == x86asm.RDI || source >= x86asm.R12 && source <= x86asm.R15
	case x86asm.MOVAPD:
		return source >= x86asm.X6 && source <= x86asm.X15
	default:
		return false
	}
}
