package rowq_test

import (
	"encoding/csv"
	"io"
	"os"
	"strconv"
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
	small        int8
	ExportedBase struct{ ID int }
	item         struct {
		Name string
		N    small `csv:"n"`
		Skip []int `csv:"-"`
	}
)

func itemName(v item) string { return v.Name }
func number(v item) small    { return v.N }

func csvPath(t *testing.T) string {
	return F.Pipe2(
		t,
		(*testing.T).TempDir,
		FILE.Join("items.csv"),
	)
}

// fixture exercises the public file API with a fresh input per case.
func fixture[T any](
	t *testing.T,
	data string,
	opts ...Q.Option,
) E.Either[error, []T] {
	t.Helper()
	path := csvPath(t)
	return F.Pipe3(
		[]byte(data),
		IOEF.WriteFile(path, 0o600),
		IOE.ChainTo[[]byte](Q.ReadCSV[T](path, opts...)),
		ioeutils.ToEither[error, []T],
	)
}

func readItems(
	t *testing.T,
	data string,
) E.Either[error, []item] {
	return fixture[item](t, data)
}

func TestReadCSV(t *testing.T) {
	t.Parallel()
	rows := fixture[item](
		t,
		"\ufeff\"n\",Name,extra\r\n2,\"a,b\",x\r\n3,\"two\nlines\",x\r\n",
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
			F.Bind1st(readItems, t),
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
	rows := fixture[hit](t, data,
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
			F.Bind1st(readItems, t),
		),
		A.Any(E.IsRight[error, []item]),
	))
	require.True(
		t,
		E.IsLeft(
			fixture[item](t, "",
				Q.WithHeaders(),
			),
		),
	)
	require.ErrorIs(
		t,
		F.Pipe2(
			"Name,n\nx",
			F.Bind1st(readItems, t),
			E.ToError[[]item],
		),
		csv.ErrFieldCount,
	)
	require.ErrorIs(
		t,
		F.Pipe2(
			"Name,n\n\"broken,1",
			F.Bind1st(readItems, t),
			E.ToError[[]item],
		),
		csv.ErrQuote,
	)
	require.ErrorIs(
		t,
		E.ToError(
			fixture[item](t, "Name,n\nx,NA",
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
		E.IsLeft(fixture[duplicate](t, "A")),
	)
	require.True(
		t,
		E.IsLeft(fixture[invalid](t, "A")),
	)
	require.True(
		t,
		E.IsLeft(fixture[nested](t, "A")),
	)
	require.True(
		t,
		E.IsLeft(fixture[int](t, "A")),
	)
	require.True(
		t,
		E.IsLeft(fixture[struct{}](t, "A")),
	)
}

func TestEmbeddedStructs(t *testing.T) {
	t.Parallel()
	type base struct{ ID int }
	type embedded struct {
		base
		Name string
	}
	type embeddedExported struct {
		ExportedBase
		Name string
	}
	type embeddedExportedPtr struct {
		*ExportedBase
		Name string
	}
	type skippedEmbedded struct {
		ExportedBase `       csv:"-"`
		Name         string
	}
	type embeddedTime struct {
		time.Time
	}
	type embeddedTimePtr struct {
		*time.Time
	}
	require.True(
		t,
		E.IsRight(fixture[embedded](t, "Name\nalice")),
	)
	require.ErrorContains(
		t,
		E.ToError(fixture[embeddedExported](t, "Name\nalice")),
		"embedded struct",
	)
	require.ErrorContains(
		t,
		E.ToError(
			fixture[embeddedExportedPtr](t, "Name\nalice"),
		),
		"embedded struct",
	)
	require.True(
		t,
		E.IsRight(fixture[skippedEmbedded](t, "Name\nalice")),
	)
	require.True(
		t,
		E.IsRight(
			fixture[embeddedTime](
				t,
				"Time\n2026-01-01T00:00:00Z",
			),
		),
	)
	require.True(
		t,
		E.IsRight(
			fixture[embeddedTimePtr](
				t,
				"Time\n2026-01-01T00:00:00Z",
			),
		),
	)
}

func TestCellError(t *testing.T) {
	t.Parallel()
	result := readItems(t, "Name,n\nx,1\n\"a\nb\",128")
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
	result := fixture[row](t, "Value\nx")
	require.ErrorAs(t, E.ToError(result), &cell)
	require.ErrorIs(t, E.ToError(result), io.EOF)
}

// Construct the read before the file exists. Run it again after
// each write to catch both eager reads and cached results.
func TestReadCSVReopensFile(t *testing.T) {
	t.Parallel()
	path := csvPath(t)
	load := Q.ReadCSV[item](path)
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
