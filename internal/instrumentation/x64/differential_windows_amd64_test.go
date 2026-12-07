package x64

import (
	"encoding/binary"
	"fmt"
	"math/rand"
	"syscall"
	"testing"

	"golang.org/x/sys/windows"
)

func TestNativeGeneratedLeavesMatchIndependentModels(t *testing.T) {
	for program := int64(0); program < 64; program++ {
		t.Run(fmt.Sprintf("seed-%x", 0x5eed+program), func(t *testing.T) {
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
						t.Error("delete generated unwind table", err)
						return
					}
				}
				if err := windows.VirtualFree(memory, 0, windows.MEM_RELEASE); err != nil {
					t.Error(err)
				}
			}()
			write := func(at uintptr, data []byte) {
				t.Helper()
				if len(data) == 0 {
					return
				}
				var n uintptr
				if err := windows.WriteProcessMemory(windows.CurrentProcess(), at, &data[0], uintptr(len(data)), &n); err != nil || n != uintptr(len(data)) {
					t.Fatal("write generated program", err)
				}
			}
			code, constants, model := differentialProgram(0x5eed+program, program%2 != 0)
			plan, err := BuildLeaf(code, uint64(memory), uint64(clone), uint64(helper), uint64(helper), uint32(program+1))
			if err != nil {
				t.Fatal(err)
			}
			if len(code) >= 4096 || len(constants) >= 4096 || len(plan.Image) >= 16384 {
				t.Fatal("generated region exceeded bounds")
			}
			write(memory, code)
			write(memory+4096, constants)
			write(clone, plan.Image)
			// A stress callback clobbers every volatile GPR/XMM and deliberately
			// changes MXCSR control bits. Probes must restore the caller.
			var clobber []byte
			for _, reg := range []byte{0, 1, 2, 8, 9, 10, 11} {
				rex := byte(0x48)
				if reg >= 8 {
					rex = 0x49
				}
				clobber = append(clobber, rex, 0xb8|(reg&7))
				clobber = binary.LittleEndian.AppendUint64(clobber, 0xbadf00d123456789)
			}
			for reg := byte(0); reg < 6; reg++ {
				clobber = append(clobber, 0x66, 0x0f, 0xef, 0xc0|reg<<3|reg)
			}
			clobber = append(clobber, 0x0f, 0xae, 0x15, 1, 0, 0, 0, 0xc3) // LDMXCSR [RIP+1], RET
			clobber = binary.LittleEndian.AppendUint32(clobber, 0x7f80)
			write(helper, clobber)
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
			inputs := rand.New(rand.NewSource(0x12340000 + program))
			for sample := 0; sample < 64; sample++ {
				var args [6]uint64
				for i := range args {
					args[i] = inputs.Uint64()
					if sample < 4 {
						args[i] = []uint64{0, ^uint64(0), 1 << 63, 0x5555555555555555}[sample]
					}
				}
				expected := model(args)
				original, _, _ := syscall.SyscallN(memory, uintptr(args[0]), uintptr(args[1]), uintptr(args[2]), uintptr(args[3]), uintptr(args[4]), uintptr(args[5]))
				relocated, _, _ := syscall.SyscallN(clone, uintptr(args[0]), uintptr(args[1]), uintptr(args[2]), uintptr(args[3]), uintptr(args[4]), uintptr(args[5]))
				if uint64(original) != expected || uint64(relocated) != expected {
					t.Fatalf("sample %d args=%x expected=%x original=%x clone=%x code=%x", sample, args, expected, original, relocated, code)
				}
			}
		})
	}
	t.Log("64 fixed-seed integer/SSE2 programs x 64 inputs: original and clone compared with independent models; callbacks clobber GPR/XMM/MXCSR")
}
