package x64

import (
	"bytes"
	"errors"
	"testing"
)

func TestEveryScalarConditionalMoveRetainsEncodingAndRegisterPolicy(t *testing.T) {
	for condition := byte(0); condition < 16; condition++ {
		code := bytes.Repeat([]byte{0x90}, 16)
		code = append(code, 0x48, 0x39, 0xd0, 0x48, 0x0f, 0x40|condition, 0xc1, 0xc3)
		plan, err := BuildLeaf(code, 0x101020, 0x180000, 0x300000, 0x400000, 1)
		if err != nil || !bytes.Equal(plan.Image[plan.BodyRVA:plan.BodyRVA+uint32(len(code))-1], code[:len(code)-1]) {
			t.Fatal("conditional move changed", condition, err)
		}
		bad := bytes.Clone(code)
		bad[len(bad)-2] = 0xd9 // destination RBX, source RCX
		if _, err := BuildLeaf(bad, 0x101020, 0x180000, 0x300000, 0x400000, 1); !errors.Is(err, ErrUnsupported) {
			t.Fatal("nonvolatile destination accepted", condition, err)
		}
	}
}

func TestConditionalMoveFlagModelBoundaryCases(t *testing.T) {
	for _, c := range []struct {
		a, b                       uint64
		overflow, negative, parity bool
	}{
		{0, 0, false, false, true},
		{0, 1, false, true, true},
		{1, 0, false, false, false},
		{1 << 63, 1, true, false, true},
		{1<<63 - 1, ^uint64(0), true, true, true},
	} {
		for _, want := range []struct {
			condition byte
			value     bool
		}{{0, c.overflow}, {1, !c.overflow}, {8, c.negative}, {9, !c.negative}, {10, c.parity}, {11, !c.parity}} {
			if got := differentialCondition(want.condition, c.a, c.b); got != want.value {
				t.Errorf("a=%x b=%x condition=%x got=%v", c.a, c.b, want.condition, got)
			}
		}
	}
}
