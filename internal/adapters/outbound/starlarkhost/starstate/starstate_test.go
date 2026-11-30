// SPDX-License-Identifier: GPL-3.0-only
// Copyright (C) 2026 Arthur Rodrigues Xavier da Silva

package starstate

import (
	"bytes"
	"encoding/binary"
	"encoding/hex"
	"math/big"
	"strings"
	"testing"

	"go.starlark.net/starlark"
)

// goldenHex is goldenTree's payload, derived by hand from the format:
// list(12) None True False 0 -1 2**70 "a" b"\x00" [1, "x"] (2,)
// {"a": [None], "b": 1} {2: "x", "k": ()}.
const goldenHex = "060c" + "00" + "02" + "01" +
	"030000" + // 0: sign 0, no magnitude
	"03010101" + // -1: sign 1, one byte, 0x01
	"030009" + "40" + "0000000000000000" + // 2**70: nine big-endian bytes
	"040161" + // "a"
	"050100" + // b"\x00"
	"0602" + "030001" + "01" + "040178" + // [1, "x"]
	"0701" + "03000102" + // (2,)
	"0802" + "040161" + "060100" + "040162" + "03000101" + // {"a": [None], "b": 1}
	"0802" + "03000102" + "040178" + "04016b" + "0700" // {2: "x", "k": ()}: the int key's tag sorts first

// goldenTree is the fixed value C1 pins.
func goldenTree() starlark.Value {
	d1 := starlark.NewDict(2)
	_ = d1.SetKey(starlark.String("b"), starlark.MakeInt(1))
	_ = d1.SetKey(starlark.String("a"), starlark.NewList([]starlark.Value{starlark.None}))
	d2 := starlark.NewDict(2)
	_ = d2.SetKey(starlark.MakeInt(2), starlark.String("x"))
	_ = d2.SetKey(starlark.String("k"), starlark.Tuple{})
	return starlark.NewList([]starlark.Value{
		starlark.None, starlark.True, starlark.False, starlark.MakeInt(0), starlark.MakeInt(-1),
		starlark.MakeBigInt(new(big.Int).Lsh(big.NewInt(1), 70)), starlark.String("a"), starlark.Bytes("\x00"),
		starlark.NewList([]starlark.Value{starlark.MakeInt(1), starlark.String("x")}),
		starlark.Tuple{starlark.MakeInt(2)}, d1, d2,
	})
}

func mustHex(t testing.TB, s string) []byte {
	t.Helper()
	b, err := hex.DecodeString(s)
	if err != nil {
		t.Fatal(err)
	}
	return b
}

// TestEncodeGolden (C1): the fixed tree encodes to the pinned bytes, and
// decoding then re-encoding gives the same bytes.
func TestEncodeGolden(t *testing.T) {
	t.Parallel()
	got, err := Encode(goldenTree())
	if err != nil {
		t.Fatal(err)
	}
	if want := mustHex(t, goldenHex); !bytes.Equal(got, want) {
		t.Fatalf("Encode = %x,\nwant     %x", got, want)
	}
	v, err := Decode(got)
	if err != nil {
		t.Fatal(err)
	}
	again, err := Encode(v)
	if err != nil || !bytes.Equal(again, got) {
		t.Errorf("re-encode = %x, %v; want %x", again, err, got)
	}
	if eq, err := starlark.Equal(v, goldenTree()); err != nil || !eq {
		t.Errorf("Decode = %s, want %s", v, goldenTree())
	}
}

// TestDictOrderCanonical (C2): the same items inserted in any order give
// the same bytes, and the decoded dict iterates in canonical order.
func TestDictOrderCanonical(t *testing.T) {
	t.Parallel()
	items := []starlark.Tuple{
		{starlark.String("zeta"), starlark.MakeInt(1)},
		{starlark.MakeInt(-5), starlark.String("neg")},
		{starlark.String("a"), starlark.None},
		{starlark.MakeInt(300), starlark.True},
		{starlark.String("ab"), starlark.Tuple{}},
	}
	orders := [][]int{{0, 1, 2, 3, 4}, {4, 3, 2, 1, 0}, {2, 0, 4, 1, 3}}
	var first []byte
	for _, o := range orders {
		d := starlark.NewDict(len(items))
		for _, i := range o {
			_ = d.SetKey(items[i][0], items[i][1])
		}
		b, err := Encode(d)
		if err != nil {
			t.Fatal(err)
		}
		if first == nil {
			first = b
		} else if !bytes.Equal(b, first) {
			t.Errorf("order %v = %x, want %x", o, b, first)
		}
	}
	v, err := Decode(first)
	if err != nil {
		t.Fatal(err)
	}
	// By the keys' encoded bytes: ints (tag 0x03) before strings (0x04);
	// here ints by sign byte, strings by their one-byte length.
	want := []string{"300", "-5", `"a"`, `"ab"`, `"zeta"`}
	var got []string
	for _, k := range v.(*starlark.Dict).Keys() {
		got = append(got, k.String())
	}
	if strings.Join(got, " ") != strings.Join(want, " ") {
		t.Errorf("keys = %v, want %v", got, want)
	}
}

// nested is depth lists, one inside the other, around None.
func nested(depth int) starlark.Value {
	var v starlark.Value = starlark.None
	for range depth {
		v = starlark.NewList([]starlark.Value{v})
	}
	return v
}

// TestEncodeRejects (C3): every value Encode refuses, with the error
// naming the type or the limit.
func TestEncodeRejects(t *testing.T) {
	t.Parallel()
	self := starlark.NewList(nil)
	_ = self.Append(self)
	shared := starlark.NewList([]starlark.Value{starlark.String(strings.Repeat("x", 1000))})
	for range 20 {
		shared = starlark.NewList([]starlark.Value{shared, shared})
	}
	badKey := starlark.NewDict(1)
	_ = badKey.SetKey(starlark.Tuple{}, starlark.None)
	boolKey := starlark.NewDict(1)
	_ = boolKey.SetKey(starlark.True, starlark.None)
	floatIn := starlark.NewDict(1)
	_ = floatIn.SetKey(starlark.String("f"), starlark.Float(1.5))
	set := starlark.NewSet(0)
	rows := []struct {
		name string
		v    starlark.Value
		want string
	}{
		{"nil", nil, "cannot save a nil value"},
		{"float", starlark.Float(0.5), "cannot save a float"},
		{"set", set, "cannot save a set"},
		{"builtin", starlark.NewBuiltin("f", nil), "cannot save a builtin_function_or_method"},
		{"float in a dict", floatIn, "cannot save a float"},
		{"tuple key", badKey, "a dict key must be a string or an int, got tuple"},
		{"bool key", boolKey, "a dict key must be a string or an int, got bool"},
		{"self-referential list", self, "nests deeper than 32"},
		{"too deep", nested(MaxDepth + 1), "nests deeper than 32"},
		{"shared references", shared, "longer than 65536 bytes"},
		{"long string", starlark.String(strings.Repeat("x", MaxPayload)), "longer than 65536 bytes"},
		{"long bytes", starlark.Bytes(strings.Repeat("x", MaxPayload)), "longer than 65536 bytes"},
		{"long key", longKeyDict(), "longer than 65536 bytes"},
		{"many items", starlark.NewList(manyNones(MaxPayload)), "longer than 65536 bytes"},
	}
	for _, r := range rows {
		if _, err := Encode(r.v); err == nil || !strings.Contains(err.Error(), r.want) {
			t.Errorf("%s: Encode error %v, want %q", r.name, err, r.want)
		}
	}
	if _, err := Encode(nested(MaxDepth)); err != nil {
		t.Errorf("MaxDepth nesting: %v", err)
	}
	// A string of MaxPayload-4 bytes is exactly MaxPayload encoded (tag,
	// three-byte length, bytes); one byte more is over.
	full, err := Encode(starlark.String(strings.Repeat("x", MaxPayload-4)))
	if err != nil || len(full) != MaxPayload {
		t.Fatalf("a MaxPayload state: %d bytes, %v", len(full), err)
	}
	if _, err := Decode(full); err != nil {
		t.Errorf("Decode of a MaxPayload state: %v", err)
	}
	if _, err := Encode(starlark.String(strings.Repeat("x", MaxPayload-3))); err == nil {
		t.Error("a state one byte over MaxPayload encodes")
	}
}

func longKeyDict() starlark.Value {
	d := starlark.NewDict(1)
	_ = d.SetKey(starlark.String(strings.Repeat("k", MaxPayload)), starlark.None)
	return d
}

func manyNones(n int) []starlark.Value {
	vs := make([]starlark.Value, n)
	for i := range vs {
		vs[i] = starlark.None
	}
	return vs
}

// TestDecodeRejects (C3): every input Decode refuses, with the error
// naming the reason.
func TestDecodeRejects(t *testing.T) {
	t.Parallel()
	deep := bytes.Repeat([]byte{0x06, 0x01}, MaxDepth+1)
	deep = append(deep, 0x00)
	rows := []struct {
		name, hex string
		raw       []byte
		want      string
	}{
		{name: "empty", hex: "", want: "truncated"},
		{name: "unknown tag", hex: "09", want: "unknown tag 0x09"},
		{name: "trailing bytes", hex: "0000", want: "trailing"},
		{name: "truncated int", hex: "0300", want: "truncated"},
		{name: "truncated string", hex: "0405616263", want: "truncated"},
		{name: "truncated list", hex: "060103", want: "truncated"},
		{name: "bad sign", hex: "030201", want: "sign"},
		{name: "negative zero", hex: "030100", want: "negative zero"},
		{name: "leading zero", hex: "0300020001", want: "leading zero"},
		{name: "non-minimal uvarint", hex: "04810061", want: "non-minimal"},
		{name: "overflowing uvarint", hex: "04" + strings.Repeat("ff", 10) + "01", want: "bad length"},
		{name: "count past the data", hex: "06ff7f00", want: "count"},
		{name: "huge count", hex: "08ffffffffffffffff7f", want: "count"},
		{name: "unsorted keys", hex: "08020401620004016100", want: "not in canonical order"},
		{name: "duplicate keys", hex: "08020401610004016100", want: "not in canonical order"},
		{name: "list key", hex: "0801060000", want: "dict key"},
		{name: "none key", hex: "08010000", want: "dict key"},
		{name: "too deep", raw: deep, want: "nests deeper than 32"},
		{name: "over MaxPayload", raw: append([]byte{0x05, 0x81, 0x80, 0x04}, make([]byte, MaxPayload+1)...), want: "longer than 65536 bytes"},
	}
	for _, r := range rows {
		in := r.raw
		if in == nil {
			in = mustHex(t, r.hex)
		}
		if v, err := Decode(in); err == nil || !strings.Contains(err.Error(), r.want) {
			t.Errorf("%s: Decode(%x) = %v, %v; want an error with %q", r.name, in, v, err, r.want)
		}
	}
	if _, err := Decode(deep[2:]); err != nil {
		t.Errorf("MaxDepth nesting: %v", err)
	}
}

// Decoded values are frozen: a list, a dict and a nested list refuse a
// mutation.
func TestDecodeFrozen(t *testing.T) {
	t.Parallel()
	v, err := Decode(mustHex(t, goldenHex))
	if err != nil {
		t.Fatal(err)
	}
	l := v.(*starlark.List)
	if err := l.Append(starlark.None); err == nil {
		t.Error("the decoded list is not frozen")
	}
	if err := l.Index(8).(*starlark.List).Append(starlark.None); err == nil {
		t.Error("the nested list is not frozen")
	}
	if err := l.Index(10).(*starlark.Dict).SetKey(starlark.String("z"), starlark.None); err == nil {
		t.Error("the decoded dict is not frozen")
	}
}

// Ints round-trip across the small and big range, both signs.
func TestIntRoundTrip(t *testing.T) {
	t.Parallel()
	huge := new(big.Int).Lsh(big.NewInt(1), 200)
	for _, v := range []starlark.Value{
		starlark.MakeInt(0), starlark.MakeInt(1), starlark.MakeInt(-1), starlark.MakeInt(255), starlark.MakeInt(256),
		starlark.MakeInt64(1<<62 - 1), starlark.MakeInt64(-1 << 63), starlark.MakeBigInt(huge),
		starlark.MakeBigInt(new(big.Int).Neg(huge)),
	} {
		b, err := Encode(v)
		if err != nil {
			t.Fatal(err)
		}
		back, err := Decode(b)
		if err != nil {
			t.Fatalf("%s: %v", v, err)
		}
		if eq, _ := starlark.Equal(back, v); !eq {
			t.Errorf("%s round-trips to %s", v, back)
		}
	}
}

// TestSealOpen (C5): the header round-trips and Open refuses every bad
// header.
func TestSealOpen(t *testing.T) {
	t.Parallel()
	payload := mustHex(t, goldenHex)
	blob := Seal(7, payload)
	if len(blob) != HeaderLen+len(payload) || string(blob[:4]) != Magic {
		t.Fatalf("Seal = %x", blob)
	}
	if got := hex.EncodeToString(blob[:HeaderLen]); got != "52575353"+"01000000"+"07000000"+hex.EncodeToString(binary.LittleEndian.AppendUint32(nil, uint32(len(payload)))) {
		t.Errorf("header = %s", got)
	}
	ver, p, err := Open(blob)
	if err != nil || ver != 7 || !bytes.Equal(p, payload) {
		t.Fatalf("Open = %d, %x, %v", ver, p, err)
	}
	if empty := Seal(1, nil); len(empty) != HeaderLen {
		t.Errorf("Seal(1, nil) = %x", empty)
	}
	header := func(magic string, format, version, length uint32) []byte {
		b := []byte(magic)
		b = binary.LittleEndian.AppendUint32(b, format)
		b = binary.LittleEndian.AppendUint32(b, version)
		return binary.LittleEndian.AppendUint32(b, length)
	}
	rows := []struct {
		name string
		blob []byte
		want string
	}{
		{"short", []byte("RWS"), "shorter than the 16-byte header"},
		{"bad magic", append(header("RWSX", 1, 1, 1), 0), "bad magic"},
		{"format 2", append(header(Magic, 2, 1, 1), 0), "format 2"},
		{"format 0", append(header(Magic, 0, 1, 1), 0), "format 0"},
		{"version 0", append(header(Magic, 1, 0, 1), 0), "version 0"},
		{"version too big", append(header(Magic, 1, MaxVersion+1, 1), 0), "version 2147483648"},
		{"length short", append(header(Magic, 1, 1, 2), 0), "length 2"},
		{"length long", append(header(Magic, 1, 1, 0), 0), "length 0"},
		{"payload too big", append(header(Magic, 1, 1, MaxPayload+1), make([]byte, MaxPayload+1)...), "longer than 65536 bytes"},
	}
	for _, r := range rows {
		if _, _, err := Open(r.blob); err == nil || !strings.Contains(err.Error(), r.want) {
			t.Errorf("%s: Open error %v, want %q", r.name, err, r.want)
		}
	}
	if _, _, err := Open(Seal(MaxVersion, nil)); err != nil {
		t.Errorf("MaxVersion: %v", err)
	}
	if _, p, err := Open(Seal(1, make([]byte, MaxPayload))); err != nil || len(p) != MaxPayload {
		t.Errorf("a MaxPayload blob: %d bytes, %v", len(p), err)
	}
}

// FuzzDecode (C4): Decode never panics, and every input it accepts
// re-encodes to the same bytes.
func FuzzDecode(f *testing.F) {
	f.Add(mustHex(f, goldenHex))
	for _, s := range []string{"00", "01", "02", "030000", "03010101", "0400", "0500", "0600", "0700", "0800",
		"08020401610004016200", "08020300010204017804016b0700", "0601060100", "04810061", "030100"} {
		f.Add(mustHex(f, s))
	}
	f.Fuzz(func(t *testing.T, in []byte) {
		v, err := Decode(in)
		if err != nil {
			return
		}
		out, err := Encode(v)
		if err != nil {
			t.Fatalf("Decode(%x) = %s, but Encode fails: %v", in, v, err)
		}
		if !bytes.Equal(out, in) {
			t.Fatalf("Decode(%x) re-encodes to %x", in, out)
		}
	})
}
