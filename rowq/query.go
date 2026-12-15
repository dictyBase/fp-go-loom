// Package rowq provides data-last queries over typed slices.
// A column is a function from a row to its value. Queries compose
// with fp-go's Pipe and Flow and can be reused on other slices.
// Results are shallow copies. Group keys use Go map equality.
//
// ReadCSV defers opening the file and decoding its rows until
// the returned IOEither runs.
package rowq

import (
	"slices"

	A "github.com/IBM/fp-go/v2/array"
	F "github.com/IBM/fp-go/v2/function"
	MG "github.com/IBM/fp-go/v2/magma"
	N "github.com/IBM/fp-go/v2/number"
	PR "github.com/IBM/fp-go/v2/pair"
	R "github.com/IBM/fp-go/v2/record"
)

// DistinctBy keeps the first whole row for each key in input order.
func DistinctBy[T any, K comparable](
	key func(T) K,
) func([]T) []T {
	return A.Uniq(key)
}

// Take copies at most n rows. A nonpositive limit yields nil.
func Take[T any](n int) func([]T) []T {
	return F.Flow2(
		A.Slice[T](0, max(n, 0)),
		slices.Clone[[]T],
	)
}

// GroupBy keeps every row, preserving order within each group.
func GroupBy[T any, K comparable](
	key func(T) K,
) func([]T) R.Record[K, []T] {
	return CollectBy(key, F.Identity[T])
}

func dup[T any](x T) PR.Pair[T, T] {
	return PR.MakePair(x, x)
}

// CollectBy groups projections in input order, including duplicates.
func CollectBy[T any, K comparable, V any](
	key func(T) K,
	value func(T) V,
) func([]T) R.Record[K, []V] {
	return F.Pipe2(
		F.Flow2(
			dup[T],
			PR.BiMap(key, F.Flow2(value, A.Of[V])),
		),
		R.FromArrayMap[T, K](MG.MakeMagma(addValue[V])),
		F.Bind1st(A.Match[T, R.Record[K, []V]], R.Empty[K, []V]),
	)
}

// addValue combines an owned group with the next singleton.
// Append can reuse the group's storage without touching the input.
func addValue[V any](group, next []V) []V {
	return A.Append(group, next[0])
}

// CountBy counts rows per key without retaining grouped rows.
func CountBy[T any, K comparable](
	key func(T) K,
) func([]T) R.Record[K, int] {
	return F.Pipe2(
		F.Flow2(key, PR.FromTail[K](1)),
		R.FromArrayMap[T, K](N.MonoidSum[int]()),
		F.Bind1st(A.Match[T, R.Record[K, int]], R.Empty[K, int]),
	)
}

// FoldBy initializes a fresh accumulator per key and reduces
// each group in encounter order. The order of keys is unspecified.
func FoldBy[T any, K comparable, B any](
	key func(T) K,
	initial func() B,
	step func(B, T) B,
) func([]T) R.Record[K, B] {
	return F.Flow2(
		GroupBy(key),
		R.Map[K](
			F.Bind1st(
				reduceGroup[T, B],
				PR.MakePair(initial, step),
			),
		),
	)
}

// reduceGroup obtains a separate seed for every nonempty group.
func reduceGroup[T, B any](
	spec PR.Pair[func() B, func(B, T) B],
	rows []T,
) B {
	seed := PR.Head(spec)
	step := PR.Tail(spec)
	acc := seed()
	return A.MonadReduce(rows, step, acc)
}
