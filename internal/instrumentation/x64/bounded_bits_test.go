package x64

import (
	"bytes"
	"encoding/binary"
	"errors"
	"testing"
)

func TestStaticBitStringsRequireMaskOnEveryIncomingPath(t *testing.T) {
	for _, opcode := range []byte{0xa3, 0xab, 0xb3, 0xbb} {
		for _, width := range []int{16, 32, 64} {
			for _, variant := range []string{"bounded", "branch bypass", "oversized mask", "negative mask", "wrong register", "intervening write", "branch through mask"} {
				code := bytes.Repeat([]byte{0x90}, 16)
				if variant == "branch bypass" || variant == "branch through mask" {
					code = append(code, 0xeb, 0)
				}
				maskStart := len(code)
				mask := byte(width - 1)
				if variant == "oversized mask" {
					mask = byte(width)
				}
				if variant == "negative mask" {
					mask = 0xff
				}
				if width == 16 {
					code = append(code, 0x66)
				}
				if width == 64 {
					code = append(code, 0x48)
				}
				modrm := byte(0xe1) // AND [R/E]CX,mask
				if variant == "wrong register" {
					modrm = 0xe2
				}
				code = append(code, 0x83, modrm, mask)
				if variant == "intervening write" {
					code = append(code, 0x48, 0x89, 0xc1)
				}
				bitStart := len(code)
				if width == 16 {
					code = append(code, 0x66)
				}
				if width == 64 {
					code = append(code, 0x48)
				}
				code = append(code, 0x0f, opcode, 0x0d)
				code = binary.LittleEndian.AppendUint32(code, uint32(0x1000-len(code)-4))
				code = append(code, 0xc3)
				if variant == "branch bypass" {
					code[17] = byte(bitStart - 18)
				}
				if variant == "branch through mask" {
					code[17] = byte(maskStart - 18)
				}
				valid := variant == "bounded" || variant == "branch through mask" || variant == "oversized mask"
				for name, build := range map[string]func() error{
					"leaf": func() error { _, err := BuildLeaf(code, 0x101020, 0x180000, 0x300000, 0x400000, 1); return err },
					"PE function": func() error {
						_, err := BuildPEFunction(scalarImage(code), peLeafRVA, uint32(len(code)), 0x100000, 0x180000, 0x300000, 0x400000, 0x500000, 1)
						return err
					},
				} {
					err := build()
					if valid && err != nil || !valid && !errors.Is(err, ErrUnsupported) {
						t.Errorf("%s op=%x width=%d %s: %v", name, opcode, width, variant, err)
					}
				}
			}
		}
	}
}
