package x64

import (
	"encoding/binary"
	"fmt"
	"golang.org/x/sys/windows"
	"syscall"
	"testing"
)

func TestNativeBoundedBitStringsPreserveCarryAndMemory(t *testing.T) {
	for _, opcode := range []byte{0xa3, 0xab, 0xb3, 0xbb} {
		for _, width := range []int{16, 32, 64} {
			t.Run(fmt.Sprintf("%x-%d", opcode, width), func(t *testing.T) {
				memory, err := windows.VirtualAlloc(0, 65536, windows.MEM_RESERVE|windows.MEM_COMMIT, windows.PAGE_READWRITE)
				if err != nil {
					t.Fatal(err)
				}
				clone, helper, table := memory+8192, memory+32768, memory+49152
				nt := windows.NewLazySystemDLL("ntdll.dll")
				registered := false
				defer func() {
					if registered {
						if ok, _, err := nt.NewProc("RtlDeleteFunctionTable").Call(table); ok == 0 {
							t.Error(err)
							return
						}
					}
					if err := windows.VirtualFree(memory, 0, windows.MEM_RELEASE); err != nil {
						t.Error(err)
					}
				}()
				write := func(at uintptr, data []byte) {
					t.Helper()
					var n uintptr
					if err := windows.WriteProcessMemory(windows.CurrentProcess(), at, &data[0], uintptr(len(data)), &n); err != nil || n != uintptr(len(data)) {
						t.Fatal("write", err, n)
					}
				}
				code := make([]byte, 16)
				for i := range code {
					code[i] = 0x90
				}
				if width == 16 {
					code = append(code, 0x66)
				}
				if width == 64 {
					code = append(code, 0x48)
				}
				code = append(code, 0x83, 0xe1, byte(width-1))
				if width == 16 {
					code = append(code, 0x66)
				}
				if width == 64 {
					code = append(code, 0x48)
				}
				code = append(code, 0x0f, opcode, 0x0d)
				code = binary.LittleEndian.AppendUint32(code, uint32(4096-len(code)-4))
				code = append(code, 0x0f, 0x92, 0xc0, 0x0f, 0xb6, 0xc0, 0xc3) // SETC AL; MOVZX EAX,AL; RET
				plan, err := BuildLeaf(code, uint64(memory), uint64(clone), uint64(helper), uint64(helper), 1)
				if err != nil {
					t.Fatal(err)
				}
				write(memory, code)
				write(clone, plan.Image)
				write(helper, []byte{0xc3})
				var functions [24]byte
				for i, f := range plan.Functions {
					binary.LittleEndian.PutUint32(functions[i*12:], f.Begin)
					binary.LittleEndian.PutUint32(functions[i*12+4:], f.End)
					binary.LittleEndian.PutUint32(functions[i*12+8:], f.Unwind)
				}
				write(table, functions[:])
				var old uint32
				if err := windows.VirtualProtect(memory, 65536, windows.PAGE_EXECUTE_READ, &old); err != nil {
					t.Fatal(err)
				}
				if err := windows.VirtualProtect(memory+4096, 4096, windows.PAGE_READWRITE, &old); err != nil {
					t.Fatal(err)
				}
				if ok, _, err := windows.NewLazySystemDLL("kernel32.dll").NewProc("FlushInstructionCache").Call(uintptr(windows.CurrentProcess()), memory, 65536); ok == 0 {
					t.Fatal(err)
				}
				if ok, _, err := nt.NewProc("RtlAddFunctionTable").Call(table, 2, clone); ok == 0 {
					t.Fatal(err)
				}
				registered = true
				for _, index := range []uint64{0, 1, 15, 31, 63, 64, ^uint64(0)} {
					const initial = uint64(0x5a5af00f87654321)
					bit := index & uint64(width-1)
					carry := (initial >> bit) & 1
					expected := initial
					switch opcode {
					case 0xab:
						expected |= 1 << bit
					case 0xb3:
						expected &^= 1 << bit
					case 0xbb:
						expected ^= 1 << bit
					}
					for _, entry := range []uintptr{memory, clone} {
						var data [8]byte
						binary.LittleEndian.PutUint64(data[:], initial)
						write(memory+4096, data[:])
						result, _, _ := syscall.SyscallN(entry, uintptr(index))
						var n uintptr
						if err := windows.ReadProcessMemory(windows.CurrentProcess(), memory+4096, &data[0], 8, &n); err != nil || n != 8 {
							t.Fatal("read", err, n)
						}
						if uint64(result) != carry || binary.LittleEndian.Uint64(data[:]) != expected {
							t.Fatalf("index=%x entry=%x carry=%x/%x memory=%x/%x", index, entry, result, carry, data, expected)
						}
					}
				}
			})
		}
	}
}
