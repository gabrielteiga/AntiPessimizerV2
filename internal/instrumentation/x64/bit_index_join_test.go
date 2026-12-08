package x64

import (
	"bytes"
	"encoding/binary"
	"errors"
	"golang.org/x/arch/x86/x86asm"
	"math/bits"
	"strings"
	"testing"
)

func makeJoinedBitStringProgram(c bitStringCPUCase, source, pool uint64) bitStringProgram {
	prefix := []byte{}
	if c.width == 16 {
		prefix = append(prefix, 0x66)
	}
	if c.width == 64 {
		prefix = append(prefix, 0x48)
	}
	var body []byte
	emit := func(op ...byte) { body = append(body, prefix...); body = append(body, op...) }
	emit(0x89, 0xca)    // MOV D[X],C[X]: retain input for the fallback path
	emit(0x89, 0xc8)    // MOV A[X],C[X]
	emit(0x25, 0xff, 0) // AND A[X],255
	if c.width != 16 {
		body = append(body, 0, 0)
	}
	before := strings.HasSuffix(c.mode, "before")
	branch := 0
	if before {
		emit(0x85, 0xc0) // TEST A[X],A[X]
		branch = len(body)
		body = append(body, 0x74, 0)
	}
	opcode := byte(0xbc)
	if strings.Contains(c.mode, "reverse") {
		opcode = 0xbd
	}
	emit(0x0f, opcode, 0xc8) // BSF/BSR C[X],A[X]
	if !before {
		branch = len(body)
		body = append(body, 0x74, 0)
	}
	jump := len(body)
	body = append(body, 0xeb, 0)
	fallback := len(body)
	emit(0x89, 0xd1) // MOV C[X],D[X]
	shift := byte(48)
	if c.width == 32 {
		shift = 16
	}
	if c.width == 16 {
		shift = 8
	}
	if strings.HasPrefix(c.mode, "join-wide-") {
		shift = 12
	}
	emit(0xc1, 0xe9, shift) // SHR C[X],shift
	join := len(body)
	body[branch+1] = byte(fallback - branch - 2)
	body[jump+1] = byte(join - jump - 2)
	p := makeBitStringProgram(c.width, body, false, c.opcode, source, pool, []byte{0xc3})
	p.branch = p.producer + branch
	return p
}

func joinedBitStringExpected(initial []byte, c bitStringCPUCase, input uint64) (uint64, []byte) {
	if c.width < 64 {
		input &= uint64(1)<<c.width - 1
	}
	shift := 48
	if c.width == 32 {
		shift = 16
	}
	if c.width == 16 {
		shift = 8
	}
	if strings.HasPrefix(c.mode, "join-wide-") {
		shift = 12
	}
	index := input >> shift
	if low := input & 255; low != 0 {
		index = uint64(bits.TrailingZeros64(low))
		if strings.Contains(c.mode, "reverse") {
			index = uint64(bits.Len64(low) - 1)
		}
	}
	return bitStringIndexExpected(initial, c.opcode, index)
}

func TestBitIndexJoinsProveEveryPredecessorAndFullSpan(t *testing.T) {
	const source, clone, pool = uint64(0x101020), uint64(0x180000), uint64(0x102020)
	for _, mode := range []string{"join-forward-before", "join-reverse-before", "join-forward-after", "join-reverse-after"} {
		for _, width := range []int{16, 32, 64} {
			p := makeJoinedBitStringProgram(bitStringCPUCase{width: width, mode: mode, opcode: 0xa3}, source, pool)
			flow, err := rewriteLeafBody(p.code, source, clone)
			span := uint64(8192)
			if width == 16 {
				span = 32
			}
			if err != nil || len(flow.dataTargets) != 1 || flow.dataTargets[0].end-flow.dataTargets[0].begin != span {
				t.Fatal(width, mode, err, flow.dataTargets)
			}
			// Changing only the fallback to an unconstrained shift
			// must invalidate the join even when the scan path is still bounded.
			shifts := []byte{0, 64}
			if width != 16 {
				shifts = append(shifts, 1)
			}
			for _, shift := range shifts {
				bad := bytes.Clone(p.code)
				bad[p.access-1] = shift
				if _, err := BuildLeaf(bad, source, clone, 0x300000, 0x400000, 1); !errors.Is(err, ErrUnsupported) {
					t.Fatal(width, mode, shift, err)
				}
			}

			for _, target := range []int{p.branch, p.branch + 2} {
				bad := bytes.Clone(p.code)
				bad[0], bad[1] = 0xeb, byte(target-2)
				if _, err := BuildLeaf(bad, source, clone, 0x300000, 0x400000, 1); !errors.Is(err, ErrUnsupported) {
					t.Fatal("bypass scan flags", width, mode, target, err)
				}
			}
			// A branch or exception resume can inject an arbitrary index at the join.
			bad := bytes.Clone(p.code)
			bad[0], bad[1] = 0xeb, byte(p.access-2)
			if _, err := BuildLeaf(bad, source, clone, 0x300000, 0x400000, 1); !errors.Is(err, ErrUnsupported) {
				t.Fatal("bypass join", err)
			}
			for _, entry := range []int{p.branch, p.access} {
				if _, err := rewriteSelectedFunction(p.code, source, clone, false, 0, JumpSize, false, false, false, nil, nil, map[int]bool{entry: true}); !errors.Is(err, ErrUnsupported) {
					t.Fatal("resume bypass", width, mode, entry, err)
				}
			}
		}
	}
}

func TestBitIndexGraphRejectsCyclesAndBoundsItsWork(t *testing.T) {
	// Entry supplies no initial bound. The back edge must not manufacture one.
	code := bytes.Repeat([]byte{0x90}, 16)
	code = append(code, 0x48, 0x85, 0xd2, 0x74, 7, 0x48, 0x81, 0xe1, 0xff, 0, 0, 0)
	access := len(code)
	code = append(code, 0x48, 0x0f, 0xa3, 0x0d)
	code = binary.LittleEndian.AppendUint32(code, uint32(0x1000-len(code)-4))
	code = append(code, 0xeb, byte(16-(len(code)+2)), 0xc3)
	if _, err := BuildLeaf(code, 0x101020, 0x180000, 0x300000, 0x400000, 1); !errors.Is(err, ErrUnsupported) {
		t.Fatal("cycle invented entry bound", access, err)
	}
	// A long preservation chain is bounded even when its defining AND is valid.
	code = bytes.Repeat([]byte{0x90}, 16)
	code = append(code, 0x48, 0x81, 0xe1, 0xff, 0, 0, 0)
	code = append(code, bytes.Repeat([]byte{0x90}, 260)...)
	code = append(code, 0x48, 0x0f, 0xa3, 0x0d)
	code = binary.LittleEndian.AppendUint32(code, uint32(0x1000-len(code)-4))
	code = append(code, 0xc3)
	if _, err := BuildLeaf(code, 0x101020, 0x180000, 0x300000, 0x400000, 1); !errors.Is(err, ErrUnsupported) {
		t.Fatal("unbounded analysis work", err)
	}
}

func TestLogicalShiftBoundsFollowHardwareCountMaskAndZeroExtension(t *testing.T) {
	for _, c := range []struct {
		name        string
		producer    []byte
		width, span int
		valid       bool
	}{
		{"32-bit destination clears high half", []byte{0xc1, 0xe9, 16}, 64, 8192, true},
		{"64-bit shift", []byte{0x48, 0xc1, 0xe9, 48}, 64, 8192, true},
		{"32-bit masked count", []byte{0xc1, 0xe9, 48}, 64, 8192, true},
		{"64-bit masked count", []byte{0x48, 0xc1, 0xe9, 112}, 64, 8192, true},
		{"16-bit shift one", []byte{0x66, 0xc1, 0xe9, 1}, 16, 4096, true},
		{"16-bit shift beyond width", []byte{0x66, 0xc1, 0xe9, 16}, 16, 2, true},
		{"zero shift", []byte{0x48, 0xc1, 0xe9, 64}, 64, 0, false},
		{"too wide", []byte{0xc1, 0xe9, 11}, 32, 0, false},
		{"partial 16-bit destination", []byte{0x66, 0xc1, 0xe9, 8}, 64, 0, false},
		{"variable count", []byte{0x48, 0xd3, 0xe9}, 64, 0, false},
	} {
		t.Run(c.name, func(t *testing.T) {
			p := makeBitStringProgram(c.width, c.producer, false, 0xa3, 0x101020, 0x102020, []byte{0xc3})
			flow, err := rewriteLeafBody(p.code, 0x101020, 0x180000)
			if !c.valid {
				if !errors.Is(err, ErrUnsupported) {
					t.Fatal(err)
				}
				return
			}
			if err != nil || len(flow.dataTargets) != 1 || flow.dataTargets[0].end-flow.dataTargets[0].begin != uint64(c.span) {
				t.Fatal(err, flow.dataTargets)
			}
		})
	}
}

func TestJoinedBitSpanCannotOverlapSourceCloneOrOtherSelectedPatch(t *testing.T) {
	const source, clone = uint64(0x101020), uint64(0x180000)
	c := bitStringCPUCase{width: 32, mode: "join-wide-after", opcode: 0xa3}
	for _, pool := range []uint64{source - 131071, clone - 131071} {
		p := makeJoinedBitStringProgram(c, source, pool)
		if _, err := BuildLeaf(p.code, source, clone, 0x300000, 0x400000, 1); !errors.Is(err, ErrUnsupported) {
			t.Fatal("wide span escaped protection", pool, err)
		}
	}
	highSource, highClone := maxUserAddress-0x80000, maxUserAddress-0x40000
	high := makeJoinedBitStringProgram(c, highSource, maxUserAddress-131071)
	if _, err := BuildLeaf(high.code, highSource, highClone, 0x300000, 0x400000, 1); !errors.Is(err, ErrUnsupported) {
		t.Fatal("wide span crosses user limit", err)
	}
	// Start at the first safe byte; the whole 128 KiB span ends exactly at clone.
	p := makeJoinedBitStringProgram(c, source, clone-131072)
	if _, err := BuildLeaf(p.code, source, clone, 0x300000, 0x400000, 1); err != nil {
		t.Fatal(err)
	}
	// The distant end of a bitset must still protect another selected entry.
	const loaded = uint64(0x100000)
	p = makeJoinedBitStringProgram(c, loaded+peLeafRVA, loaded+0x2000)
	raw := scalarImage(p.code)
	raw = append(raw, make([]byte, 0x2000)...)
	binary.LittleEndian.PutUint16(raw[0x86:], 3)
	w32(raw, peOptional+56, 0x24000)
	section := peSections + 80
	copy(raw[section:], ".far")
	for _, entry := range []struct {
		at    int
		value uint32
	}{{8, 0x2000}, {12, 0x21000}, {16, 0x2000}, {20, 0x600}, {36, 0x60000020}} {
		w32(raw, section+entry.at, entry.value)
	}
	image, err := NewPEImage(raw)
	if err != nil {
		t.Fatal(err)
	}
	for _, target := range []uint32{0x21fff, 0x22000} {
		_, err := image.BuildSelectedFunction(peLeafRVA, uint32(len(p.code)), loaded, clone, 0x300000, 0x400000, 0x500000, 1, []uint32{peLeafRVA, target})
		if target == 0x21fff && (err == nil || !strings.Contains(err.Error(), "selected entry patch window")) || target == 0x22000 && err != nil {
			t.Fatal(target, err)
		}
	}
}

func TestJoinedIndexCannotSurviveCallsImplicitOrPartialWrites(t *testing.T) {
	for _, c := range []struct {
		name  string
		code  []byte
		valid bool
	}{
		{"call", []byte{0xe8, 0, 0x10, 0, 0}, false},
		{"CPUID", []byte{0x0f, 0xa2}, false},
		{"CL overwrite", []byte{0xb1, 0xff}, false},
		{"CX overwrite", []byte{0x66, 0xb9, 0xff, 0xff}, false},
		{"test preserves index", []byte{0x48, 0x85, 0xc9}, true},
	} {
		p := makeJoinedBitStringProgram(bitStringCPUCase{width: 64, mode: "join-forward-before", opcode: 0xa3}, 0x101020, 0x102020)
		code := append(append(bytes.Clone(p.code[:p.access]), c.code...), p.code[p.access:]...)
		// Decode the real instructions without the leaf planner's independent CALL
		// restriction: this assertion specifically tests index data flow across calls.
		var decoded []leafInstruction
		access := 0
		for at := 0; at < len(code); {
			inst, err := decodeX64(code[at:])
			if err != nil {
				t.Fatal(err)
			}
			d := leafInstruction{offset: at, inst: inst}
			switch inst.Op {
			case x86asm.RET:
				d.kind = 1
			case x86asm.CALL:
				d.kind = 4
			case x86asm.JMP:
				d.kind = 2
			case x86asm.JE:
				d.kind = 3
			}
			if d.kind == 2 || d.kind == 3 {
				d.target = at + inst.Len + int(inst.Args[0].(x86asm.Rel))
			}
			if at == p.access+len(c.code) {
				access = len(decoded)
			}
			decoded = append(decoded, d)
			at += inst.Len
		}
		_, ok := joinedBitIndexBound(decoded, access, x86asm.RCX, nil)
		if ok != c.valid {
			t.Fatal(c.name, ok)
		}
	}
}
