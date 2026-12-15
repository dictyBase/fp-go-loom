package rowq_test

import (
	"encoding/csv"
	"io"
	"os"
	"strconv"
	"strings"
	"testing"
	"time"

	A "github.com/IBM/fp-go/v2/array"
	E "github.com/IBM/fp-go/v2/either"
	FILE "github.com/IBM/fp-go/v2/file"
	F "github.com/IBM/fp-go/v2/function"
	IOE "github.com/IBM/fp-go/v2/ioeither"
	IOEF "github.com/IBM/fp-go/v2/ioeither/file"
	O "github.com/IBM/fp-go/v2/option"
	"github.com/stretchr/testify/require"

	ioeutils "github.com/dictyBase/fp-go-loom/ioeitherutils"
	Q "github.com/dictyBase/fp-go-loom/rowq"
)

type (
	small int8
	item  struct {
		Name string
		N    small `csv:"n"`
		Skip []int `csv:"-"`
	}
)

func itemName(v item) string { return v.Name }
func number(v item) small    { return v.N }
func readItems(s string) E.Either[error, []item] {
	return Q.ReadCSV[item](strings.NewReader(s))
}

func TestReadCSV(t *testing.T) {
	t.Parallel()
	rows := Q.ReadCSV[item](
		strings.NewReader(
			"\ufeff\"n\",Name,extra\r\n2,\"a,b\",x\r\n3,\"two\nlines\",x\r\n",
		),
		Q.AllowExtraColumns(),
	)
	require.Equal(
		t,
		E.Of[error](A.From("a,b", "two\nlines")),
		F.Pipe1(rows, E.Map[error](A.Map(itemName))),
	)
	require.Equal(
		t,
		E.Of[error](A.From[small](2, 3)),
		F.Pipe1(rows, E.Map[error](A.Map(number))),
	)
	require.Equal(
		t,
		E.Of[error](0),
		F.Pipe2(
			"Name,n\n",
			readItems,
			E.Map[error](A.Size[item]),
		),
	)
}

type hit struct {
	ID     uint16
	Active bool
	Score  *float64
	When   time.Time
	Note   *string
}

func score(
	h hit,
) O.Option[float64] {
	return O.FromNillable2(h.Score)
}

func note(
	h hit,
) O.Option[string] {
	return O.FromNillable2(h.Note)
}
func year(h hit) int    { return h.When.Year() }
func active(h hit) bool { return h.Active }
func id(h hit) uint16   { return h.ID }

func TestHeaderlessTSV(t *testing.T) {
	t.Parallel()
	const data = "# generated\n7\ttrue\t1.5\t2025-01-01T00:00:00Z\tNULL\n" +
		"8\tfalse\tNA\t2026-01-01T00:00:00Z\tna\n" +
		"9\ttrue\t0\t2027-01-01T00:00:00Z\t\"a\n#b\"\n" +
		"10\ttrue\t\t2028-01-01T00:00:00Z\t"
	rows := Q.ReadCSV[hit](
		strings.NewReader(data),
		Q.WithHeaders("ID", "Active", "Score", "When", "Note"),
		Q.WithDelimiter(
			';',
		),
		Q.WithDelimiter('\t'),
		Q.WithComment('#'),
		Q.WithNullValues("NA"),
		Q.WithNullValues("NULL"),
	)
	require.Equal(
		t,
		E.Of[error](
			A.From(
				O.Some(1.5),
				O.None[float64](),
				O.Some(0.0),
				O.None[float64](),
			),
		),
		F.Pipe1(rows, E.Map[error](A.Map(score))),
	)
	require.Equal(
		t,
		E.Of[error](
			A.From(
				O.None[string](),
				O.Some("na"),
				O.Some("a\n#b"),
				O.None[string](),
			),
		),
		F.Pipe1(rows, E.Map[error](A.Map(note))),
	)
	require.Equal(
		t,
		E.Of[error](A.From(2025, 2026, 2027, 2028)),
		F.Pipe1(rows, E.Map[error](A.Map(year))),
	)
	require.Equal(
		t,
		E.Of[error](A.From(true, false, true, true)),
		F.Pipe1(rows, E.Map[error](A.Map(active))),
	)
	require.Equal(
		t,
		E.Of[error](A.From[uint16](7, 8, 9, 10)),
		F.Pipe1(rows, E.Map[error](A.Map(id))),
	)
}

func TestBadHeaders(t *testing.T) {
	t.Parallel()
	require.False(t, F.Pipe2(
		A.From(
			"",
			"Name",
			"Name,n,n",
			"Name,n,extra",
			"Name,n, ",
			"Name,N",
		),
		A.Map(
			readItems,
		),
		A.Any(E.IsRight[error, []item]),
	))
	require.True(
		t,
		E.IsLeft(
			Q.ReadCSV[item](
				strings.NewReader(""),
				Q.WithHeaders(),
			),
		),
	)
	require.ErrorIs(
		t,
		F.Pipe2("Name,n\nx", readItems, E.ToError[[]item]),
		csv.ErrFieldCount,
	)
	require.ErrorIs(
		t,
		F.Pipe2(
			"Name,n\n\"broken,1",
			readItems,
			E.ToError[[]item],
		),
		csv.ErrQuote,
	)
	require.ErrorIs(
		t,
		E.ToError(
			Q.ReadCSV[item](
				strings.NewReader("Name,n\nx,NA"),
				Q.WithNullValues("NA"),
			),
		),
		strconv.ErrSyntax,
	)
}

func TestSchema(t *testing.T) {
	t.Parallel()
	type duplicate struct {
		X int `csv:"A"`
		Y int `csv:"A"`
	}
	type invalid struct{ A []string }
	type nested struct{ A **int }
	require.True(
		t,
		E.IsLeft(Q.ReadCSV[duplicate](strings.NewReader("A"))),
	)
	require.True(
		t,
		E.IsLeft(Q.ReadCSV[invalid](strings.NewReader("A"))),
	)
	require.True(
		t,
		E.IsLeft(Q.ReadCSV[nested](strings.NewReader("A"))),
	)
	require.True(
		t,
		E.IsLeft(Q.ReadCSV[int](strings.NewReader("A"))),
	)
	require.True(
		t,
		E.IsLeft(Q.ReadCSV[struct{}](strings.NewReader("A"))),
	)
}

func TestCellError(t *testing.T) {
	t.Parallel()
	result := readItems("Name,n\nx,1\n\"a\nb\",128")
	var cell *Q.CellError
	require.ErrorAs(t, E.ToError(result), &cell)
	require.ErrorIs(t, E.ToError(result), strconv.ErrRange)
	require.Equal(t, 4, cell.Line)
	require.Equal(t, 2, cell.Column)
	require.Equal(t, "n", cell.Name)
	require.NotEmpty(t, cell.Error())
}

type eofValue string

func (*eofValue) UnmarshalText([]byte) error { return io.EOF }

func TestDecoderEOF(t *testing.T) {
	t.Parallel()
	type row struct{ Value eofValue }
	var cell *Q.CellError
	result := Q.ReadCSV[row](strings.NewReader("Value\nx"))
	require.ErrorAs(t, E.ToError(result), &cell)
	require.ErrorIs(t, E.ToError(result), io.EOF)
}

func TestReadFile(t *testing.T) {
	t.Parallel()
	require.ErrorIs(
		t,
		E.ToError(Q.ReadFile[item]("testdata/missing.csv")),
		os.ErrNotExist,
	)
	require.Equal(
		t,
		E.Of[error](5),
		F.Pipe1(
			Q.ReadFile[annotation](annotations),
			E.Map[error](A.Size[annotation]),
		),
	)
}

// checkReopen builds the load before the file exists and repeats
// it after each write to verify that successful rows are not cached.
func checkReopen(t *testing.T, path string) {
	load := Q.LoadFile[item](path)
	require.ErrorIs(
		t,
		F.Pipe2(
			load,
			ioeutils.ToEither[error, []item],
			E.ToError[[]item],
		),
		os.ErrNotExist,
	)
	require.Equal(
		t,
		E.Of[error](2),
		F.Pipe4(
			[]byte("Name,n\na,1\na,2"),
			IOEF.WriteFile(path, 0o600),
			IOE.ChainTo[[]byte](load),
			IOE.Map[error](
				A.Size[item],
			),
			ioeutils.ToEither[error, int],
		),
	)
	require.ErrorIs(
		t,
		F.Pipe4(
			[]byte("Name,n\nx,bad"),
			IOEF.WriteFile(path, 0o600),
			IOE.ChainTo[[]byte](load),
			ioeutils.ToEither[error, []item],
			E.ToError[[]item],
		),
		strconv.ErrSyntax,
	)
}

func TestLoadFile(t *testing.T) {
	t.Parallel()
	checkReopen(
		t,
		F.Pipe2(t, (*testing.T).TempDir, FILE.Join("items.csv")),
	)
}
