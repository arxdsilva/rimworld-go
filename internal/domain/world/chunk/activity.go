// SPDX-License-Identifier: GPL-3.0-only
// Copyright (C) 2026 Arthur Rodrigues Xavier da Silva

package chunk

import "strconv"

// Activity is a chunk's update level (40.1): how often its upkeep runs.
// The levels are ordered, Sleeping lowest.
type Activity uint8

// The activity levels, lowest first.
const (
	ActivitySleeping Activity = iota
	ActivityBackground
	ActivityActive
	ActivityCritical
)

// NumActivities is the number of activity levels.
const NumActivities = 4

// CensusEvery is the ticks between activity censuses; BackgroundStride is
// the ticks between a Background chunk's upkeep visits. Both are untyped
// so they stay usable as an int interval.
const (
	CensusEvery      = 60
	BackgroundStride = 250
)

// String is the level's name.
func (a Activity) String() string {
	switch a {
	case ActivitySleeping:
		return "sleeping"
	case ActivityBackground:
		return "background"
	case ActivityActive:
		return "active"
	case ActivityCritical:
		return "critical"
	}
	return "activity(" + strconv.Itoa(int(a)) + ")"
}

// Stride is the ticks between upkeep visits at level a (0: never
// scheduled, woken by events).
func (a Activity) Stride() uint64 {
	switch a {
	case ActivityBackground:
		return BackgroundStride
	case ActivityActive, ActivityCritical:
		return 1
	}
	return 0
}

// Hold is the minimum ticks a chunk stays at level a before it may fall
// one step.
func (a Activity) Hold() uint64 {
	switch a {
	case ActivityBackground, ActivityActive:
		return 250
	case ActivityCritical:
		return 120
	}
	return 0
}

// Classify is the raw level of a chunk from what the census saw in it.
func Classify(hostileNear, occupied, upkeep bool) Activity {
	switch {
	case hostileNear:
		return ActivityCritical
	case occupied:
		return ActivityActive
	case upkeep:
		return ActivityBackground
	}
	return ActivitySleeping
}

// Settle applies hysteresis: from cur (held since tick since) towards raw
// at tick now, it returns the new level and the tick it was entered. It
// rises at once, restarts the hold while the cause persists and falls one
// level per elapsed hold.
func Settle(cur, raw Activity, since, now uint64) (Activity, uint64) {
	switch {
	case raw > cur:
		return raw, now
	case raw == cur:
		return cur, now
	}
	if now >= since && now-since >= cur.Hold() {
		return cur - 1, now
	}
	return cur, since
}
