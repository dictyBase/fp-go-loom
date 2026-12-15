package rowq_test

import (
	"testing"

	A "github.com/IBM/fp-go/v2/array"
	E "github.com/IBM/fp-go/v2/either"
	F "github.com/IBM/fp-go/v2/function"
	IOE "github.com/IBM/fp-go/v2/ioeither"
	N "github.com/IBM/fp-go/v2/number"
	O "github.com/IBM/fp-go/v2/option"
	PR "github.com/IBM/fp-go/v2/pair"
	R "github.com/IBM/fp-go/v2/record"
	S "github.com/IBM/fp-go/v2/string"
	"github.com/stretchr/testify/require"

	ioeutils "github.com/dictyBase/fp-go-loom/ioeitherutils"
	Q "github.com/dictyBase/fp-go-loom/rowq"
)

const (
	sadA = "sadA"
	acaA = "acaA"
	carA = "carA"
)

func TestEmptyInput(t *testing.T) {
	t.Parallel()
	require.Equal(
		t,
		R.Empty[string, int](),
		F.Pipe1(
			A.Empty[string](),
			Q.CountBy(F.Identity[string]),
		),
	)
	require.Equal(
		t,
		R.Empty[int, []string](),
		F.Pipe1(A.Empty[string](), Q.GroupBy(S.Size)),
	)
}

func TestGroupBy(t *testing.T) {
	t.Parallel()
	require.Equal(
		t,
		E.Of[error](
			map[string]int{sadA: 2, acaA: 2, carA: 1},
		),
		F.Pipe2(
			Q.ReadCSV[annotation](annotations),
			IOE.Map[error](Q.CountBy(gene)),
			ioeutils.ToEither[error, map[string]int],
		),
	)
	require.Equal(t, E.Of[error](map[string][]string{
		sadA: A.From(
			"T3",
			"T1",
		),
		acaA: A.From("T5", "T2"),
		carA: A.Of("T4"),
	}), F.Pipe2(
		Q.ReadCSV[annotation](annotations),
		IOE.Map[error](
			F.Flow3(
				Q.OrderBy(Q.Asc(gene), Q.Desc(pmid)),
				Q.GroupBy(gene),
				R.Map[string](A.Map(term)),
			),
		),
		ioeutils.ToEither[error, map[string][]string],
	))
}

// sumID folds a row into its group's accumulator.
func sumID(sum int, a annotation) int { return N.Sum(sum, a.ID) }

func TestFoldBy(t *testing.T) {
	t.Parallel()
	require.Equal(
		t,
		E.Of[error](
			map[string]int{sadA: 4, acaA: 7, carA: 4},
		),
		F.Pipe2(
			Q.ReadCSV[annotation](annotations),
			IOE.Map[error](Q.FoldBy(gene, F.Zero[int], sumID)),
			ioeutils.ToEither[error, map[string]int],
		),
	)
	require.Equal(
		t,
		map[int][]int{1: A.From(1, 1), 2: A.Of(2)},
		F.Pipe1(
			A.From(1, 2, 1),
			Q.FoldBy(
				F.Identity[int],
				A.Empty[int],
				A.Append[int],
			),
		),
	)
}

func frequencyKey(
	f Q.Frequency[string],
) string {
	return f.Value
}

func count(
	f Q.Frequency[string],
) int {
	return f.Count
}

func TestFrequencies(t *testing.T) {
	t.Parallel()
	values := A.From("x", "z", "a", "a", "z", "b")
	require.Equal(
		t,
		A.From("z", "a", "x", "b"),
		F.Pipe2(
			values,
			Q.Frequencies(F.Identity[string]),
			A.Map(frequencyKey),
		),
	)
	require.Equal(
		t,
		A.From(2, 2, 1, 1),
		F.Pipe2(
			values,
			Q.Frequencies(F.Identity[string]),
			A.Map(count),
		),
	)
	require.Empty(
		t,
		F.Pipe1(
			A.Empty[string](),
			Q.Frequencies(F.Identity[string]),
		),
	)
}

func TestStableOrderAndTake(t *testing.T) {
	t.Parallel()
	rows := A.From("bbb", "aa", "cc", "d")
	require.Equal(
		t,
		A.From("d", "aa", "cc"),
		F.Pipe2(
			rows,
			Q.OrderBy(Q.Asc(S.Size)),
			Q.Take[string](3),
		),
	)
	require.Equal(t, A.From("bbb", "aa", "cc", "d"), rows)
	require.Equal(t, rows, F.Pipe1(rows, Q.OrderBy[string]()))
	require.Equal(t, rows, F.Pipe1(rows, Q.Take[string](99)))
	require.Nil(t, F.Pipe1(rows, Q.Take[string](-1)))
	require.Nil(t, F.Pipe1(rows, Q.Take[string](0)))
	require.NotSame(
		t,
		&rows[0],
		&F.Pipe1(rows, Q.Take[string](1))[0],
	)
	require.NotSame(
		t,
		&rows[0],
		&F.Pipe1(rows[:1], Q.OrderBy(Q.Desc(S.Size)))[0],
	)
}

func TestCompositeKey(t *testing.T) {
	t.Parallel()
	rows := A.From(
		A.From("a", "bc"),
		A.From("ab", "c"),
		A.From("a", "bc", "ignored"),
	)
	require.Equal(
		t,
		rows[:2],
		F.Pipe1(rows, Q.DistinctBy(keyPair)),
	)
}

func keyPair(
	row []string,
) PR.Pair[string, string] {
	return PR.MakePair(row[0], row[1])
}

type match = Q.Joined[string, string]

func asPair(
	m match,
) PR.Pair[string, string] {
	return PR.MakePair(m.Left, m.Right)
}

func TestManyToMany(t *testing.T) {
	t.Parallel()
	right := A.From("C", "extra", "B")
	left := A.From("a", "xx", "b")
	require.Equal(
		t,
		A.From(
			PR.MakePair("a", "C"),
			PR.MakePair("a", "B"),
			PR.MakePair("b", "C"),
			PR.MakePair("b", "B"),
		),
		F.Pipe2(
			left,
			Q.InnerJoin(right, S.Size, S.Size),
			A.Map(asPair),
		),
	)
	require.Equal(
		t,
		A.From(
			O.Some("C"),
			O.Some("B"),
			O.None[string](),
			O.Some("C"),
			O.Some("B"),
		),
		F.Pipe2(
			left,
			Q.LeftJoin(right, S.Size, S.Size),
			A.Map(rightValue),
		),
	)
}

func rightValue(
	v Q.Joined[string, O.Option[string]],
) O.Option[string] {
	return v.Right
}

// Zero is a valid match. A missing row must remain distinguishable.
func TestZeroMatch(t *testing.T) {
	t.Parallel()
	require.Equal(
		t,
		A.From(O.None[string](), O.Some("")),
		F.Pipe2(
			A.From("unmatched", ""),
			Q.LeftJoin(A.Of(""), S.Size, S.Size),
			A.Map(rightValue),
		),
	)
	require.Empty(
		t,
		F.Pipe1(
			A.Of("a"),
			Q.InnerJoin(A.Empty[string](), S.Size, S.Size),
		),
	)
	require.Empty(
		t,
		F.Pipe1(
			A.Empty[string](),
			Q.LeftJoin(A.Of("x"), S.Size, S.Size),
		),
	)
}

// reuse checks a single assembled query on parallel inputs.
func reuse(
	query func([]string) []match,
) E.Either[error, [][]match] {
	return F.Pipe2(
		A.Replicate(8, A.From("a", "b", "b", "cc")),
		IOE.TraverseArrayPar(
			F.Flow2(
				IOE.Of[error, []string],
				IOE.Map[error](query),
			),
		),
		ioeutils.ToEither[error, [][]match],
	)
}

func TestConcurrentReuse(t *testing.T) {
	t.Parallel()
	require.Equal(
		t,
		E.Of[error](
			A.Replicate(
				8,
				A.From(
					PR.MakePair("a", "x"),
					PR.MakePair("b", "x"),
				),
			),
		),
		F.Pipe2(
			F.Flow2(
				Q.DistinctBy(F.Identity[string]),
				Q.InnerJoin(A.Of("x"), S.Size, S.Size),
			),
			reuse,
			E.Map[error](A.Map(A.Map(asPair))),
		),
	)
}
