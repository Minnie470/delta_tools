# delta_tools

A tiny Go package that delta-encodes sequences of `int64` values and writes them as unsigned base-128 varints.

## Usage

```go
package main

import (
	"fmt"

	"delta_tools"
)

func main() {
	values := []int64{100, 101, 102, 50, 51}

	encoded := delta_tools.Encode(values)
	fmt.Println(len(encoded)) // 5

	decoded, err := delta_tools.Decode(encoded)
	if err != nil {
		panic(err)
	}
	fmt.Println(decoded) // [100 101 102 50 51]
}
```

## Why this exists

When you store or ship long runs of integers that change slowly — timestamps, offsets, sorted IDs — writing each value in full wastes space. Delta encoding turns the sequence into differences, and varints make small differences cheap. The trade-off is that random access is gone: you must decode from the start of a stream to reach any value, and a corrupt byte near the front can desynchronise everything after it. For append-only streams and snapshotting this is almost always the right trade.

## API

- `Encode(values []int64) []byte` — delta-encode a slice, returning the varint bytes.
- `EncodeInto(dst []byte, values []int64) []byte` — the same, but appends to an existing buffer.
- `Decode(data []byte) ([]int64, error)` — reverse `Encode`. Returns `nil, nil` for empty input.
- `DecodeFrom(r io.Reader) ([]int64, error)` — read all of `r`, then `Decode` it.

The first value is encoded against zero, so `Encode([]int64{7})` is just the varint for `7`. Differences are zigzag-encoded, so descending runs stay compact too.

## Errors

`Decode` and `DecodeFrom` can return:

- `ErrTruncated` — the input ends in the middle of a varint.
- `ErrVarintTooLong` — a varint uses more than 10 bytes.
- `ErrOverflow` — a reconstructed value would not fit in an `int64`.

## The awkward edge

`Encode` and `Decode` are not symmetric about overflow. `Encode` will happily accept any `[]int64`, because the difference between two `int64` values also fits in an `int64` (the subtraction is well-defined on the two's-complement representation). But `Decode` reconstructs values by adding deltas to a running total, and a crafted stream can push that total past `math.MaxInt64` or below `math.MinInt64`. Rather than wrap silently, `Decode` returns `ErrOverflow`. If you feed it untrusted bytes, check for that error.
