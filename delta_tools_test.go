package delta_tools

import (
	"bytes"
	"errors"
	"math"
	"reflect"
	"testing"
)

func TestEncodeDecodeEmpty(t *testing.T) {
	enc := Encode(nil)
	if len(enc) != 0 {
		t.Fatalf("Encode(nil) = %v, want empty", enc)
	}
	got, err := Decode(enc)
	if err != nil {
		t.Fatalf("Decode(empty) error = %v", err)
	}
	if len(got) != 0 {
		t.Fatalf("Decode(empty) = %v, want empty", got)
	}
}

func TestEncodeDecodeSingle(t *testing.T) {
	for _, v := range []int64{0, 1, -1, 127, 128, 300, -300, math.MaxInt64, math.MinInt64} {
		enc := Encode([]int64{v})
		got, err := Decode(enc)
		if err != nil {
			t.Fatalf("Decode(Encode([%d])) error = %v", v, err)
		}
		if !reflect.DeepEqual(got, []int64{v}) {
			t.Fatalf("roundtrip %d = %v", v, got)
		}
	}
}

func TestEncodeDecodeSequence(t *testing.T) {
	values := []int64{0, 1, 2, 3, 10, 9, 8, 1000, -1000, 0, math.MaxInt64 - 1, math.MaxInt64}
	enc := Encode(values)
	got, err := Decode(enc)
	if err != nil {
		t.Fatalf("Decode error = %v", err)
	}
	if !reflect.DeepEqual(got, values) {
		t.Fatalf("roundtrip = %v, want %v", got, values)
	}
}

func TestEncodeIsCompactForSmallDeltas(t *testing.T) {
	// A run of 100 consecutive integers should encode to roughly one byte
	// per value once the first delta is paid for.
	values := make([]int64, 100)
	for i := range values {
		values[i] = int64(i)
	}
	enc := Encode(values)
	if len(enc) > 110 {
		t.Fatalf("Encode of 100 consecutive ints = %d bytes, want <= 110", len(enc))
	}
}

func TestEncodeIntoAppends(t *testing.T) {
	prefix := []byte{0xAA, 0xBB}
	got := EncodeInto(append([]byte(nil), prefix...), []int64{5, 6})
	if len(got) < 2 || got[0] != 0xAA || got[1] != 0xBB {
		t.Fatalf("EncodeInto did not preserve prefix: %v", got)
	}
	decoded, err := Decode(got[2:])
	if err != nil {
		t.Fatalf("Decode error = %v", err)
	}
	if !reflect.DeepEqual(decoded, []int64{5, 6}) {
		t.Fatalf("decoded = %v", decoded)
	}
}

func TestDecodeTruncated(t *testing.T) {
	// 0x80 sets the continuation bit but no following byte is present.
	_, err := Decode([]byte{0x80})
	if !errors.Is(err, ErrTruncated) {
		t.Fatalf("Decode(truncated) error = %v, want ErrTruncated", err)
	}
}

func TestDecodeVarintTooLong(t *testing.T) {
	// Eleven bytes all with the continuation bit set cannot be a valid
	// 64-bit varint.
	data := bytes.Repeat([]byte{0x80}, 11)
	_, err := Decode(data)
	if !errors.Is(err, ErrVarintTooLong) {
		t.Fatalf("Decode(overlong) error = %v, want ErrVarintTooLong", err)
	}
}

func TestDecodeOverflow(t *testing.T) {
	// Encode a delta that pushes past MaxInt64 on decode. The varint for
	// MaxInt64 as a positive zigzag delta, followed by a second delta of 1,
	// forces the overflow check on the second value.
	enc := Encode([]int64{math.MaxInt64})
	enc = appendUvarint(enc, zigzag(1))
	_, err := Decode(enc)
	if !errors.Is(err, ErrOverflow) {
		t.Fatalf("Decode(overflow) error = %v, want ErrOverflow", err)
	}
}

func TestDecodeFromReader(t *testing.T) {
	values := []int64{7, 7, 7, -7}
	enc := Encode(values)
	got, err := DecodeFrom(bytes.NewReader(enc))
	if err != nil {
		t.Fatalf("DecodeFrom error = %v", err)
	}
	if !reflect.DeepEqual(got, values) {
		t.Fatalf("DecodeFrom = %v, want %v", got, values)
	}
}

func TestZigzagRoundtrip(t *testing.T) {
	for _, v := range []int64{0, 1, -1, 2, -2, math.MaxInt64, math.MinInt64} {
		if got := unzigzag(zigzag(v)); got != v {
			t.Fatalf("unzigzag(zigzag(%d)) = %d", v, got)
		}
	}
}
