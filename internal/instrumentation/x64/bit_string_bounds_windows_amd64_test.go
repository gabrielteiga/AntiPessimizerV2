package x64

import (
	"bytes"
	"encoding/binary"
	"fmt"
	"golang.org/x/sys/windows"
	"syscall"
	"testing"
)

func TestNativeMultiwordBitStringsPreserveCarryAndMemory(t *testing.T) {
	for _, c := range bitStringCPUCases() {
		t.Run(fmt.Sprintf("%d-%s-%x", c.width, c.mode, c.opcode), func(t *testing.T) {
			memory, err := windows.VirtualAlloc(0, 131072, windows.MEM_RESERVE|windows.MEM_COMMIT, windows.PAGE_READWRITE)
			if err != nil {
				t.Fatal(err)
			}
			clone, helper, table, pool := memory+8192, memory+32768, memory+49152, memory+65536
			nt := windows.NewLazySystemDLL("ntdll.dll")
			registered := false
			defer func() {
				if registered {
					if ok, _, err := nt.NewProc("RtlDeleteFunctionTable").Call(table); ok == 0 {
						t.Error("delete table", err)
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
			code := makeBitStringProgram(c.width, c.producer, c.mode == "guard-word", c.opcode, uint64(memory), uint64(pool), []byte{0xc3}).code
			plan, err := BuildLeaf(code, uint64(memory), uint64(clone), uint64(helper), uint64(helper), 1)
			if err != nil {
				t.Fatal(err)
			}
			write(memory, code)
			write(clone, plan.Image)
			write(helper, differentialClobberCode())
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
			if ok, _, err := windows.NewLazySystemDLL("kernel32.dll").NewProc("FlushInstructionCache").Call(uintptr(windows.CurrentProcess()), memory, 65536); ok == 0 {
				t.Fatal(err)
			}
			if ok, _, err := nt.NewProc("RtlAddFunctionTable").Call(table, 2, clone); ok == 0 {
				t.Fatal(err)
			}
			registered = true
			initial := bitStringCPUData()
			observed := make([]byte, len(initial))
			for _, args := range bitStringCPUInputs() {
				want, data := bitStringCPUExpected(initial, c.mode, c.width, c.opcode, args[0])
				for _, entry := range []uintptr{memory, clone} {
					write(pool, initial)
					result, _, _ := syscall.SyscallN(entry, uintptr(args[0]))
					var n uintptr
					if err := windows.ReadProcessMemory(windows.CurrentProcess(), pool, &observed[0], uintptr(len(observed)), &n); err != nil || n != uintptr(len(observed)) {
						t.Fatal("read", err, n)
					}
					if uint64(result) != want || !bytes.Equal(observed, data) {
						t.Fatalf("index=%x entry=%x carry=%x/%x memory_match=%t", args[0], entry, result, want, bytes.Equal(observed, data))
					}
				}
			}
		})
	}
}
