package rowq

import (
	A "github.com/IBM/fp-go/v2/array"
	F "github.com/IBM/fp-go/v2/function"
	L "github.com/IBM/fp-go/v2/optics/lens"
	O "github.com/IBM/fp-go/v2/option"
	R "github.com/IBM/fp-go/v2/record"
)

// Joined holds one matching pair. LeftJoin represents the right
// row with an Option to distinguish absence from a zero value.
type Joined[X, Y any] struct {
	Left  X
	Right Y
}

func (p Joined[X, Y]) left() X { return p.Left }

func (p Joined[X, Y]) right() Y { return p.Right }

func (p Joined[X, Y]) withLeft(
	x X,
) Joined[X, Y] {
	p.Left = x
	return p
}

func (p Joined[X, Y]) withRight(
	y Y,
) Joined[X, Y] {
	p.Right = y
	return p
}

// joinRows preserves both source rows in the result.
func joinRows[X, Y any](x X, y Y) Joined[X, Y] {
	return F.Pipe2(
		Joined[X, Y]{},
		L.MakeLens(Joined[X, Y].left, Joined[X, Y].withLeft).
			Set(x),
		L.MakeLens(Joined[X, Y].right, Joined[X, Y].withRight).
			Set(y),
	)
}

// matches returns an empty slice for an absent key.
func matches[K comparable, Y any](
	index R.Record[K, []Y],
	key K,
) []Y {
	return index[key]
}

// expand pairs one left row with every matching right row.
func expand[X, Y any](lookup func(X) []Y, x X) []Joined[X, Y] {
	return F.Pipe2(
		x,
		lookup,
		A.Map(F.Bind1st(joinRows[X, Y], x)),
	)
}

func indexRight[Y any, K comparable](
	right []Y,
	rightKey func(Y) K,
) R.Record[K, []Y] {
	return F.Pipe1(right, GroupBy(rightKey))
}

// InnerJoin indexes right once, keeping every matching pair in
// left order, then right order. Rebuild it when right changes.
func InnerJoin[X, Y any, K comparable](
	right []Y,
	leftKey func(X) K,
	rightKey func(Y) K,
) func([]X) []Joined[X, Y] {
	idx := indexRight(right, rightKey)
	return F.Pipe2(
		F.Flow2(leftKey, F.Bind1st(matches[K, Y], idx)),
		F.Curry2(expand[X, Y]),
		A.Chain[X, Joined[X, Y]],
	)
}

// LeftJoin follows InnerJoin's order and indexing rules. Each
// unmatched left row contributes one pair with a missing right row.
func LeftJoin[X, Y any, K comparable](
	right []Y,
	leftKey func(X) K,
	rightKey func(Y) K,
) func([]X) []Joined[X, O.Option[Y]] {
	idx := indexRight(right, rightKey)
	return F.Pipe2(
		F.Flow3(
			leftKey,
			F.Bind1st(matches[K, Y], idx),
			A.Match(
				F.Constant(A.Of(O.None[Y]())),
				A.Map(O.Some[Y]),
			),
		),
		F.Curry2(expand[X, O.Option[Y]]),
		A.Chain[X, Joined[X, O.Option[Y]]],
	)
}
