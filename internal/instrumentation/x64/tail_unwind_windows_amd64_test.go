package x64

import (
	"encoding/binary"
	"golang.org/x/sys/windows"
	"testing"
)

// Test every restoration phase on a private native stack. No Go or application
// stack is unwound, and the original PE/target address is never executed.
func TestNativeTailEpiloguesVirtualUnwindRestoresCaller(t *testing.T) {
	type unwindCase struct {
		code, info []byte
		reg, depth int
		phases     []int
		fixup, end int
		literals   []int
	}
	cases := []unwindCase{
		{code: []byte{0x53, 0x48, 0x83, 0xec, 0x20, 0x48, 0x89, 0xcb, 0x48, 0x83, 0xc4, 0x20, 0x5b, 0xe9, 0, 0, 0, 0}, info: []byte{1, 5, 2, 0, 5, 0x32, 1, 0x30}, reg: 144, depth: 40, phases: []int{5, 8, 12, 13}, fixup: 14, end: 18},
		{code: []byte{0x55, 0x48, 0x83, 0xec, 0x28, 0x48, 0x8d, 0x6c, 0x24, 0x20, 0x90, 0x48, 0x8d, 0x65, 8, 0x5d, 0xe9, 0, 0, 0, 0}, info: []byte{1, 10, 3, 0x25, 10, 3, 5, 0x42, 1, 0x50, 0, 0}, reg: 160, depth: 48, phases: []int{10, 11, 15, 16}, fixup: 17, end: 21},
	}
	indirect := []byte{0x53, 0x48, 0x83, 0xec, 32, 0x48, 0x8d, 5, 0, 0, 0, 0, 0x48, 0x83, 0xc4, 32, 0x5b, 0xff, 0xe0}
	cases = append(cases, unwindCase{code: indirect, info: []byte{1, 5, 2, 0, 5, 0x32, 1, 0x30}, reg: 144, depth: 40, phases: []int{5, 12, 16, 17}, fixup: 8, end: 12})
	literal, fixup := literalTailCode(0, true)
	cases = append(cases, unwindCase{code: literal, info: []byte{1, 5, 2, 0, 5, 0x32, 1, 0x30}, reg: 144, depth: 40, phases: []int{5, 15, 19, 20}, literals: []int{fixup}})
	for _, biased := range []bool{false, true} {
		code, info, literals, epilogue := framedChoiceCode(biased, [2]byte{0, 10}, 5)
		reg, depth := 144, 40
		if biased {
			reg, depth = 160, 48
		}
		cases = append(cases, unwindCase{code: code, info: info, reg: reg, depth: depth, phases: []int{int(info[1]), epilogue, epilogue + 4, epilogue + 5}, literals: literals})
	}

	for _, c := range cases {
		t.Run(string(rune('0'+c.reg/8)), func(t *testing.T) {
			memory, err := windows.VirtualAlloc(0, 16384, windows.MEM_RESERVE|windows.MEM_COMMIT, windows.PAGE_READWRITE)
			if err != nil {
				t.Fatal(err)
			}
			defer windows.VirtualFree(memory, 0, windows.MEM_RELEASE)
			rw, err := windows.VirtualAlloc(0, 8192, windows.MEM_RESERVE|windows.MEM_COMMIT, windows.PAGE_READWRITE)
			if err != nil {
				t.Fatal(err)
			}
			defer windows.VirtualFree(rw, 0, windows.MEM_RELEASE)
			write := func(address uintptr, data []byte) {
				t.Helper()
				var n uintptr
				if err := windows.WriteProcessMemory(windows.CurrentProcess(), address, &data[0], uintptr(len(data)), &n); err != nil || n != uintptr(len(data)) {
					t.Fatal("write private stack/code", err)
				}
			}
			read := func(address uintptr, size int) []byte {
				t.Helper()
				data := make([]byte, size)
				var n uintptr
				if err := windows.ReadProcessMemory(windows.CurrentProcess(), address, &data[0], uintptr(size), &n); err != nil || n != uintptr(size) {
					t.Fatal("read private context", err)
				}
				return data
			}
			image := scalarImage(c.code)
			if len(c.literals) != 0 {
				image = literalPE(c.code, c.literals...)
			}
			copy(image[0x480:], c.info)
			binary.LittleEndian.PutUint32(image[0x414:], 0x20c0)
			image[0x4c0] = 1
			if len(c.literals) == 0 {
				binary.LittleEndian.PutUint32(image[0x220+c.fixup:], 0x1080-(peLeafRVA+uint32(c.end)))
			}
			p, err := NewPEImage(image)
			if err != nil {
				t.Fatal(err)
			}
			plan, err := p.BuildSelectedFunction(peLeafRVA, uint32(len(c.code)), uint64(memory)-0x20000, uint64(memory), uint64(memory+8192), uint64(memory+8192), uint64(memory+8192), 1, []uint32{0x1080, 0x10a0})
			if err != nil {
				t.Fatal(err)
			}
			if len(plan.Image) >= 8192 {
				t.Fatal("unexpected plan extent")
			}
			write(memory, plan.Image)
			var table [36]byte
			for i, f := range plan.Functions {
				binary.LittleEndian.PutUint32(table[i*12:], f.Begin)
				binary.LittleEndian.PutUint32(table[i*12+4:], f.End)
				binary.LittleEndian.PutUint32(table[i*12+8:], f.Unwind)
			}
			write(memory+12288, table[:])
			var old uint32
			if err := windows.VirtualProtect(memory, 16384, windows.PAGE_EXECUTE_READ, &old); err != nil {
				t.Fatal(err)
			}
			const returned, saved uint64 = 0x12345678, 0x777788889999aaaa
			original := rw + 4096 + 512
			var word [8]byte
			binary.LittleEndian.PutUint64(word[:], returned)
			write(original, word[:])
			binary.LittleEndian.PutUint64(word[:], saved)
			write(original-8, word[:])
			unwind := windows.NewLazySystemDLL("ntdll.dll").NewProc("RtlVirtualUnwind")
			type unwindPhase struct{ offset, step int }
			var phases []unwindPhase
			for i, offset := range c.phases {
				if len(c.literals) == 2 && i != 0 {
					offset += 6 // Jcc after CMOV dispatches before either restoration.
				}
				phases = append(phases, unwindPhase{offset, i})
			}
			if len(c.literals) == 2 {
				secondary := phases[3].offset + 5
				phases = append(phases, unwindPhase{phases[1].offset - 6, 0}, unwindPhase{secondary, 1}, unwindPhase{secondary + 4, 2}, unwindPhase{secondary + 5, 3})
			}
			for _, phase := range phases {
				offset := phase.offset
				sp := original - uintptr(c.depth)
				reg := uint64(0xdeadbeef)
				if c.reg == 160 {
					reg = uint64(sp + 32)
				}
				if phase.step == 2 {
					sp = original - 8
				}
				if phase.step == 3 {
					sp = original
					reg = saved
				}
				context := make([]byte, 1232)
				binary.LittleEndian.PutUint32(context[48:], 0x0010000b)
				binary.LittleEndian.PutUint64(context[152:], uint64(sp))
				binary.LittleEndian.PutUint64(context[c.reg:], reg)
				binary.LittleEndian.PutUint64(context[248:], uint64(memory)+uint64(plan.BodyRVA)+uint64(offset))
				write(rw, context)
				unwind.Call(0, memory, memory+uintptr(plan.BodyRVA)+uintptr(offset), memory+12288+12, rw, rw+1280, rw+1288, 0)
				context = read(rw, 1232)
				if binary.LittleEndian.Uint64(context[152:]) != uint64(original+8) || binary.LittleEndian.Uint64(context[248:]) != returned || binary.LittleEndian.Uint64(context[c.reg:]) != saved {
					t.Fatalf("unwind at %d did not restore caller: SP=%x RIP=%x reg=%x", offset, binary.LittleEndian.Uint64(context[152:]), binary.LittleEndian.Uint64(context[248:]), binary.LittleEndian.Uint64(context[c.reg:]))
				}
			}
		})
	}
}
