package rowq

import (
	"encoding/csv"

	A "github.com/IBM/fp-go/v2/array"
	En "github.com/IBM/fp-go/v2/endomorphism"
	F "github.com/IBM/fp-go/v2/function"
	L "github.com/IBM/fp-go/v2/optics/lens"
	P "github.com/IBM/fp-go/v2/predicate"
	S "github.com/IBM/fp-go/v2/string"

	predord "github.com/dictyBase/fp-go-loom/predicate/ord"
)

type config struct {
	comma   rune
	comment rune
	headers []string
	extra   bool
	null    P.Predicate[string]
}

// Option configures a single read. Options apply in call order.
type Option = En.Endomorphism[config]

var (
	comma = L.MakeLens(
		func(x config) rune { return x.comma },
		func(x config, v rune) config { x.comma = v; return x },
	)
	comment = L.MakeLens(
		func(x config) rune { return x.comment },
		func(x config, v rune) config { x.comment = v; return x },
	)
	headers = L.MakeLens(
		func(x config) []string { return x.headers },
		func(x config, v []string) config { x.headers = v; return x },
	)
	extra = L.MakeLens(
		func(x config) bool { return x.extra },
		func(x config, v bool) config { x.extra = v; return x },
	)
	null = L.MakeLens(
		func(x config) P.Predicate[string] { return x.null },
		func(x config, v P.Predicate[string]) config { x.null = v; return x },
	)
	separator = L.MakeLensRef(
		func(x *csv.Reader) rune { return x.Comma },
		func(x *csv.Reader, v rune) *csv.Reader { x.Comma = v; return x },
	)
	prefix = L.MakeLensRef(
		func(x *csv.Reader) rune { return x.Comment },
		func(x *csv.Reader, v rune) *csv.Reader { x.Comment = v; return x },
	)
	width = L.MakeLensRef(
		func(x *csv.Reader) int { return x.FieldsPerRecord },
		func(x *csv.Reader, v int) *csv.Reader { x.FieldsPerRecord = v; return x },
	)
)

// WithHeaders names columns in input order for a headerless file.
// The first record remains data. An empty list is invalid.
func WithHeaders(names ...string) Option {
	return F.Pipe2(names, A.Copy[string], headers.Set)
}

// WithComment skips lines starting with the specified rune.
func WithComment(r rune) Option { return comment.Set(r) }

// WithDelimiter changes the separator, for example to a tab.
func WithDelimiter(r rune) Option { return comma.Set(r) }

// AllowExtraColumns permits unmapped columns in the input.
// All mapped struct fields remain required.
func AllowExtraColumns() Option { return extra.Set(true) }

// WithNullValues adds exact, case-sensitive null markers for
// pointer fields. Empty cells always decode to nil for pointers.
func WithNullValues(values ...string) Option {
	return F.Pipe4(
		values,
		A.Map(predord.StrEq),
		A.Fold(P.MonoidAny[string]()),
		P.Or[string],
		null.Modify,
	)
}

var defaults = A.From(
	comma.Set(','),
	null.Set(S.IsEmpty),
)

// configure freezes the supplied options before opening the file.
func configure(opts []Option) config {
	return F.Pipe2(defaults, A.Concat(opts), En.Reduce[config])
}
