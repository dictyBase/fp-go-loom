package rowq

import (
	"bufio"
	"encoding/csv"
	"errors"
	"io"
	"os"

	A "github.com/IBM/fp-go/v2/array"
	B "github.com/IBM/fp-go/v2/bytes"
	E "github.com/IBM/fp-go/v2/either"
	FPERR "github.com/IBM/fp-go/v2/errors"
	F "github.com/IBM/fp-go/v2/function"
	IOE "github.com/IBM/fp-go/v2/ioeither"
	IOEF "github.com/IBM/fp-go/v2/ioeither/file"
	O "github.com/IBM/fp-go/v2/option"
	PR "github.com/IBM/fp-go/v2/pair"
	P "github.com/IBM/fp-go/v2/predicate"
	TR "github.com/IBM/fp-go/v2/tailrec"

	ioeutils "github.com/dictyBase/fp-go-loom/ioeitherutils"
	predord "github.com/dictyBase/fp-go-loom/predicate/ord"
)

const bom = "\xef\xbb\xbf"

type (
	batch[T any] = TR.Trampoline[[]T, []T]
	table        = PR.Pair[*csv.Reader, []column]
)

var (
	isEOF = F.Bind2nd(errors.Is, io.EOF)
	// Only EOF from the reader ends a dataset. A decoder can also
	// report EOF, which must remain a conversion failure.
	finishRead = F.Pipe1(isEOF, P.Fold(
		IOE.Left[O.Option[[]string], error],
		F.Constant1[error](IOE.Of[error](O.None[[]string]())),
	))
	headerError = F.Pipe1(
		isEOF,
		P.Fold(
			FPERR.OnError("CSV header"),
			FPERR.OnError("missing CSV header"),
		),
	)
	bomLength = F.Pipe2(bom, predord.StrEq, P.Fold(
		F.Constant1[string](0), F.Constant1[string](len(bom)),
	))
)

// LoadFile opens and closes path on each run. The full typed
// dataset is held in memory. Errors retain the path and cause.
func LoadFile[T any](
	path string,
	opts ...Option,
) IOE.IOEither[error, []T] {
	return F.Pipe4(
		opts,
		configure,
		F.Bind1of2(load[T, *os.File]),
		IOEF.Read[[]T](IOEF.Open(path)),
		IOE.MapLeft[[]T](FPERR.OnError("%s", path)),
	)
}

// ReadFile runs LoadFile immediately and returns the result.
func ReadFile[T any](
	path string,
	opts ...Option,
) E.Either[error, []T] {
	return F.Pipe1(
		LoadFile[T](path, opts...),
		ioeutils.ToEither[error, []T],
	)
}

// ReadCSV decodes src into structs without closing it. Column
// names match exported fields or csv tags exactly. A "-" tag
// skips a field. A failure discards all previously decoded rows.
func ReadCSV[T any](
	src io.Reader,
	opts ...Option,
) E.Either[error, []T] {
	return F.Pipe3(
		opts,
		configure,
		F.Bind2nd(load[T, io.Reader], src),
		ioeutils.ToEither[error, []T],
	)
}

// skipBOM leaves short inputs intact. Peek never consumes data.
func skipBOM(
	r *bufio.Reader,
) IOE.IOEither[error, *bufio.Reader] {
	return F.Pipe5(
		len(bom),
		IOE.Eitherize1(r.Peek),
		IOE.OrElse(
			F.Pipe1(
				isEOF,
				P.Fold(
					IOE.Left[[]byte, error],
					F.Constant1[error](
						IOE.Of[error](A.Empty[byte]()),
					),
				),
			),
		),
		IOE.Map[error](F.Flow2(B.ToString, bomLength)),
		IOE.Chain(IOE.Eitherize1(r.Discard)),
		IOE.MapTo[error, int](r),
	)
}

// readerFor sets the record width explicitly for headerless
// data. Otherwise encoding/csv infers it from the header.
func readerFor(cfg config, src *bufio.Reader) *csv.Reader {
	return F.Pipe4(
		io.Reader(src),
		csv.NewReader,
		F.Pipe2(cfg, comma.Get, separator.Set),
		F.Pipe2(cfg, comment.Get, prefix.Set),
		F.Pipe3(cfg, headers.Get, A.Size[string], width.Set),
	)
}

// readHeader uses the supplied names without consuming a record.
func readHeader(
	r *csv.Reader,
	cfg config,
) IOE.IOEither[error, []string] {
	return F.Pipe4(
		cfg,
		headers.Get,
		O.FromPredicate(A.IsNonNil[string]),
		O.Fold(
			F.Constant(IOE.TryCatchError(r.Read)),
			IOE.Of[error, []string],
		),
		IOE.MapLeft[[]string](headerError),
	)
}

// load brackets schema binding between the header and data reads.
func load[T any, Src io.Reader](
	cfg config,
	src Src,
) IOE.IOEither[error, []T] {
	return F.Pipe4(
		io.Reader(src),
		bufio.NewReader,
		skipBOM,
		IOE.Map[error](F.Bind1st(readerFor, cfg)),
		IOE.Chain(F.Bind1st(readTable[T], cfg)),
	)
}

// readTable binds the destination type before the first data read.
func readTable[T any](
	cfg config,
	r *csv.Reader,
) IOE.IOEither[error, []T] {
	return F.Pipe4(
		cfg,
		IOE.Do[error, config],
		IOE.Bind(headers.Set, F.Bind1st(readHeader, r)),
		IOE.ChainEitherK(bind[T]),
		IOE.Chain(F.Bind1st(scan[T], r)),
	)
}

// scan reads one record per step in constant stack space.
func scan[T any](
	r *csv.Reader,
	cols []column,
) IOE.IOEither[error, []T] {
	return F.Pipe2(
		A.Empty[T](),
		IOE.TailRec(F.Bind1st(next[T], PR.MakePair(r, cols))),
		IOE.MapLeft[[]T](FPERR.OnError("CSV data")),
	)
}

// next distinguishes an empty input from an invalid record.
func next[T any](
	source table,
	rows []T,
) IOE.IOEither[error, batch[T]] {
	return F.Pipe4(
		PR.Head(source).Read,
		IOE.TryCatchError[[]string],
		IOE.Map[error](O.Some[[]string]),
		IOE.OrElse(finishRead),
		IOE.ChainEitherK(O.Fold(
			F.Constant(E.Of[error](TR.Land[[]T](rows))),
			F.Flow3(
				PR.FromHead[[]string](PR.Head(source)),
				F.Bind1st(decode[T], PR.Tail(source)),
				E.Map[error](
					F.Flow2(
						F.Bind1st(A.Append[T], rows),
						TR.Bounce[[]T, []T],
					),
				),
			),
		)),
	)
}
