package rowq

import (
	"fmt"
	"reflect"
	"slices"
	"strings"

	A "github.com/IBM/fp-go/v2/array"
	E "github.com/IBM/fp-go/v2/either"
	FPERR "github.com/IBM/fp-go/v2/errors"
	F "github.com/IBM/fp-go/v2/function"
	N "github.com/IBM/fp-go/v2/number"
	L "github.com/IBM/fp-go/v2/optics/lens"
	O "github.com/IBM/fp-go/v2/option"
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
	fieldPos func(int) (int, int)
}

type (
	rowTarget struct {
		cells []string
		ptr   reflect.Value
	}
	rowStep = E.Kleisli[error, rowTarget, rowTarget]
	rowPlan struct {
		rowType reflect.Type
		steps   []rowStep
	}
	rowDecoder[T any] = E.Kleisli[error, []string, T]
)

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
	colPos = L.MakeLens(
		func(x column) func(int) (int, int) {
			return x.fieldPos
		},
		func(
			x column,
			v func(int) (int, int),
		) column {
			x.fieldPos = v
			return x
		},
	)

	rtCells = L.MakeLens(
		func(x rowTarget) []string { return x.cells },
		func(x rowTarget, v []string) rowTarget {
			x.cells = v
			return x
		},
	)
	rtPtr = L.MakeLens(
		func(x rowTarget) reflect.Value { return x.ptr },
		func(x rowTarget, v reflect.Value) rowTarget {
			x.ptr = v
			return x
		},
	)
	planType = L.MakeLens(
		func(x rowPlan) reflect.Type { return x.rowType },
		func(x rowPlan, v reflect.Type) rowPlan {
			x.rowType = v
			return x
		},
	)
	planSteps = L.MakeLens(
		func(x rowPlan) []rowStep { return x.steps },
		func(x rowPlan, v []rowStep) rowPlan {
			x.steps = v
			return x
		},
	)

	blank   = F.Flow2(strings.TrimSpace, S.IsEmpty)
	ignored = F.Flow2(columnName, predord.StrEq("-"))
	mapped  = F.Pipe1(
		reflect.StructField.IsExported,
		P.And(P.Not(ignored)),
	)
	elemOrSelf = F.Pipe1(
		isPointer,
		P.Fold(F.Identity[reflect.Type], reflect.Type.Elem),
	)
	fieldElemType    = F.Flow2(fieldType, elemOrSelf)
	isEmbeddedStruct = F.Pipe2(
		isAnonymousField,
		P.And(F.Flow2(fieldElemType, isStruct)),
		P.And(P.Not(F.Flow2(fieldElemType, isText))),
	)
)

func isAnonymousField(f reflect.StructField) bool {
	return f.Anonymous
}

func fieldType(f reflect.StructField) reflect.Type {
	return f.Type
}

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
		fmt.Errorf("duplicate %s %q", label, f.value()),
	)
}

func embeddedError(
	f reflect.StructField,
) E.Either[error, []reflect.StructField] {
	return E.Left[[]reflect.StructField](
		fmt.Errorf(
			"embedded struct %q is not supported",
			f.Name,
		),
	)
}

func rejectEmbedded(
	fields []reflect.StructField,
) E.Either[error, []reflect.StructField] {
	return F.Pipe2(
		fields,
		A.FindFirst(isEmbeddedStruct),
		O.Fold(
			F.Constant(E.Of[error](fields)),
			embeddedError,
		),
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
	return F.Pipe5(
		t,
		E.FromPredicate(isStruct, invalidType),
		E.Map[error](fieldsOf),
		E.FilterOrElse(
			predarrays.IsNonEmpty[reflect.StructField](),
			eithererr.ConstErr[[]reflect.StructField](
				"no CSV fields",
			),
		),
		E.Chain(rejectEmbedded),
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
	return F.Pipe2(
		t,
		parserFor,
		E.FromOption[decoder](
			F.Constant(
				fmt.Errorf("unsupported type %v", t),
			),
		),
	)
}

func makeNullSpec(cfg config, t reflect.Type) nullSpec {
	isNull := null.Get(cfg)
	zero := reflect.Zero(t)
	return F.Pipe2(
		nullSpec{},
		specIsNull.Set(isNull),
		specZero.Set(zero),
	)
}

// pointerParser permits exactly one nullable level.
func pointerParser(
	cfg config,
	t reflect.Type,
) E.Either[error, decoder] {
	return F.Pipe3(
		t,
		reflect.Type.Elem,
		resolveParser,
		E.Map[error](F.Bind1st(nullable, makeNullSpec(cfg, t))),
	)
}

// decoderFor dispatches once per field, before reading data.
func decoderFor(
	cfg config,
	f reflect.StructField,
) E.Either[error, decoder] {
	col := columnName(f)
	return F.Pipe3(
		f.Type,
		E.FromPredicate(isPointer, F.Identity[reflect.Type]),
		E.Fold(resolveParser, F.Bind1st(pointerParser, cfg)),
		E.MapLeft[decoder](FPERR.OnError("column %q", col)),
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

func columnCountAllowed(cfg config) P.Predicate[[]column] {
	allowExtra := extra.Get(cfg)
	return F.Pipe4(
		cfg,
		headers.Get,
		A.Size[string],
		predarrays.LenEq[column],
		P.Or(F.Constant1[[]column](allowExtra)),
	)
}

// compile binds the schema once and returns a typed row decoder.
func compile[T any](
	fieldPos func(int) (int, int),
	cfg config,
) E.Either[error, rowDecoder[T]] {
	allowCols := columnCountAllowed(cfg)
	hdrs := headers.Get(cfg)
	return F.Pipe8(
		cfg,
		headers.Get,
		validateHeaders,
		E.Chain(
			F.Constant1[[]string](schema(reflect.TypeFor[T]())),
		),
		E.Chain(E.TraverseArray(F.Bind1st(bindColumn, cfg))),
		E.FilterOrElse(allowCols, F.Bind1st(unexpected, hdrs)),
		E.Map[error](A.Map(F.Bind1st(makeRowStep, fieldPos))),
		E.Map[error](makeRowPlan[T]),
		E.Map[error](F.Curry2(decode[T])),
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
	return F.Pipe1(
		cols,
		A.Any(F.Flow2(name.Get, predord.StrEq(label))),
	)
}

func unknownHeader(s string) error {
	return fmt.Errorf("unexpected column %q", s)
}

// conversionError preserves physical line positions for multiline fields.
func conversionError(c column, err error) error {
	pos := position.Get(c)
	fieldPos := colPos.Get(c)
	line, _ := fieldPos(pos)
	col := name.Get(c)
	return F.Pipe5(
		CellError{},
		lineNumber.Set(line),
		fieldNumber.Set(N.Inc(pos)),
		fieldName.Set(col),
		cause.Set(err),
		F.Ref[CellError],
	)
}

func setValue(dst, v reflect.Value) reflect.Value {
	dst.Set(v)
	return dst
}

// writeCell converts one CSV cell and stores it in the row target.
func writeCell(
	c column,
	rt rowTarget,
) E.Either[error, rowTarget] {
	idx := index.Get(c)
	field := rtPtr.Get(rt).Elem().Field(idx)
	return F.Pipe4(
		rtCells.Get(rt)[position.Get(c)],
		parse.Get(c),
		E.MapLeft[reflect.Value](F.Bind1st(conversionError, c)),
		E.Map[error](F.Bind1st(setValue, field)),
		E.MapTo[error, reflect.Value](rt),
	)
}

func makeRowStep(
	fieldPos func(int) (int, int),
	c column,
) rowStep {
	return F.Pipe2(
		c,
		colPos.Set(fieldPos),
		F.Curry2(writeCell),
	)
}

func makeRowPlan[T any](steps []rowStep) rowPlan {
	rowType := reflect.TypeFor[T]()
	return F.Pipe2(
		rowPlan{},
		planType.Set(rowType),
		planSteps.Set(steps),
	)
}

func makeRowTarget(
	rowType reflect.Type,
	cells []string,
) rowTarget {
	ptr := reflect.New(rowType)
	return F.Pipe2(
		rowTarget{},
		rtCells.Set(cells),
		rtPtr.Set(ptr),
	)
}

func extractRow[T any](rt rowTarget) T {
	return *rtPtr.Get(rt).Interface().(*T)
}

// decode allocates one destination T per row and fills it once.
func decode[T any](
	plan rowPlan,
	cells []string,
) E.Either[error, T] {
	rowType := planType.Get(plan)
	rt := makeRowTarget(rowType, cells)
	return F.Pipe2(
		planSteps.Get(plan),
		A.Reduce(
			E.MonadChain[error, rowTarget, rowTarget],
			E.Of[error](rt),
		),
		E.Map[error](extractRow[T]),
	)
}
