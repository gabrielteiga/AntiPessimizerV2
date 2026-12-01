package x64

import (
	"encoding/binary"
	"fmt"
	"testing"

	"golang.org/x/sys/windows"
)

// The operating system, not a second metadata decoder, restores each caller
// from private stacks at prologue, clobbered body and both epilogue phases.
func TestSavedLiteralRegistersWindowsVirtualUnwind(t *testing.T) {
	for register, contextOffset := range map[byte]int{3: 144, 5: 160, 6: 168, 7: 176, 12: 216, 13: 224, 14: 232, 15: 240} {
		t.Run(fmt.Sprintf("register-%d", register), func(t *testing.T) {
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
			write := func(at uintptr, data []byte) {
				t.Helper()
				var n uintptr
				if err := windows.WriteProcessMemory(windows.CurrentProcess(), at, &data[0], uintptr(len(data)), &n); err != nil || n != uintptr(len(data)) {
					t.Fatal("write private unwind fixture", err)
				}
			}
			code, image, _, prologue := savedLiteralFixture(register)
			plan, err := BuildPEFunction(image, peLeafRVA, uint32(len(code)), uint64(memory)-0x20000, uint64(memory), uint64(memory+8192), uint64(memory+8192), uint64(memory+8192), 1)
			if err != nil {
				t.Fatal(err)
			}
			if len(plan.Image) >= 8192 {
				t.Fatal("unexpected plan extent")
			}
			write(memory, plan.Image)
			body := plan.Functions[1]
			var table [12]byte
			binary.LittleEndian.PutUint32(table[:], body.Begin)
			binary.LittleEndian.PutUint32(table[4:], body.End)
			binary.LittleEndian.PutUint32(table[8:], body.Unwind)
			write(memory+12288, table[:])
			var old uint32
			if err := windows.VirtualProtect(memory, 16384, windows.PAGE_EXECUTE_READ, &old); err != nil {
				t.Fatal(err)
			}
			const returned, saved uint64 = 0x12345678, 0x8877665544332211
			original := rw + 4096
			var word [8]byte
			binary.LittleEndian.PutUint64(word[:], returned)
			write(original, word[:])
			binary.LittleEndian.PutUint64(word[:], saved)
			write(original-8, word[:])
			unwind := windows.NewLazySystemDLL("ntdll.dll").NewProc("RtlVirtualUnwind")
			for _, offset := range []int{0, prologue, prologue + 10, prologue + 13, len(code) - 1} {
				context := make([]byte, 1232)
				sp, value := original-8, uint64(memory)-0x20000+0x1080
				if offset == 0 || offset == len(code)-1 {
					sp, value = original, saved
				}
				if offset == prologue {
					value = saved
				}
				binary.LittleEndian.PutUint32(context[48:], 0x0010000b)
				binary.LittleEndian.PutUint64(context[152:], uint64(sp))
				binary.LittleEndian.PutUint64(context[contextOffset:], value)
				pc := memory + uintptr(plan.BodyRVA) + uintptr(offset)
				binary.LittleEndian.PutUint64(context[248:], uint64(pc))
				write(rw, context)
				unwind.Call(0, memory, pc, memory+12288, rw, rw+1280, rw+1288, 0)
				var n uintptr
				if err := windows.ReadProcessMemory(windows.CurrentProcess(), rw, &context[0], uintptr(len(context)), &n); err != nil || n != uintptr(len(context)) {
					t.Fatal("read unwound context", err)
				}
				if binary.LittleEndian.Uint64(context[152:]) != uint64(original+8) || binary.LittleEndian.Uint64(context[248:]) != returned || binary.LittleEndian.Uint64(context[contextOffset:]) != saved {
					t.Fatalf("caller restoration changed at offset %d: %x", offset, context[144:256])
				}
			}
		})
	}
}
