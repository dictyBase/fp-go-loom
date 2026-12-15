package rowq

import (
	"cmp"
	"slices"

	A "github.com/IBM/fp-go/v2/array"
	F "github.com/IBM/fp-go/v2/function"
	L "github.com/IBM/fp-go/v2/optics/lens"
	O "github.com/IBM/fp-go/v2/option"
	ORD "github.com/IBM/fp-go/v2/ord"
	P "github.com/IBM/fp-go/v2/predicate"
	R "github.com/IBM/fp-go/v2/record"

	predarrays "github.com/dictyBase/fp-go-loom/predicate/array"
)

// Asc compares projected keys in increasing order.
func Asc[T any, K cmp.Ordered](key func(T) K) ORD.Ord[T] {
	return F.Pipe2(
		cmp.Compare[K],
		ORD.FromCompare[K],
		ORD.ContraMap(key),
	)
}

// Desc compares projected keys in decreasing order.
func Desc[T any, K cmp.Ordered](key func(T) K) ORD.Ord[T] {
	return F.Pipe2(key, Asc[T, K], ORD.Reverse[T])
}

// OrderBy returns a stable shallow copy. Earlier orderings win.
// fp-go's sort shares singleton slices, so copy short inputs too.
func OrderBy[T any](keys ...ORD.Ord[T]) func([]T) []T {
	return F.Pipe1(
		predarrays.MinLen[T](2),
		P.Fold(slices.Clone[[]T], A.SortBy(keys)),
	)
}

// Frequency pairs a distinct column value with its occurrence count.
type Frequency[K comparable] struct {
	Value K
	Count int
}

func (f Frequency[K]) value() K { return f.Value }

func (f Frequency[K]) count() int { return f.Count }

func (f Frequency[K]) withValue(
	v K,
) Frequency[K] {
	f.Value = v
	return f
}

func (f Frequency[K]) withCount(
	n int,
) Frequency[K] {
	f.Count = n
	return f
}

func lookupCount[K comparable](
	counts R.Record[K, int],
	key K,
) int {
	return F.Pipe2(
		counts,
		R.Lookup[int](key),
		O.GetOrElse(F.Constant(1)),
	)
}

// Non-reflexive keys such as NaN never match a map lookup.
// Each occurrence is a distinct group of one.
func frequency[K comparable](
	counts R.Record[K, int],
	key K,
) Frequency[K] {
	n := lookupCount(counts, key)
	return F.Pipe2(
		Frequency[K]{},
		L.MakeLens(Frequency[K].value, Frequency[K].withValue).
			Set(key),
		L.MakeLens(Frequency[K].count, Frequency[K].withCount).
			Set(n),
	)
}

func rankWithCounts[K comparable](
	keys []K,
	counts R.Record[K, int],
) []Frequency[K] {
	return F.Pipe3(
		keys,
		A.StrictUniq[K],
		A.Map(F.Bind1st(frequency[K], counts)),
		A.Sort(Desc(Frequency[K].count)),
	)
}

// rank counts each projected key and preserves first appearance on ties.
func rank[K comparable](keys []K) []Frequency[K] {
	return F.Pipe2(
		keys,
		CountBy(F.Identity[K]),
		F.Bind1st(rankWithCounts[K], keys),
	)
}

// Frequencies ranks distinct keys by decreasing count, breaking
// ties by first appearance. The selector runs once per input row.
func Frequencies[T any, K comparable](
	key func(T) K,
) func([]T) []Frequency[K] {
	return F.Flow2(A.Map(key), rank[K])
}
