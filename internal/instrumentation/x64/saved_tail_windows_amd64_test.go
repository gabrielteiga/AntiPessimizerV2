package x64

import (
	"bytes"
	"encoding/binary"
	"fmt"
	"testing"

	"golang.org/x/sys/windows"
)

func TestSavedRegisterTailFramesVirtualUnwindEveryReloadAndRelease(t *testing.T) {
	for _, biased := range []bool{false, true} {
		for _, far := range []bool{false, true} {
			for kind := byte(0); kind < 3; kind++ {
				t.Run(fmt.Sprintf("biased%t-far%t-kind%d", biased, far, kind), func(t *testing.T) {
					memory, err := windows.VirtualAlloc(0, 16384, windows.MEM_RESERVE|windows.MEM_COMMIT, windows.PAGE_READWRITE)
					if err != nil {
						t.Fatal(err)
					}
					defer windows.VirtualFree(memory, 0, windows.MEM_RELEASE)
					stack, err := windows.VirtualAlloc(0, 8192, windows.MEM_RESERVE|windows.MEM_COMMIT, windows.PAGE_READWRITE)
					if err != nil {
						t.Fatal(err)
					}
					defer windows.VirtualFree(stack, 0, windows.MEM_RELEASE)
					write := func(address uintptr, data []byte) {
						t.Helper()
						var n uintptr
						if err := windows.WriteProcessMemory(windows.CurrentProcess(), address, &data[0], uintptr(len(data)), &n); err != nil || n != uintptr(len(data)) {
							t.Fatal("write private unwind fixture", err)
						}
					}
					image, code, info, restoration, _ := savedTailFixture(biased, far, kind)
					plan, err := BuildPEFunction(image, peLeafRVA, uint32(len(code)), uint64(memory)-0x20000, uint64(memory), uint64(memory+8192), uint64(memory+8200), uint64(memory+8300), 1)
					// Complete selection is required for every transfer.
					if err == nil {
						t.Fatal("saved tail accepted without its target")
					}
					p, err := NewPEImage(image)
					if err != nil {
						t.Fatal(err)
					}
					plan, err = p.BuildSelectedFunction(peLeafRVA, uint32(len(code)), uint64(memory)-0x20000, uint64(memory), uint64(memory+8192), uint64(memory+8200), uint64(memory+8300), 1, []uint32{0x1080, 0x10a0})
					if err != nil {
						t.Fatal(err)
					}
					write(memory, plan.Image)
					var table bytes.Buffer
					if err := binary.Write(&table, binary.LittleEndian, plan.Functions[1]); err != nil {
						t.Fatal(err)
					}
					write(memory+12288, table.Bytes())
					var old uint32
					if err := windows.VirtualProtect(memory, 16384, windows.PAGE_EXECUTE_READ, &old); err != nil {
						t.Fatal(err)
					}
					frame, caller := stack+2048, stack+2048+72
					const savedRBX, savedRBP, returnPC = uint64(0x123456789abcdef0), uint64(0x1111222233334444), uint64(0x12345678)
					put := func(address uintptr, value uint64) {
						var b [8]byte
						binary.LittleEndian.PutUint64(b[:], value)
						write(address, b[:])
					}
					put(frame+48, savedRBX)
					put(frame+64, savedRBP)
					put(caller, returnPC)
					xmm := []byte{1, 2, 3, 4, 5, 6, 7, 8, 9, 10, 11, 12, 13, 14, 15, 16}
					write(frame+32, xmm)
					type phase struct{ offset, step int }
					phases := []phase{{int(info[1]), 0}}
					xmmBytes, gprBytes, restBytes := 6, 5, 15
					if biased {
						xmmBytes, gprBytes, restBytes = 5, 4, 14
					}
					if kind == 2 {
						phases = append(phases, phase{restoration, 0}) // dispatch before either reload sequence
						restoration += 6
					}
					copies := 1
					if kind == 2 {
						copies = 2
					}
					for copyIndex := 0; copyIndex < copies; copyIndex++ {
						at := restoration + copyIndex*(restBytes+5)
						phases = append(phases, phase{at, 0}, phase{at + xmmBytes, 1}, phase{at + xmmBytes + gprBytes, 2}, phase{at + xmmBytes + gprBytes + 4, 3})
						if biased {
							phases = append(phases, phase{at + restBytes, 4})
						}
					}
					for _, phase := range phases {
						context := make([]byte, 1232)
						binary.LittleEndian.PutUint32(context[48:], 0x0010000b)
						sp := frame
						if phase.step >= 3 {
							sp = caller
							if biased && phase.step == 3 {
								sp -= 8
							}
						}
						binary.LittleEndian.PutUint64(context[152:], uint64(sp))
						if biased {
							binary.LittleEndian.PutUint64(context[160:], uint64(frame+32))
							if phase.step == 4 {
								binary.LittleEndian.PutUint64(context[160:], savedRBP)
							}
						}
						if phase.step >= 1 {
							copy(context[512:], xmm)
						}
						if phase.step >= 2 {
							binary.LittleEndian.PutUint64(context[144:], savedRBX)
						}
						pc := memory + uintptr(plan.BodyRVA) + uintptr(phase.offset)
						binary.LittleEndian.PutUint64(context[248:], uint64(pc))
						write(stack, context)
						windows.NewLazySystemDLL("ntdll.dll").NewProc("RtlVirtualUnwind").Call(0, memory, pc, memory+12288, stack, stack+1600, stack+1608, 0)
						var n uintptr
						if err := windows.ReadProcessMemory(windows.CurrentProcess(), stack, &context[0], uintptr(len(context)), &n); err != nil || n != uintptr(len(context)) {
							t.Fatal(err)
						}
						if binary.LittleEndian.Uint64(context[152:]) != uint64(caller+8) || binary.LittleEndian.Uint64(context[248:]) != returnPC || binary.LittleEndian.Uint64(context[144:]) != savedRBX || !bytes.Equal(context[512:528], xmm) || biased && binary.LittleEndian.Uint64(context[160:]) != savedRBP {
							t.Fatal("saved tail lost caller SP/PC/RBX/RBP/XMM6", phase)
						}
					}
				})
			}
		}
	}
}
