// SPDX-License-Identifier: GPL-3.0-only
// Copyright (C) 2026 Arthur Rodrigues Xavier da Silva

package starstate

import (
	"bytes"
	"encoding/binary"
	"errors"
	"fmt"
	"math/big"
	"slices"

	"go.starlark.net/starlark"
)

// encoder appends one value's canonical bytes to buf, refusing to grow
// past MaxPayload.
type encoder struct{ buf []byte }

// dictItem is one dict entry with its key's encoding, the sort key.
type dictItem struct {
	key []byte
	val starlark.Value
}

// Encode is v's canonical payload: None, bools, ints, strings, bytes and
// lists, tuples and dicts of them (dict keys strings or ints, in the
// order of their encodings), at most MaxPayload bytes and MaxDepth
// containers deep. Any other type is an error naming it.
func Encode(v starlark.Value) ([]byte, error) {
	e := &encoder{}
	if err := e.value(v, 0); err != nil {
		return nil, err
	}
	return e.buf, nil
}

// room fails when n more bytes would pass MaxPayload.
func (e *encoder) room(n uint64) error {
	if uint64(len(e.buf))+n > MaxPayload {
		return errTooLong
	}
	return nil
}

// uvarint appends x as a minimal uvarint.
func (e *encoder) uvarint(x uint64) error {
	var tmp [binary.MaxVarintLen64]byte
	if err := e.room(uint64(binary.PutUvarint(tmp[:], x))); err != nil { // #nosec G115 -- PutUvarint returns 1..MaxVarintLen64
		return err
	}
	e.buf = binary.AppendUvarint(e.buf, x)
	return nil
}

// tag appends one tag byte.
func (e *encoder) tag(t byte) error {
	if err := e.room(1); err != nil {
		return err
	}
	e.buf = append(e.buf, t)
	return nil
}

// raw appends a length and the bytes s.
func (e *encoder) raw(s string) error {
	if err := e.uvarint(uint64(len(s))); err != nil {
		return err
	}
	if err := e.room(uint64(len(s))); err != nil {
		return err
	}
	e.buf = append(e.buf, s...)
	return nil
}

// value appends v, which sits inside depth containers.
func (e *encoder) value(v starlark.Value, depth int) error {
	switch v := v.(type) {
	case starlark.NoneType:
		return e.tag(tagNone)
	case starlark.Bool:
		if v {
			return e.tag(tagTrue)
		}
		return e.tag(tagFalse)
	case starlark.Int:
		return e.integer(v)
	case starlark.String:
		return e.tagged(tagStr, string(v))
	case starlark.Bytes:
		return e.tagged(tagBytes, string(v))
	case *starlark.List:
		return e.seq(tagList, v, depth)
	case starlark.Tuple:
		return e.seq(tagTuple, v, depth)
	case *starlark.Dict:
		return e.dict(v, depth)
	case nil:
		return errors.New("cannot save a nil value")
	}
	return fmt.Errorf("cannot save a %s", v.Type())
}

// tagged appends a tag, a length and the bytes s.
func (e *encoder) tagged(t byte, s string) error {
	if err := e.tag(t); err != nil {
		return err
	}
	return e.raw(s)
}

// integer appends an int: the sign byte (1 when negative), then the
// big-endian magnitude with no leading zero as a length and bytes; zero
// has no magnitude bytes.
func (e *encoder) integer(i starlark.Int) error {
	b := i.BigInt()
	sign := byte(0)
	if b.Sign() < 0 {
		sign = 1
	}
	if err := e.tag(tagInt); err != nil {
		return err
	}
	if err := e.tag(sign); err != nil {
		return err
	}
	return e.raw(string(new(big.Int).Abs(b).Bytes()))
}

// seq appends a list or tuple: its count, then its items.
func (e *encoder) seq(t byte, s starlark.Indexable, depth int) error {
	if depth >= MaxDepth {
		return errTooDeep
	}
	if err := e.tag(t); err != nil {
		return err
	}
	n := s.Len()
	if err := e.uvarint(uint64(n)); err != nil { // #nosec G115 -- n is a Len, >= 0
		return err
	}
	for i := range n {
		if err := e.value(s.Index(i), depth+1); err != nil {
			return err
		}
	}
	return nil
}

// dict appends a dict: its count, then (key, value) pairs sorted by the
// keys' encodings.
func (e *encoder) dict(d *starlark.Dict, depth int) error {
	if depth >= MaxDepth {
		return errTooDeep
	}
	if err := e.tag(tagDict); err != nil {
		return err
	}
	if err := e.uvarint(uint64(d.Len())); err != nil { // #nosec G115 -- a Len, >= 0
		return err
	}
	items := make([]dictItem, 0, d.Len())
	for _, kv := range d.Items() {
		switch kv[0].(type) {
		case starlark.String, starlark.Int:
		default:
			return fmt.Errorf("a dict key must be a string or an int, got %s", kv[0].Type())
		}
		k := &encoder{}
		if err := k.value(kv[0], depth+1); err != nil {
			return err
		}
		items = append(items, dictItem{key: k.buf, val: kv[1]})
	}
	slices.SortFunc(items, func(a, b dictItem) int { return bytes.Compare(a.key, b.key) })
	for _, it := range items {
		if err := e.room(uint64(len(it.key))); err != nil {
			return err
		}
		e.buf = append(e.buf, it.key...)
		if err := e.value(it.val, depth+1); err != nil {
			return err
		}
	}
	return nil
}

// decoder reads one payload from p at i.
type decoder struct {
	p []byte
	i int
}

// Decode is the frozen value payload p encodes. It refuses anything
// Encode would not have written: an unknown tag, truncated or trailing
// bytes, a non-minimal length or int, negative zero, dict keys that are
// not strings or ints or not in canonical order, nesting over MaxDepth,
// a count past the data and a payload over MaxPayload.
func Decode(p []byte) (starlark.Value, error) {
	if len(p) > MaxPayload {
		return nil, errTooLong
	}
	d := &decoder{p: p}
	v, err := d.value(0)
	if err != nil {
		return nil, err
	}
	if d.i != len(p) {
		return nil, fmt.Errorf("state has %d trailing bytes", len(p)-d.i)
	}
	v.Freeze()
	return v, nil
}

// left is how many bytes remain.
func (d *decoder) left() uint64 { return uint64(len(d.p) - d.i) } // #nosec G115 -- 0 <= i <= len(p)

// byte1 reads one byte.
func (d *decoder) byte1() (byte, error) {
	if d.i >= len(d.p) {
		return 0, errTruncated
	}
	b := d.p[d.i]
	d.i++
	return b, nil
}

// uvarint reads a minimal uvarint.
func (d *decoder) uvarint() (uint64, error) {
	x, n := binary.Uvarint(d.p[d.i:])
	switch {
	case n == 0:
		return 0, errTruncated
	case n < 0:
		return 0, errors.New("state has a bad length")
	case len(binary.AppendUvarint(nil, x)) != n:
		return 0, errors.New("state has a non-minimal length")
	}
	d.i += n
	return x, nil
}

// raw reads a length and that many bytes.
func (d *decoder) raw() ([]byte, error) {
	n, err := d.uvarint()
	if err != nil {
		return nil, err
	}
	if n > d.left() {
		return nil, errTruncated
	}
	b := d.p[d.i : d.i+int(n)] // #nosec G115 -- n <= left() <= MaxPayload, checked above
	d.i += int(n)              // #nosec G115 -- as above
	return b, nil
}

// count reads a container's count: each item takes at least min bytes,
// so a count past the data is refused before anything is allocated.
func (d *decoder) count(min uint64) (int, error) {
	n, err := d.uvarint()
	if err != nil {
		return 0, err
	}
	if n > d.left()/min {
		return 0, fmt.Errorf("state count %d is past the data", n)
	}
	return int(n), nil // #nosec G115 -- n <= left() <= MaxPayload, checked above
}

// value reads one value inside depth containers.
func (d *decoder) value(depth int) (starlark.Value, error) {
	t, err := d.byte1()
	if err != nil {
		return nil, err
	}
	switch t {
	case tagNone:
		return starlark.None, nil
	case tagFalse:
		return starlark.False, nil
	case tagTrue:
		return starlark.True, nil
	case tagInt:
		return d.integer()
	case tagStr:
		b, err := d.raw()
		return starlark.String(b), err
	case tagBytes:
		b, err := d.raw()
		return starlark.Bytes(b), err
	case tagList, tagTuple:
		return d.seq(t, depth)
	case tagDict:
		return d.dict(depth)
	}
	return nil, fmt.Errorf("state has unknown tag 0x%02x", t)
}

// integer reads an int's sign and magnitude, refusing a leading zero and
// negative zero.
func (d *decoder) integer() (starlark.Value, error) {
	sign, err := d.byte1()
	if err != nil {
		return nil, err
	}
	if sign > 1 {
		return nil, fmt.Errorf("state int has a bad sign byte %d", sign)
	}
	mag, err := d.raw()
	if err != nil {
		return nil, err
	}
	switch {
	case len(mag) > 0 && mag[0] == 0:
		return nil, errors.New("state int has a leading zero")
	case len(mag) == 0 && sign == 1:
		return nil, errors.New("state int is negative zero")
	}
	b := new(big.Int).SetBytes(mag)
	if sign == 1 {
		b.Neg(b)
	}
	return starlark.MakeBigInt(b), nil
}

// seq reads a list or tuple.
func (d *decoder) seq(t byte, depth int) (starlark.Value, error) {
	if depth >= MaxDepth {
		return nil, errTooDeep
	}
	n, err := d.count(1)
	if err != nil {
		return nil, err
	}
	items := make([]starlark.Value, n)
	for i := range items {
		if items[i], err = d.value(depth + 1); err != nil {
			return nil, err
		}
	}
	if t == tagTuple {
		return starlark.Tuple(items), nil
	}
	return starlark.NewList(items), nil
}

// dict reads a dict whose keys are strings or ints in strictly ascending
// order of their encodings.
func (d *decoder) dict(depth int) (starlark.Value, error) {
	if depth >= MaxDepth {
		return nil, errTooDeep
	}
	n, err := d.count(2)
	if err != nil {
		return nil, err
	}
	out := starlark.NewDict(n)
	var prev []byte
	for range n {
		start := d.i
		if d.i < len(d.p) && d.p[d.i] != tagStr && d.p[d.i] != tagInt {
			return nil, fmt.Errorf("state dict key has tag 0x%02x, want a string or an int", d.p[d.i])
		}
		k, err := d.value(depth + 1)
		if err != nil {
			return nil, err
		}
		key := d.p[start:d.i]
		if prev != nil && bytes.Compare(prev, key) >= 0 {
			return nil, errors.New("state dict keys are not in canonical order")
		}
		prev = key
		v, err := d.value(depth + 1)
		if err != nil {
			return nil, err
		}
		if err := out.SetKey(k, v); err != nil {
			return nil, err
		}
	}
	return out, nil
}
