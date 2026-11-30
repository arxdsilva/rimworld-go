// SPDX-License-Identifier: GPL-3.0-only
// Copyright (C) 2026 Arthur Rodrigues Xavier da Silva

package craft

import (
	"testing"

	"rimworld-go/internal/domain/economy/item"
	"rimworld-go/internal/domain/sim/entity"
)

// TestRotSkipsAsleepLooseStacks (40.1): a loose stack on an asleep tile is
// not rotted or written (its chunk holds no loose perishable stack, so the
// pass would not touch it), while a carried stack on the same tile and a
// loose stack on an awake tile always rot.
func TestRotSkipsAsleepLooseStacks(t *testing.T) {
	t.Parallel()
	f := newFake()
	c := New(f)
	f.put(1, item.Stack{Kind: item.Meat, Qty: 5, X: 1, Y: 1})                // loose, asleep
	f.put(2, item.Stack{Kind: item.Meat, Qty: 2, X: 1, Y: 1, Carrier: pawn}) // carried over the asleep tile
	f.put(3, item.Stack{Kind: item.Meat, Qty: 4, X: 2, Y: 1})                // loose, awake
	f.pos = map[entity.EntityID][2]int{pawn: {1, 1}}
	f.asleep = map[[2]int]bool{{1, 1}: true}
	c.Condition.Rot(250)
	if st := f.stacks[1]; st.Rot != 0 {
		t.Fatalf("asleep loose stack rotted: %+v", st)
	}
	if st := f.stacks[2]; st.Rot == 0 {
		t.Fatalf("carried stack over an asleep tile did not rot: %+v", st)
	}
	if st := f.stacks[3]; st.Rot == 0 {
		t.Fatalf("awake loose stack did not rot: %+v", st)
	}
}

// TestRotAwakeByDefault (40.1): with no tile asleep, Rot writes every
// perishable stack, as before the gate.
func TestRotAwakeByDefault(t *testing.T) {
	t.Parallel()
	f := newFake()
	c := New(f)
	f.put(1, item.Stack{Kind: item.Meat, Qty: 5, X: 1, Y: 1})
	c.Condition.Rot(250)
	if st := f.stacks[1]; st.Rot == 0 {
		t.Fatalf("loose stack did not rot: %+v", st)
	}
}
