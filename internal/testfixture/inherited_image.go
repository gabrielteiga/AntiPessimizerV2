// Package testfixture derives test inputs without changing executable bytes.
package testfixture

import (
	"bytes"
	"debug/pe"
	"encoding/binary"
	"fmt"

	"golang.org/x/arch/x86/x86asm"
)

// InheritedImage splits a runtime function into contiguous fragments with no
// additional unwind actions. It uses only zero padding in the existing exception
// section; code, handlers, scopes, imports and relocations stay byte-identical.
// This is derived metadata, never evidence of what a compiler actually emitted.
func InheritedImage(data []byte, rva uint32, splits []uint32) ([]byte, error) {
	return inheritedImage(data, rva, splits, 0)
}

// PaddedInheritedImage excludes only existing single-byte padding immediately
// before the secondary entry. Production planning must still prove the padding
// unreachable and validate all scope endpoints. No executable bytes change.
func PaddedInheritedImage(data []byte, rva, split, padding uint32) ([]byte, error) {
	if padding == 0 || padding > 16 {
		return nil, fmt.Errorf("invalid fixture padding extent")
	}
	return inheritedImage(data, rva, []uint32{split}, padding)
}

func inheritedImage(data []byte, rva uint32, splits []uint32, padding uint32) ([]byte, error) {
	fail := func() ([]byte, error) {
		return nil, fmt.Errorf("fixture cannot represent the requested inherited unwind chain")
	}
	if len(splits) == 0 || len(splits) > 4 {
		return fail()
	}
	f, err := pe.NewFile(bytes.NewReader(data))
	if err != nil {
		return nil, err
	}
	defer f.Close()
	h, ok := f.OptionalHeader.(*pe.OptionalHeader64)
	if !ok || f.Machine != pe.IMAGE_FILE_MACHINE_AMD64 {
		return fail()
	}
	mapped := func(rva, size uint32) (int, bool) {
		for _, s := range f.Sections {
			if rva >= s.VirtualAddress && uint64(rva-s.VirtualAddress)+uint64(size) <= uint64(s.Size) {
				off := uint64(s.Offset) + uint64(rva-s.VirtualAddress)
				if off+uint64(size) <= uint64(len(data)) {
					return int(off), true
				}
			}
		}
		return 0, false
	}
	d := h.DataDirectory[3]
	tableAt, ok := mapped(d.VirtualAddress, d.Size)
	if !ok || d.Size == 0 || d.Size%12 != 0 {
		return fail()
	}
	u32 := binary.LittleEndian.Uint32
	index := -1
	for at := 0; at < int(d.Size); at += 12 {
		if u32(data[tableAt+at:]) == rva {
			index = at
			break
		}
	}
	if index < 0 {
		return fail()
	}
	original := data[tableAt+index : tableAt+index+12]
	end, unwind := u32(original[4:]), u32(original[8:])
	if end <= rva {
		return fail()
	}
	infoAt, ok := mapped(unwind, 4)
	if !ok {
		return fail()
	}
	info := data[infoAt : infoAt+4]
	if info[0] != 25 {
		return fail()
	}
	codeAt, ok := mapped(rva, end-rva)
	if !ok {
		return fail()
	}
	boundaries := map[uint32]bool{}
	for at := uint32(0); at < end-rva; {
		boundaries[at] = true
		inst, err := x86asm.Decode(data[codeAt+int(at):codeAt+int(end-rva)], 64)
		if err != nil || inst.Len < 1 || inst.Op == 0 {
			return fail()
		}
		at += uint32(inst.Len)
	}
	previous := uint32(0)
	for _, split := range splits {
		if split <= previous || split < 14 || split < uint32(info[1]) || split >= end-rva || !boundaries[split] {
			return fail()
		}
		previous = split
	}
	if padding > 0 {
		split := splits[0]
		if split < padding+14 || split-padding < uint32(info[1]) || !boundaries[split-padding] {
			return fail()
		}
		for _, b := range data[codeAt+int(split-padding) : codeAt+int(split)] {
			if b != 0x90 && b != 0xcc {
				return fail()
			}
		}
	}
	growth := uint32(len(splits) * 12)
	required := d.Size + growth + uint32(len(splits)*16)
	sectionIndex := -1
	for i, s := range f.Sections {
		if s.VirtualAddress == d.VirtualAddress && uint64(required) <= uint64(s.Size) {
			sectionIndex = i
			break
		}
	}
	if sectionIndex < 0 {
		return fail()
	}
	regionAt, ok := mapped(d.VirtualAddress, required)
	if !ok || regionAt != tableAt {
		return fail()
	}
	for _, b := range data[tableAt+int(d.Size) : tableAt+int(required)] {
		if b != 0 {
			return fail()
		}
	}
	result := bytes.Clone(data)
	tail := bytes.Clone(data[tableAt+index+12 : tableAt+int(d.Size)])
	copy(result[tableAt+index+12+int(growth):], tail)
	primary := bytes.Clone(original)
	binary.LittleEndian.PutUint32(primary[4:], rva+splits[0]-padding)
	copy(result[tableAt+index:], primary)
	previousEntry := primary
	for i, split := range splits {
		last := end
		if i+1 < len(splits) {
			last = rva + splits[i+1]
		}
		at := tableAt + index + 12*(i+1)
		chainRVA := d.VirtualAddress + d.Size + growth + uint32(i*16)
		binary.LittleEndian.PutUint32(result[at:], rva+split)
		binary.LittleEndian.PutUint32(result[at+4:], last)
		binary.LittleEndian.PutUint32(result[at+8:], chainRVA)
		chainAt := tableAt + int(chainRVA-d.VirtualAddress)
		result[chainAt] = 33
		result[chainAt+3] = info[3]
		// First inherits primary; later fragments exercise previous-entry links.
		copy(result[chainAt+4:chainAt+16], previousEntry)
		previousEntry = bytes.Clone(result[at : at+12])
	}
	nt := int(u32(data[60:]))
	optional := nt + 24
	binary.LittleEndian.PutUint32(result[optional+112+3*8+4:], d.Size+growth)
	sectionAt := optional + int(f.SizeOfOptionalHeader) + sectionIndex*40
	if required > f.Sections[sectionIndex].VirtualSize {
		binary.LittleEndian.PutUint32(result[sectionAt+8:], required)
	}
	return result, nil
}
