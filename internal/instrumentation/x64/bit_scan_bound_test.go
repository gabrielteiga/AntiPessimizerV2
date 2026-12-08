package x64

import (
	"bytes"
	"encoding/binary"
	"encoding/hex"
	"errors"
	"math/bits"
	"strings"
	"testing"

	"golang.org/x/arch/x86/x86asm"
)

func makeScannedBitStringProgram(c bitStringCPUCase, source, pool uint64) bitStringProgram {
	// Input in RCX, index in RCX. RDX retains the input while unrelated writes
	// between the scan and access exercise the local preservation proof.
	prefix := []byte{}
	if c.width == 16 {
		prefix = append(prefix, 0x66)
	}
	if c.width == 64 {
		prefix = append(prefix, 0x48)
	}
	var producer []byte
	emit := func(op ...byte) { producer = append(producer, prefix...); producer = append(producer, op...) }
	emit(0x89, 0xca) // MOV D[X],C[X]
	before := strings.HasSuffix(c.mode, "before")
	guard := 0
	if before {
		emit(0x85, 0xd2) // TEST D[X],D[X]
		guard = len(producer)
		producer = append(producer, 0x74, 0)
	}
	opcode := byte(0xbc)
	if strings.Contains(c.mode, "reverse") {
		opcode = 0xbd
	}
	emit(0x0f, opcode, 0xca) // BSF/BSR C[X],D[X]
	if !before {
		guard = len(producer)
		producer = append(producer, 0x74, 0)
	}
	producer = append(producer, 0x49, 0x89, 0xd0, 0x49, 0x39, 0xd0) // MOV R8,RDX; CMP R8,RDX
	p := makeBitStringProgram(c.width, producer, false, c.opcode, source, pool, []byte{0xc3})
	p.branch = p.producer + guard
	p.code[p.branch+1] = byte(len(p.code) - p.branch - 2)
	p.code = append(p.code, 0x31, 0xc0, 0xc3) // zero input: no bit access, return zero
	return p
}

func bitStringProgramForCase(c bitStringCPUCase, source, pool uint64) []byte {
	if strings.HasPrefix(c.mode, "join-") {
		return makeJoinedBitStringProgram(c, source, pool).code
	}
	if strings.HasPrefix(c.mode, "scan-") {
		return makeScannedBitStringProgram(c, source, pool).code
	}
	return makeBitStringProgram(c.width, c.producer, c.mode == "guard-word", c.opcode, source, pool, []byte{0xc3}).code
}

func scannedBitStringExpected(initial []byte, c bitStringCPUCase, input uint64) (uint64, []byte) {
	if c.width < 64 {
		input &= uint64(1)<<c.width - 1
	}
	if input == 0 {
		return 0, bytes.Clone(initial)
	}
	index := bits.TrailingZeros64(input)
	if strings.Contains(c.mode, "reverse") {
		index = bits.Len64(input) - 1
	}
	return bitStringCPUExpected(initial, "mask-byte", c.width, c.opcode, uint64(index))
}

func TestGuardedBitScansRequireDominatingGuardAndPreservedIndex(t *testing.T) {
	const source, clone, pool = uint64(0x101020), uint64(0x180000), uint64(0x102020)
	for _, mode := range []string{"scan-forward-before", "scan-reverse-before", "scan-forward-after", "scan-reverse-after"} {
		p := makeScannedBitStringProgram(bitStringCPUCase{width: 64, mode: mode, opcode: 0xa3}, source, pool)
		flow, err := rewriteLeafBody(p.code, source, clone)
		if err != nil || len(flow.dataTargets) != 1 || flow.dataTargets[0].end-flow.dataTargets[0].begin != 8 {
			t.Fatal(mode, err, flow.dataTargets)
		}
		for name, change := range map[string]func([]byte){
			"inverted guard":          func(b []byte) { b[p.branch] = 0x75 },
			"guard lands at access":   func(b []byte) { b[p.branch+1] = byte(p.access - p.branch - 2) },
			"branch bypasses guard":   func(b []byte) { b[0], b[1] = 0xeb, byte(p.access-2) },
			"partial index write":     func(b []byte) { copy(b[p.access-6:], []byte{0xb1, 0xff, 0x90}) },
			"implicit index exchange": func(b []byte) { copy(b[p.access-6:], []byte{0x48, 0x91, 0x90}) },
			"call clobbers index":     func(b []byte) { copy(b[p.access-6:], []byte{0xe8, 0, 0, 0, 0, 0x90}) },
		} {
			bad := bytes.Clone(p.code)
			change(bad)
			if _, err := BuildLeaf(bad, source, clone, 0x300000, 0x400000, 1); !errors.Is(err, ErrUnsupported) {
				t.Fatal(mode, name, err)
			}
		}
		// A continuation at proof entry is valid; later entries must not reuse an
		// undefined scan result or bypass its zero test.
		proof := p.producer + 3 // after MOV RDX,RCX, at TEST or BSF/BSR
		for _, entry := range []int{proof, p.branch, p.access - 6, p.access} {
			_, err := rewriteSelectedFunction(p.code, source, clone, false, 0, JumpSize, false, false, false, nil, nil, map[int]bool{entry: true})
			if entry == proof && err != nil || entry != proof && !errors.Is(err, ErrUnsupported) {
				t.Fatal(mode, entry, err)
			}
		}
	}
}

func TestBitIndexRegisterFamiliesIncludePartialHighAndExtendedAliases(t *testing.T) {
	for _, family := range [][]x86asm.Reg{{x86asm.AL, x86asm.AH, x86asm.AX, x86asm.EAX, x86asm.RAX}, {x86asm.CL, x86asm.CH, x86asm.CX, x86asm.ECX, x86asm.RCX}, {x86asm.R8B, x86asm.R8W, x86asm.R8L, x86asm.R8}, {x86asm.SPB, x86asm.SP, x86asm.ESP, x86asm.RSP}} {
		for _, alias := range family {
			if bitIndexFamily(alias) != family[len(family)-1] {
				t.Fatal(alias, bitIndexFamily(alias))
			}
		}
	}
}

func TestBitScanProofChecksFullWordAgainstProtectedRanges(t *testing.T) {
	const source, clone = uint64(0x101020), uint64(0x180000)
	c := bitStringCPUCase{width: 64, mode: "scan-forward-after", opcode: 0xa3}
	for _, pool := range []uint64{source - 7, clone - 7} {
		p := makeScannedBitStringProgram(c, source, pool)
		if _, err := BuildLeaf(p.code, source, clone, 0x300000, 0x400000, 1); !errors.Is(err, ErrUnsupported) {
			t.Fatal("scan word crosses protected bytes", err)
		}
	}
	// Replace the nonzero source check with CMP RDX,0; it proves the same bound.
	p := makeScannedBitStringProgram(bitStringCPUCase{width: 64, mode: "scan-forward-before", opcode: 0xa3}, source, clone-8)
	at := p.producer + 3
	p.code = append(append(bytes.Clone(p.code[:at]), 0x48, 0x83, 0xfa, 0), p.code[at+3:]...)
	// All relative distances after the insertion are unchanged, except RIP.
	binary.LittleEndian.PutUint32(p.code[p.access+1+4:], uint32(int32((clone-8)-(source+uint64(p.access+1+8)))))
	if _, err := BuildLeaf(p.code, source, clone, 0x300000, 0x400000, 1); err != nil {
		t.Fatal(err)
	}
}

func TestBitScanPreservationRejectsEveryPartialAliasAndImplicitDestination(t *testing.T) {
	for _, register := range []x86asm.Reg{x86asm.AL, x86asm.AH, x86asm.AX, x86asm.EAX, x86asm.RAX} {
		d := leafInstruction{inst: x86asm.Inst{Op: x86asm.MOV, Args: x86asm.Args{register, x86asm.Imm(0)}}}
		if preservesBitIndex(d, x86asm.RAX) {
			t.Fatal("partial write preserved RAX", register)
		}
	}
	for _, op := range []x86asm.Op{x86asm.MUL, x86asm.IMUL, x86asm.CPUID, x86asm.XCHG, x86asm.CDQ, x86asm.CDQE, x86asm.CQO, x86asm.POP, x86asm.PUSH} {
		if preservesBitIndex(leafInstruction{inst: x86asm.Inst{Op: op}}, x86asm.RAX) {
			t.Fatal("implicit write accepted", op)
		}
	}
}

func TestPinnedAllocatorFirstBitScanHasLocalProof(t *testing.T) {
	// Original RVA 79d9..7a3e, pinned DLL: nonzero AND/JE, BSF EAX,ESI,
	// unrelated writes/branches, BTR [RIP],EAX. The other access at 7c06
	// separately requires the graph proof of both reaching producers.
	code, err := hex.DecodeString("2335ddc11c000f848f0000000fbcc64c8d05d1c11c004c8d0c8500000000438b0c080fbcc967428d0cc9488d3d36c21c00678d34cd00000000488d3c77488b7708488b56084889570848893a4839d77514bafeffffffd3c24321140875070fb3057ec11c00")
	if err != nil {
		t.Fatal(err)
	}
	var instructions []leafInstruction
	access := 0
	for at := 0; at < len(code); {
		inst, err := decodeX64(code[at:])
		if err != nil {
			t.Fatal(err)
		}
		d := leafInstruction{offset: at, inst: inst}
		if inst.Op == x86asm.JE || inst.Op == x86asm.JNE {
			d.kind = 3
			d.target = at + inst.Len + int(inst.Args[0].(x86asm.Rel))
		}
		if inst.Op == x86asm.BTR {
			access = len(instructions)
		}
		instructions = append(instructions, d)
		at += inst.Len
	}
	span, ok := checkedBodyMemoryRange(instructions, access, 0x5d3bbc, nil)
	if !ok || span.begin != 0x5d3bbc || span.end != 0x5d3bc0 {
		t.Fatal("pinned allocator scan not proved", span, ok)
	}
	for entry := 1; entry <= access; entry++ {
		if _, ok := checkedBodyMemoryRange(instructions, access, 0x5d3bbc, map[int]bool{instructions[entry].offset: true}); ok {
			t.Fatal("resume bypassed proof", entry)
		}
	}
}
