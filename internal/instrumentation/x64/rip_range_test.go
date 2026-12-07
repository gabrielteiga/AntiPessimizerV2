package x64

import (
	"bytes"
	"encoding/binary"
	"errors"
	"testing"
)

func TestRIPMemoryRangesCannotStraddlePatchedSourceOrAllocation(t *testing.T) {
	const source, clone = uint64(0x101020), uint64(0x180000)
	builders := map[string]func([]byte) error{
		"prefix": func(code []byte) error { _, err := Build(code, source, clone, 0x300000); return err },
		"leaf":   func(code []byte) error { _, err := BuildLeaf(code, source, clone, 0x300000, 0x400000, 1); return err },
		"PE leaf": func(code []byte) error {
			_, err := BuildPELeaf(scalarImage(code), peLeafRVA, uint32(len(code)), 0x100000, clone, 0x300000, 0x400000, 1)
			return err
		},
		"PE function": func(code []byte) error {
			_, err := BuildPEFunction(scalarImage(code), peLeafRVA, uint32(len(code)), 0x100000, clone, 0x300000, 0x400000, 0x500000, 1)
			return err
		},
	}
	for name, build := range builders {
		t.Run(name, func(t *testing.T) {
			for _, op := range []struct {
				name  string
				code  []byte
				width uint64
			}{
				{"qword load", []byte{0x48, 0x8b, 0x05}, 8},
				{"qword store", []byte{0x48, 0x89, 0x05}, 8},
				{"SSE load", []byte{0x0f, 0x10, 0x05}, 16},
				{"SSE store", []byte{0x0f, 0x11, 0x05}, 16},
				{"byte load", []byte{0x0f, 0xb6, 0x05}, 1},
				{"LEA address", []byte{0x48, 0x8d, 0x05}, 1},
			} {
				for _, region := range []uint64{source, clone} {
					for _, distance := range []uint64{op.width, op.width - 1} {
						target := region - distance
						code := bytes.Clone(op.code)
						code = binary.LittleEndian.AppendUint32(code, uint32(int32(int64(target)-int64(source+uint64(len(op.code))+4))))
						code = append(code, bytes.Repeat([]byte{0x90}, 16)...)
						code = append(code, 0xc3)
						before := bytes.Clone(code)
						err := build(code)
						overlaps := distance < op.width
						// The full-function planner deliberately supports LEA of its own entry.
						selfLEA := name == "PE function" && op.name == "LEA address" && target == source
						if overlaps && !selfLEA && !errors.Is(err, ErrUnsupported) {
							t.Errorf("%s region=%x distance=%d accepted overlapping range: %v", op.name, region, distance, err)
						} else if (!overlaps || selfLEA) && err != nil {
							t.Errorf("%s region=%x distance=%d rejected adjacent range: %v", op.name, region, distance, err)
						}
						if !bytes.Equal(before, code) {
							t.Fatal("planner mutated source")
						}
					}
				}
			}
		})
	}
}

func TestRIPBitStringsRequireBoundedBitOffsets(t *testing.T) {
	for _, opcode := range []byte{0xa3, 0xab, 0xb3, 0xbb} { // BT/BTS/BTR/BTC memory,RCX
		code := []byte{0x48, 0x0f, opcode, 0x0d, 0, 1, 0, 0}
		code = append(code, bytes.Repeat([]byte{0x90}, 16)...)
		code = append(code, 0xc3)
		if _, err := BuildLeaf(code, 0x101020, 0x180000, 0x300000, 0x400000, 1); !errors.Is(err, ErrUnsupported) {
			t.Errorf("dynamic bit offset can escape RIP range: opcode %x, %v", opcode, err)
		}
		if _, err := BuildPEFunction(scalarImage(code), peLeafRVA, uint32(len(code)), 0x100000, 0x180000, 0x300000, 0x400000, 0x500000, 1); !errors.Is(err, ErrUnsupported) {
			t.Errorf("native dynamic RIP bit offset accepted: opcode %x, %v", opcode, err)
		}
	}
	for _, modrm := range []byte{0x25, 0x2d, 0x35, 0x3d} {
		code := []byte{0x48, 0x0f, 0xba, modrm, 0, 1, 0, 0, 63}
		code = append(code, bytes.Repeat([]byte{0x90}, 16)...)
		code = append(code, 0xc3)
		if _, err := BuildLeaf(code, 0x101020, 0x180000, 0x300000, 0x400000, 1); err != nil {
			t.Errorf("bounded immediate bit rejected: %x, %v", modrm, err)
		}
	}
}

func TestRIPMemoryRangeCannotCrossUserAddressLimit(t *testing.T) {
	const source = maxUserAddress - 4096
	for _, distance := range []uint64{8, 7, 1} {
		code := []byte{0x48, 0x8b, 0x05}
		code = binary.LittleEndian.AppendUint32(code, uint32(maxUserAddress-distance-(source+7)))
		code = append(code, bytes.Repeat([]byte{0x90}, 16)...)
		code = append(code, 0xc3)
		_, err := BuildLeaf(code, source, source-65536, source-131072, source-196608, 1)
		if distance >= 8 && err != nil || distance < 8 && !errors.Is(err, ErrUnsupported) {
			t.Errorf("distance=%d error=%v", distance, err)
		}
	}
}

func TestAbsoluteMemoryRangesRespectRebasingAndSourceBoundaries(t *testing.T) {
	const source, clone = uint64(0x101020), uint64(0x180000)
	for _, opcode := range []byte{0xa1, 0xa3} {
		for _, region := range []uint64{source, clone} {
			for _, distance := range []uint64{8, 7, 0} {
				code := []byte{0x48, opcode}
				code = binary.LittleEndian.AppendUint64(code, region-distance)
				code = append(code, bytes.Repeat([]byte{0x90}, 16)...)
				code = append(code, 0xc3)
				for name, build := range map[string]func() error{
					"prefix": func() error { _, err := Build(code, source, clone, 0x300000); return err },
					"leaf":   func() error { _, err := BuildLeaf(code, source, clone, 0x300000, 0x400000, 1); return err },
				} {
					err := build()
					if distance == 8 && err != nil || distance < 8 && !errors.Is(err, ErrUnsupported) {
						t.Errorf("%s opcode=%x region=%x distance=%d: %v", name, opcode, region, distance, err)
					}
				}
			}
		}
		for _, distance := range []uint64{8, 7, 0} {
			code := literalGetterCode()
			code = append(code[:len(code)-1], bytes.Repeat([]byte{0x90}, 16)...)
			code = append(code, 0xc3)
			code[1] = opcode
			binary.LittleEndian.PutUint64(code[2:], testTableImageBase+uint64(peLeafRVA)-distance)
			image := literalPE(code, 2)
			for name, build := range map[string]func() error{
				"PE leaf": func() error {
					_, err := BuildPELeaf(image, peLeafRVA, uint32(len(code)), 0x150000000, 0x150180000, 0x150300000, 0x150300100, 1)
					return err
				},
				"PE function": func() error {
					_, err := BuildPEFunction(image, peLeafRVA, uint32(len(code)), 0x150000000, 0x150180000, 0x150300000, 0x150300100, 0x150300200, 1)
					return err
				},
			} {
				err := build()
				if distance == 8 && err != nil || distance < 8 && !errors.Is(err, ErrUnsupported) {
					t.Errorf("%s rebased opcode=%x distance=%d: %v", name, opcode, distance, err)
				}
			}
		}
	}
	// A direct null dereference must retain the original fault, not be confused
	// with an overflowing range. Register-relative fault paths remain separate.
	code := append([]byte{0x48, 0xa1}, make([]byte, 8)...)
	code = append(code, bytes.Repeat([]byte{0x90}, 16)...)
	code = append(code, 0xc3)
	if _, err := BuildLeaf(code, source, clone, 0x300000, 0x400000, 1); err != nil {
		t.Fatal("null fault operand rejected", err)
	}
}
