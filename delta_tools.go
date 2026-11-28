// Package delta_tools encodes and decodes sequences of integers using
// delta encoding with varint output.
//
// The package deliberately keeps the wire format simple: every value is
// encoded as the difference from the previous value (the first value is
// encoded against zero), and each difference is written as an unsigned
// base-128 varint. This makes long runs of slowly changing integers cheap
// while staying trivially streamable and self-delimiting.
package delta_tools

import (
	"errors"
	"io"
	"math"
)

// ErrOverflow is returned when a decoded delta cannot be represented as an
// int64. The encoder never produces such a stream, but a corrupt or hostile
// input can, and silently wrapping would hide the corruption.
var ErrOverflow = errors.New("delta_tools: decoded value overflows int64")

// ErrTruncated is returned when the input ends in the middle of a varint.
var ErrTruncated = errors.New("delta_tools: truncated varint")

// ErrVarintTooLong is returned when a varint has more than 10 bytes, which
// cannot encode a 64-bit value. This bounds the work done on malformed input.
var ErrVarintTooLong = errors.New("delta_tools: varint too long")

// zigzag maps a signed int64 onto a non-negative uint64 so that small
// magnitudes of either sign stay small. The standard scheme is
// (n << 1) ^ (n >> 63), computed on the unsigned representation to avoid
// undefined behaviour on the left shift of a negative number.
func zigzag(n int64) uint64 {
	u := uint64(n)
	return (u << 1) ^ uint64(n>>63)
}

// unzigzag is the inverse of zigzag.
func unzigzag(u uint64) int64 {
	return int64(u>>1) ^ -int64(u&1)
}

// appendUvarint appends the base-128 varint encoding of u to buf and returns
// the extended slice. It is a small local copy rather than a call to
// encoding/binary so that the encoder can reuse a caller-provided buffer
// without an extra interface indirection in the hot path.
func appendUvarint(buf []byte, u uint64) []byte {
	for u >= 0x80 {
		buf = append(buf, byte(u)|0x80)
		u >>= 7
	}
	return append(buf, byte(u))
}

// readUvarint reads one base-128 varint from data starting at offset and
// returns the value and the number of bytes consumed. It reports the same
// error classes as the decoder so callers can distinguish truncation from
// overflow without inspecting the bytes themselves.
func readUvarint(data []byte, offset int) (uint64, int, error) {
	var u uint64
	var shift uint
	for i := offset; i < len(data); i++ {
		b := data[i]
		if shift >= 64 {
			return 0, 0, ErrVarintTooLong
		}
		u |= uint64(b&0x7f) << shift
		if b < 0x80 {
			return u, i - offset + 1, nil
		}
		shift += 7
	}
	return 0, 0, ErrTruncated
}

// Encode delta-encodes values and returns the varint-encoded bytes.
//
// The first value is delta-encoded against zero, so encoding a single value
// yields exactly the varint of that value. Each subsequent value is encoded
// as the zigzag of the signed difference from its predecessor. Because the
// difference is signed, both ascending and descending runs compress well.
//
// Encode never mutates values and the returned slice is freshly allocated.
func Encode(values []int64) []byte {
	buf := make([]byte, 0, len(values)+8)
	var prev int64
	for i, v := range values {
		var delta int64
		if i == 0 {
			delta = v
		} else {
			delta = v - prev
		}
		buf = appendUvarint(buf, zigzag(delta))
		prev = v
	}
	return buf
}

// Decode reverses Encode, returning the decoded sequence.
//
// Decode returns ErrTruncated if data ends mid-varint, ErrVarintTooLong if a
// varint exceeds 10 bytes, and ErrOverflow if the reconstructed value does
// not fit in an int64. An empty input decodes to a nil slice and no error.
func Decode(data []byte) ([]int64, error) {
	var out []int64
	offset := 0
	var prev int64
	for offset < len(data) {
		u, n, err := readUvarint(data, offset)
		if err != nil {
			return nil, err
		}
		offset += n
		delta := unzigzag(u)
		var v int64
		if len(out) == 0 {
			v = delta
		} else {
			// Detect overflow before it happens: if delta is positive and
			// prev is close to MaxInt64, prev+delta wraps. Checking with
			// subtraction avoids relying on wrapping arithmetic.
			if delta > 0 && prev > math.MaxInt64-delta {
				return nil, ErrOverflow
			}
			if delta < 0 && prev < math.MinInt64-delta {
				return nil, ErrOverflow
			}
			v = prev + delta
		}
		out = append(out, v)
		prev = v
	}
	return out, nil
}

// EncodeInto appends the delta-encoded form of values to dst and returns the
// extended slice. It exists so callers can amortise allocations across many
// independent sequences without giving up the simple Encode entry point.
func EncodeInto(dst []byte, values []int64) []byte {
	var prev int64
	for i, v := range values {
		var delta int64
		if i == 0 {
			delta = v
		} else {
			delta = v - prev
		}
		dst = appendUvarint(dst, zigzag(delta))
		prev = v
	}
	return dst
}

// DecodeFrom reads a delta-encoded sequence from r until EOF and returns the
// decoded values. It is the streaming counterpart to Encode and is useful
// when the encoded bytes arrive in pieces rather than as one slice.
//
// DecodeFrom reads all of r into memory before decoding; it does not attempt
// to decode incrementally, because the varint framing makes partial decoding
// no more useful than reading the whole stream first for the sizes this
// package targets.
func DecodeFrom(r io.Reader) ([]int64, error) {
	data, err := io.ReadAll(r)
	if err != nil {
		return nil, err
	}
	return Decode(data)
}
