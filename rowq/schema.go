package rowq

import (
	"encoding/csv"
	"fmt"
	"reflect"
	"slices"
	"strings"

	A "github.com/IBM/fp-go/v2/array"
	E "github.com/IBM/fp-go/v2/either"
	En "github.com/IBM/fp-go/v2/endomorphism"
	FPERR "github.com/IBM/fp-go/v2/errors"
	F "github.com/IBM/fp-go/v2/function"
	N "github.com/IBM/fp-go/v2/number"
	L "github.com/IBM/fp-go/v2/optics/lens"
	O "github.com/IBM/fp-go/v2/option"
	PR "github.com/IBM/fp-go/v2/pair"
	P "github.com/IBM/fp-go/v2/predicate"
	S "github.com/IBM/fp-go/v2/string"

	"github.com/dictyBase/fp-go-loom/eithererr"
	predarrays "github.com/dictyBase/fp-go-loom/predicate/array"
	predord "github.com/dictyBase/fp-go-loom/predicate/ord"
)

// column is resolved once, before decoding the first data row.
type column struct {
	name     string
	index    int
	position int
	parse    decoder
}

type record = PR.Pair[*csv.Reader, []string]

var (
	name = L.MakeLens(
		func(x column) string { return x.name },
		func(x column, v string) column { x.name = v; return x },
	)
	index = L.MakeLens(
		func(x column) int { return x.index },
		func(x column, v int) column { x.index = v; return x },
	)
	position = L.MakeLens(
		func(x column) int { return x.position },
		func(x column, v int) column { x.position = v; return x },
	)
	parse = L.MakeLens(
		func(x column) decoder { return x.parse },
		func(x column, v decoder) column { x.parse = v; return x },
	)

	blank   = F.Flow2(strings.TrimSpace, S.IsEmpty)
	ignored = F.Flow2(columnName, predord.StrEq("-"))
	mapped  = F.Pipe1(
		reflect.StructField.IsExported,
		P.And(P.Not(ignored)),
	)
)

// columnName defaults an empty tag to the exported field name.
func columnName(f reflect.StructField) string {
	return F.Pipe3(
		f.Tag,
		F.Bind2nd(reflect.StructTag.Get, "csv"),
		O.FromNonZero[string](),
		O.GetOrElse(F.Constant(f.Name)),
	)
}

// unique rejects ambiguous names in either the CSV or the Go type.
func unique(
	label string,
	names []string,
) E.Either[error, []string] {
	return F.Pipe3(
		names,
		Frequencies(F.Identity[string]),
		A.FindFirst(
			F.Flow2(Frequency[string].count, N.MoreThan(1)),
		),
		O.Fold(
			F.Constant(E.Of[error](names)),
			F.Bind1st(duplicate, label),
		),
	)
}

func duplicate(
	label string,
	f Frequency[string],
) E.Either[error, []string] {
	return E.Left[[]string](
		fmt.Errorf("duplicate %s %q", label, f.Value),
	)
}

func invalidType(t reflect.Type) error {
	return fmt.Errorf("expected a struct, got %v", t)
}

// fieldsOf selects exported, mapped fields in declaration order.
func fieldsOf(t reflect.Type) []reflect.StructField {
	return F.Pipe3(
		t,
		reflect.Type.NumField,
		F.Bind2nd(
			A.MakeBy[func(int) reflect.StructField],
			t.Field,
		),
		A.Filter(mapped),
	)
}

// schema checks the destination before accessing struct fields.
func schema(
	t reflect.Type,
) E.Either[error, []reflect.StructField] {
	return F.Pipe4(
		t,
		E.FromPredicate(isStruct, invalidType),
		E.Map[error](fieldsOf),
		E.FilterOrElse(
			predarrays.IsNonEmpty[reflect.StructField](),
			eithererr.ConstErr[[]reflect.StructField](
				"no CSV fields",
			),
		),
		E.ChainFirst(
			F.Flow2(
				A.Map(columnName),
				F.Bind1st(unique, "field mapping"),
			),
		),
	)
}

// validateHeaders checks the input independently of extra columns.
func validateHeaders(names []string) E.Either[error, []string] {
	return F.Pipe3(
		names,
		E.FromPredicate(
			predarrays.IsNonEmpty[string](),
			eithererr.ConstErr[[]string]("missing CSV header"),
		),
		E.FilterOrElse(
			P.Not(A.Any(blank)),
			eithererr.ConstErr[[]string]("blank header"),
		),
		E.Chain(F.Bind1st(unique, "header")),
	)
}

// resolveParser binds one converter to the field's concrete type.
func resolveParser(t reflect.Type) E.Either[error, decoder] {
	return F.Pipe3(
		t,
		parserFor,
		E.FromOption[parser](
			F.Constant(
				fmt.Errorf("unsupported type %v", t),
			),
		),
		E.Map[error](
			F.Bind2nd(
				F.Bind1st[reflect.Type, string, decoded],
				t,
			),
		),
	)
}

// pointerParser permits exactly one nullable level.
func pointerParser(
	cfg config,
	t reflect.Type,
) E.Either[error, decoder] {
	return F.Pipe3(t, reflect.Type.Elem, resolveParser,
		E.Map[error](F.Pipe1(
			PR.MakePair(cfg, t),
			PR.Paired(F.Bind12of3(nullable)),
		)),
	)
}

// decoderFor dispatches once per field, before reading data.
func decoderFor(
	cfg config,
	f reflect.StructField,
) E.Either[error, decoder] {
	return F.Pipe2(
		f.Type,
		F.Pipe1(
			isPointer,
			P.Fold(resolveParser, F.Bind1st(pointerParser, cfg)),
		),
		E.MapLeft[decoder](
			FPERR.OnError("column %q", columnName(f)),
		),
	)
}

// bindColumn resolves the header position and decoder once per file.
func bindColumn(
	cfg config,
	f reflect.StructField,
) E.Either[error, column] {
	return F.Pipe5(
		column{},
		E.Do[error, column],
		E.LetTo[error](name.Set, columnName(f)),
		E.LetTo[error](index.Set, f.Index[0]),
		E.Bind(
			position.Set,
			F.Bind1st(locate, headers.Get(cfg)),
		),
		E.ApS(parse.Set, decoderFor(cfg, f)),
	)
}

// locate uses exact header names, independent of input column order.
func locate(names []string, c column) E.Either[error, int] {
	return F.Pipe3(
		c,
		name.Get,
		F.Bind1st(slices.Index[[]string], names),
		E.FromPredicate(
			predord.NotEqualInt(-1),
			F.Constant1[int](
				fmt.Errorf("missing column %q", name.Get(c)),
			),
		),
	)
}

// bind rejects unconsumed headers after all required columns match.
func bind[T any](cfg config) E.Either[error, []column] {
	return F.Pipe5(
		cfg,
		headers.Get,
		validateHeaders,
		E.Chain(
			F.Constant1[[]string](schema(reflect.TypeFor[T]())),
		),
		E.Chain(E.TraverseArray(F.Bind1st(bindColumn, cfg))),
		E.FilterOrElse(
			F.Pipe4(
				cfg,
				headers.Get,
				A.Size[string],
				predarrays.LenEq[column],
				P.Or(F.Constant1[[]column](extra.Get(cfg))),
			),
			F.Bind1st(unexpected, headers.Get(cfg)),
		),
	)
}

// unexpected identifies the first unconsumed input name.
func unexpected(names []string, cols []column) error {
	return F.Pipe2(names,
		A.FindFirst(P.Not(F.Bind1st(hasColumn, cols))),
		O.Fold(F.Constant(
			fmt.Errorf("unexpected column"),
		), unknownHeader),
	)
}

// hasColumn compares mapped column names with the candidate header.
func hasColumn(cols []column, label string) bool {
	return F.Pipe2(
		cols,
		A.Map(name.Get),
		F.Pipe2(label, predord.StrEq, A.Any[string]),
	)
}

func unknownHeader(s string) error {
	return fmt.Errorf("unexpected column %q", s)
}

// conversionError preserves physical line positions for multiline fields.
func conversionError(r *csv.Reader, c column, err error) error {
	pos := position.Get(c)
	line, _ := r.FieldPos(pos)
	return F.Pipe5(
		CellError{},
		lineNumber.Set(line),
		fieldNumber.Set(N.Inc(pos)),
		F.Pipe2(c, name.Get, fieldName.Set),
		cause.Set(err),
		F.Ref[CellError],
	)
}

// setField writes only the lens's private copy of the destination.
func setField[T any](i int, dst T, v reflect.Value) T {
	reflect.ValueOf(&dst).Elem().Field(i).Set(v)
	return dst
}

func getField[T any](
	i int,
	dst T,
) reflect.Value {
	return reflect.ValueOf(dst).Field(i)
}

// cell produces one typed edit, retaining column context on failure.
func cell[T any](
	row record,
	c column,
) E.Either[error, En.Endomorphism[T]] {
	return F.Pipe3(
		PR.Tail(row)[position.Get(c)],
		parse.Get(c),
		E.MapLeft[reflect.Value](
			F.Pipe1(
				PR.MakePair(PR.Head(row), c),
				PR.Paired(F.Bind12of3(conversionError)),
			),
		),
		E.Map[error](
			L.MakeLens(
				F.Bind1st(getField[T], index.Get(c)),
				F.Pipe1(
					index.Get(c),
					F.Bind1of3(setField[T]),
				),
			).Set,
		),
	)
}

// decode applies the edits only after all cells have converted.
func decode[T any](
	cols []column,
	row record,
) E.Either[error, T] {
	return F.Pipe2(
		cols,
		E.TraverseArray(F.Bind1st(cell[T], row)),
		E.Map[error](En.Reduce[T]),
	)
}
