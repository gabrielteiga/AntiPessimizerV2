package x64

import (
	"bytes"
	"errors"
	"testing"
)

func TestVectorEncodingsCannotUseScalarValidation(t *testing.T) {
	planners := map[string]func([]byte) error{
		"prefix": func(code []byte) error { _, err := Build(code, 0x101020, 0x180000, 0x300000); return err },
		"leaf": func(code []byte) error {
			_, err := BuildLeaf(code, 0x101020, 0x180000, 0x300000, 0x400000, 1)
			return err
		},
		"PE leaf": func(code []byte) error {
			_, err := BuildPELeaf(scalarImage(code), peLeafRVA, uint32(len(code)), 0x100000, 0x180000, 0x300000, 0x400000, 1)
			return err
		},
		"PE function": func(code []byte) error {
			_, err := BuildPEFunction(scalarImage(code), peLeafRVA, uint32(len(code)), 0x100000, 0x180000, 0x300000, 0x400000, 0x500000, 1)
			return err
		},
	}
	for name, op := range map[string][]byte{
		// x86asm currently exposes VEX VMOVUPS as legacy ADC, with byte
		// memory/register operands. Its length alone is not a semantic proof.
		"VEX2 load":       {0xc5, 0xfc, 0x10, 0x01},
		"VEX2 store":      {0xc5, 0xfc, 0x11, 0x01},
		"VEX3 load":       {0xc4, 0xe1, 0x7c, 0x10, 0x01},
		"legacy plus VEX": {0x66, 0xc5, 0xfc, 0x10, 0x01},
		"XOP":             {0x8f, 0xe8, 0x78, 0xa2, 0xc1, 0x20},
		"EVEX load":       {0x62, 0xf1, 0x7c, 0x48, 0x10, 0x01},
	} {
		for planner, build := range planners {
			t.Run(name+"/"+planner, func(t *testing.T) {
				code := append(bytes.Repeat([]byte{0x90}, 16), op...)
				code = append(code, 0xc3)
				if err := build(code); !errors.Is(err, ErrUnsupported) {
					t.Fatal("unverified vector state passed scalar validation", err)
				}
			})
		}
	}
	for name, build := range planners {
		code := append(bytes.Repeat([]byte{0x90}, 16), 0x0f)
		if err := build(code); !errors.Is(err, ErrUnsupported) {
			t.Fatal("decoder error lost unsupported-plan classification", name, err)
		}
	}

	for _, op := range [][]byte{{0x0f, 0x10, 0x01}, {0x48, 0xb8, 0xc5, 0xfc, 0xc4, 0x62, 0, 0, 0, 0}} {
		code := append(bytes.Repeat([]byte{0x90}, 16), op...)
		code = append(code, 0xc3)
		for name, build := range planners {
			if err := build(code); err != nil {
				t.Fatal("legacy SSE or vector-like immediate rejected", name, err)
			}
		}
	}
}

func TestVectorPrefixesCannotAcquireLegacyHandlerFingerprints(t *testing.T) {
	for _, code := range [][]byte{{0xc5, 0xfc, 0x10, 0x01, 0xc3}, {0xc4, 0xe1, 0x7c, 0x10, 0x01, 0xc3}, {0x62, 0xf1, 0x7c, 0x48, 0x10, 0x01, 0xc3}} {
		if _, ok := normalizedHandlerFingerprint(code); ok {
			t.Fatal("vector operands obtained a scalar handler identity", code)
		}
	}
	for _, code := range [][]byte{{0x0f, 0x10, 0x01, 0xc3}, {0x48, 0xb8, 0xc5, 0xfc, 0xc4, 0x62, 0, 0, 0, 0, 0xc3}} {
		before := bytes.Clone(code)
		if _, ok := normalizedHandlerFingerprint(code); !ok || !bytes.Equal(code, before) {
			t.Fatal("legacy fingerprint or source changed", code)
		}
	}
}

func TestLegacyPopIsNotAnXOPPrefix(t *testing.T) {
	for _, code := range [][]byte{{0x8f, 0x00}, {0x8f, 0x44, 0x24, 8}, {0x41, 0x8f, 0x00}} {
		inst, err := decodeX64(code)
		if err != nil || inst.Op.String() != "POP" {
			t.Fatal("legacy POP was mistaken for XOP", code, err)
		}
	}
}
