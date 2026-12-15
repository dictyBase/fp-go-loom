package rowq

import (
	"encoding"
	"fmt"
	"reflect"
	"strconv"

	A "github.com/IBM/fp-go/v2/array"
	E "github.com/IBM/fp-go/v2/either"
	F "github.com/IBM/fp-go/v2/function"
	L "github.com/IBM/fp-go/v2/optics/lens"
	O "github.com/IBM/fp-go/v2/option"
	ORD "github.com/IBM/fp-go/v2/ord"
	PR "github.com/IBM/fp-go/v2/pair"
	P "github.com/IBM/fp-go/v2/predicate"

	MO "github.com/dictyBase/fp-go-loom/matchopt"
)

// CellError locates a failed conversion by physical line,
// one-based field number and header name.
type CellError struct {
	Line, Column int
	Name         string
	Err          error
}

var (
	lineNumber = L.MakeLens(
		func(x CellError) int { return x.Line },
		func(x CellError, v int) CellError { x.Line = v; return x },
	)
	fieldNumber = L.MakeLens(
		func(x CellError) int { return x.Column },
		func(x CellError, v int) CellError { x.Column = v; return x },
	)
	fieldName = L.MakeLens(
		func(x CellError) string { return x.Name },
		func(x CellError, v string) CellError { x.Name = v; return x },
	)
	cause = L.MakeLens(
		func(x CellError) error { return x.Err },
		func(x CellError, v error) CellError { x.Err = v; return x },
	)
)

func (e *CellError) Error() string {
	return fmt.Sprintf(
		"line %d, column %d (%q): %v",
		lineNumber.Get(*e),
		fieldNumber.Get(*e),
		fieldName.Get(*e),
		cause.Get(*e),
	)
}

// Unwrap preserves the underlying Go conversion error.
func (e *CellError) Unwrap() error { return cause.Get(*e) }

type (
	decoded = E.Either[error, reflect.Value]
	parser  = func(reflect.Type, string) decoded
	decoder = E.Kleisli[error, string, reflect.Value]
)

var (
	kindIs      = P.IsStrictEqual[reflect.Kind]()
	kindBetween = ORD.Between(
		ORD.FromStrictCompare[reflect.Kind](),
	)
	isPointer = F.Flow2(
		reflect.Type.Kind,
		kindIs(reflect.Pointer),
	)
	isStruct = F.Flow2(
		reflect.Type.Kind,
		kindIs(reflect.Struct),
	)
	isBool = F.Flow2(
		reflect.Type.Kind,
		kindIs(reflect.Bool),
	)
	isString = F.Flow2(
		reflect.Type.Kind,
		kindIs(reflect.String),
	)
	isSigned = F.Flow2(
		reflect.Type.Kind,
		kindBetween(reflect.Int, reflect.Uint),
	)
	isUnsigned = F.Flow2(
		reflect.Type.Kind,
		kindBetween(reflect.Uint, reflect.Uintptr),
	)
	isFloat = F.Flow2(
		reflect.Type.Kind,
		kindBetween(reflect.Float32, reflect.Complex64),
	)
	isText = F.Flow2(
		reflect.PointerTo,
		F.Bind2nd(
			reflect.Type.Implements,
			reflect.TypeFor[encoding.TextUnmarshaler](),
		),
	)

	// Prefer the field's text decoder over its underlying kind.
	parserFor = MO.Match(
		O.None[parser](),
		A.From(
			MO.Const(isText, O.Some(parseText)),
			MO.Const(isString, O.Some(parseString)),
			MO.Const(isBool, O.Some(parseBool)),
			MO.Const(isSigned, O.Some(parseInt)),
			MO.Const(isUnsigned, O.Some(parseUint)),
			MO.Const(isFloat, O.Some(parseFloat)),
		),
	)
)

// convert preserves defined types and the declared numeric width.
func convert[V any](t reflect.Type, v V) reflect.Value {
	return F.Pipe3(
		v,
		F.ToAny[V],
		reflect.ValueOf,
		F.Bind2nd(reflect.Value.Convert, t),
	)
}

func parseString(t reflect.Type, s string) decoded {
	return F.Pipe2(
		s,
		F.Bind1st(convert[string], t),
		E.Of[error, reflect.Value],
	)
}

func parseBool(t reflect.Type, s string) decoded {
	return F.Pipe2(
		s,
		E.Eitherize1(strconv.ParseBool),
		E.Map[error](F.Bind1st(convert[bool], t)),
	)
}

func parseInt(t reflect.Type, s string) decoded {
	return F.Pipe2(
		s,
		F.Pipe1(
			PR.MakePair(10, t.Bits()),
			PR.Paired(
				F.Bind23of3(E.Eitherize3(strconv.ParseInt)),
			),
		),
		E.Map[error](F.Bind1st(convert[int64], t)),
	)
}

func parseUint(t reflect.Type, s string) decoded {
	return F.Pipe2(
		s,
		F.Pipe1(
			PR.MakePair(10, t.Bits()),
			PR.Paired(
				F.Bind23of3(E.Eitherize3(strconv.ParseUint)),
			),
		),
		E.Map[error](F.Bind1st(convert[uint64], t)),
	)
}

func parseFloat(t reflect.Type, s string) decoded {
	return F.Pipe2(
		s,
		F.Bind2nd(E.Eitherize2(strconv.ParseFloat), t.Bits()),
		E.Map[error](F.Bind1st(convert[float64], t)),
	)
}

func unmarshal(s string, ptr reflect.Value) error {
	return ptr.Interface().(encoding.TextUnmarshaler).UnmarshalText(
		[]byte(s),
	)
}

// parseText only exposes the new value after successful decoding.
func parseText(t reflect.Type, s string) decoded {
	return F.Pipe3(
		t,
		reflect.New,
		E.FromError(F.Bind1st(unmarshal, s)),
		E.Map[error](reflect.Value.Elem),
	)
}

// address puts a decoded value in fresh storage for a pointer field.
func address(v reflect.Value) reflect.Value {
	return F.Pipe3(
		v,
		reflect.Value.Type,
		reflect.New,
		F.Bind2nd(storeValue, v),
	)
}

func storeValue(ptr, value reflect.Value) reflect.Value {
	ptr.Elem().Set(value)
	return ptr
}

// nullable applies the null policy before invoking the scalar parser.
func nullable(cfg config, t reflect.Type, read decoder) decoder {
	return F.Pipe2(cfg, null.Get, P.Fold(
		F.Flow2(read, E.Map[error](address)),
		F.Constant1[string](E.Of[error](reflect.Zero(t))),
	))
}
