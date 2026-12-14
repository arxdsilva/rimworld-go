// SPDX-License-Identifier: GPL-3.0-only
// Copyright (C) 2026 Arthur Rodrigues Xavier da Silva

package windows

import (
	"math"
	"testing"
)

func TestDetailedCapStepperBeyondLegacyRange(t *testing.T) {
	for _, test := range []struct {
		value int
		up    bool
		want  int
		ok    bool
	}{
		{-1, true, 0, true},
		{30, true, 31, true},
		{40, true, 41, true},
		{40, false, 39, true},
		{math.MaxInt, true, math.MaxInt, false},
		{-1, false, -1, false},
	} {
		got, ok := stepDetailedCap(test.value, test.up)
		if ok != test.ok || got != test.want {
			t.Errorf("stepDetailedCap(%d, %v) = %d, %v; want %d, %v", test.value, test.up, got, ok, test.want, test.ok)
		}
	}
	if got, ok := StepCap(30, true); ok || got != 31 {
		t.Fatalf("legacy cap boundary changed: %d, %v", got, ok)
	}
}

func TestDetailedYoungSummary(t *testing.T) {
	for _, test := range []struct {
		males, females int
		want           string
	}{
		{-1, -1, "-/-"},
		{0, -1, "0/-"},
		{-1, 3, "-/3"},
		{4, 8, "4/8"},
	} {
		if got := detailedYoungSummary(test.males, test.females); got != test.want {
			t.Errorf("young male/female caps = %q, want %q", got, test.want)
		}
	}
}
