// SPDX-License-Identifier: GPL-3.0-only
// Copyright (C) 2026 Arthur Rodrigues Xavier da Silva

package chunk

import "testing"

func TestActivityStrideHoldString(t *testing.T) {
	cases := []struct {
		a      Activity
		name   string
		stride uint64
		hold   uint64
	}{
		{ActivitySleeping, "sleeping", 0, 0},
		{ActivityBackground, "background", BackgroundStride, 250},
		{ActivityActive, "active", 1, 250},
		{ActivityCritical, "critical", 1, 120},
		{Activity(9), "activity(9)", 0, 0},
	}
	for _, c := range cases {
		if got := c.a.String(); got != c.name {
			t.Errorf("%d String = %q, want %q", c.a, got, c.name)
		}
		if got := c.a.Stride(); got != c.stride {
			t.Errorf("%s Stride = %d, want %d", c.name, got, c.stride)
		}
		if got := c.a.Hold(); got != c.hold {
			t.Errorf("%s Hold = %d, want %d", c.name, got, c.hold)
		}
	}
	if NumActivities != 4 || CensusEvery != 60 || BackgroundStride != 250 {
		t.Fatal("constants moved")
	}
}

func TestClassifyPriority(t *testing.T) {
	cases := []struct {
		hostile, occupied, upkeep bool
		want                      Activity
	}{
		{false, false, false, ActivitySleeping},
		{false, false, true, ActivityBackground},
		{false, true, false, ActivityActive},
		{false, true, true, ActivityActive},
		{true, false, false, ActivityCritical},
		{true, false, true, ActivityCritical},
		{true, true, false, ActivityCritical},
		{true, true, true, ActivityCritical},
	}
	for _, c := range cases {
		if got := Classify(c.hostile, c.occupied, c.upkeep); got != c.want {
			t.Errorf("Classify(%v,%v,%v) = %v, want %v", c.hostile, c.occupied, c.upkeep, got, c.want)
		}
	}
}

func TestSettleRisesAtOnceFallsAfterHold(t *testing.T) {
	type res struct {
		a     Activity
		since uint64
	}
	cases := []struct {
		name       string
		cur, raw   Activity
		since, now uint64
		want       res
	}{
		{"rise by 1", ActivityBackground, ActivityActive, 100, 101, res{ActivityActive, 101}},
		{"rise by 3", ActivitySleeping, ActivityCritical, 100, 101, res{ActivityCritical, 101}},
		{"equal restarts hold", ActivityActive, ActivityActive, 100, 300, res{ActivityActive, 300}},
		{"fall blocked at hold-1", ActivityActive, ActivitySleeping, 100, 100 + 249, res{ActivityActive, 100}},
		{"fall at hold", ActivityActive, ActivitySleeping, 100, 100 + 250, res{ActivityBackground, 350}},
		{"fall past hold, one level", ActivityCritical, ActivitySleeping, 0, 5000, res{ActivityActive, 5000}},
		{"critical hold is 120", ActivityCritical, ActivityActive, 0, 120, res{ActivityActive, 120}},
		{"critical blocked at 119", ActivityCritical, ActivityActive, 0, 119, res{ActivityCritical, 0}},
		{"never below raw", ActivityActive, ActivityBackground, 0, 250, res{ActivityBackground, 250}},
		{"sleeping stays", ActivitySleeping, ActivitySleeping, 7, 9, res{ActivitySleeping, 9}},
		{"clock reset is elapsed 0", ActivityActive, ActivitySleeping, 500, 10, res{ActivityActive, 500}},
	}
	for _, c := range cases {
		a, s := Settle(c.cur, c.raw, c.since, c.now)
		if a != c.want.a || s != c.want.since {
			t.Errorf("%s: got (%v,%d), want (%v,%d)", c.name, a, s, c.want.a, c.want.since)
		}
	}
	// One level per call, then the next fall waits a fresh hold.
	a, s := Settle(ActivityCritical, ActivitySleeping, 0, 1000)
	a, s = Settle(a, ActivitySleeping, s, 1001)
	if a != ActivityActive || s != 1000 {
		t.Fatalf("second call fell again: (%v,%d)", a, s)
	}
}

func TestSettleDoesNotFlap(t *testing.T) {
	cur, since := ActivityActive, uint64(0)
	for now := uint64(1); now <= 2000; now++ {
		raw := ActivityActive
		if (now/10)%2 == 1 {
			raw = ActivitySleeping
		}
		cur, since = Settle(cur, raw, since, now)
		if cur < ActivityActive {
			t.Fatalf("tick %d: dropped to %v", now, cur)
		}
	}
	cur, since = ActivityActive, 0
	want := ActivityActive.Hold() + ActivityBackground.Hold()
	for now := uint64(1); now <= want+10; now++ {
		cur, since = Settle(cur, ActivitySleeping, since, now)
		if now < want && cur == ActivitySleeping {
			t.Fatalf("tick %d: slept before %d", now, want)
		}
		if now == want && cur != ActivitySleeping {
			t.Fatalf("tick %d: level %v, want sleeping", now, cur)
		}
	}
}
