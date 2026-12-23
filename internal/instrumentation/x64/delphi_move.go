package x64

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"

	"golang.org/x/arch/x86/x86asm"
)

// The original v0.3 Move body loads YMM0..2 from memory before using them and
// executes VZEROUPPER on each AVX return path. It has no vector arguments or
// vector return value. Probes preserve its scalar Win64 arguments and XMM lows;
// upper YMM halves are volatile in that ABI. This is not a general AVX decoder.
const delphiMoveSize = 614
const delphiMoveFingerprint = "20e809cd5c108b269db88ada7a4c81d146b81c83083f2dc82120e8da79426216"

var delphiMoveVectors = []struct{ raw, proof string }{
	{"\xc5\xfc\x10\x09", "\x0f\x10\x09"},                 // VMOVUPS YMM1,[RCX]
	{"\xc5\xfc\x10\x54\x01\xe0", "\x0f\x10\x54\x01\xe0"}, // VMOVUPS YMM2,[RCX+RAX-32]
	{"\xc5\xfc\x10\x04\x01", "\x0f\x10\x04\x01"},         // VMOVUPS YMM0,[RCX+RAX]
	{"\xc5\xfc\x29\x04\x02", "\x0f\x29\x04\x02"},         // VMOVAPS [RDX+RAX],YMM0
	{"\xc4\xc1\x7c\x11\x0a", "\x41\x0f\x11\x0a"},         // VMOVUPS [R10],YMM1
	{"\xc4\xc1\x7c\x11\x12", "\x41\x0f\x11\x12"},         // VMOVUPS [R10],YMM2
	{"\xc5\xfc\x11\x12", "\x0f\x11\x12"},                 // VMOVUPS [RDX],YMM2
	{"\xc5\xfc\x11\x0a", "\x0f\x11\x0a"},                 // VMOVUPS [RDX],YMM1
	{"\xc5\xfc\x2b\x04\x02", "\x0f\x11\x04\x02"},         // VMOVNTPS [RDX+RAX],YMM0 (same write span)
	{"\xc5\xf8\x77", "\x90"},                             // VZEROUPPER, no stack or memory operand
}

func decodeDelphiMove(code []byte) (x86asm.Inst, error) {
	if len(code) == 0 || code[0] != 0xc4 && code[0] != 0xc5 {
		return decodeX64(code)
	}
	for _, form := range delphiMoveVectors {
		if !bytes.HasPrefix(code, []byte(form.raw)) {
			continue
		}
		inst, err := decodeX64([]byte(form.proof))
		inst.Len = len(form.raw)
		if inst.MemBytes != 0 {
			inst.MemBytes = 32
		}
		return inst, err
	}
	return decodeX64(code)
}

func delphiMoveDigest(code []byte) ([32]byte, bool) {
	if len(code) != delphiMoveSize {
		return [32]byte{}, false
	}
	copyCode := bytes.Clone(code)
	for at := 0; at < len(code); {
		inst, err := decodeDelphiMove(code[at:])
		if err != nil || inst.Op == 0 || inst.Len == 0 || at+inst.Len > len(code) {
			return [32]byte{}, false
		}
		mask := false
		for _, arg := range inst.Args {
			if mem, ok := arg.(x86asm.Mem); ok && mem.Base == x86asm.RIP {
				mask = true
			}
		}
		if rel, ok := inst.Args[0].(x86asm.Rel); ok {
			target := int64(at+inst.Len) + int64(rel)
			mask = mask || target < 0 || target >= int64(len(code))
		}
		if mask && inst.PCRel != 0 {
			clear(copyCode[at+inst.PCRelOff : at+inst.PCRelOff+inst.PCRel])
		}
		at += inst.Len
	}
	return sha256.Sum256(copyCode), true
}

func reviewedDelphiMove(code []byte) bool {
	digest, ok := delphiMoveDigest(code)
	return ok && hex.EncodeToString(digest[:]) == delphiMoveFingerprint
}
