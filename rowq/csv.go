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
	P "github.com/IBM/fp-go/v2/predicate"
	TR "github.com/IBM/fp-go/v2/tailrec"

	predord "github.com/dictyBase/fp-go-loom/predicate/ord"
)

const bom = "\xef\xbb\xbf"

type batch[T any] = TR.Trampoline[[]T, []T]

var (
	isEOF       = F.Bind2nd(errors.Is, io.EOF)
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

// recoverEOF maps io.EOF from the reader to fallback while keeping
// every other error intact. A decoder can also report EOF, which
// must remain a conversion failure.
func recoverEOF[A any](
	fallback A,
	err error,
) IOE.IOEither[error, A] {
	return F.Pipe2(
		err,
		O.FromPredicate(isEOF),
		O.Fold(
			F.Constant(IOE.Left[A](err)),
			F.Constant1[error](IOE.Of[error](fallback)),
		),
	)
}

// ReadCSV returns a lazy file read. Each run opens path, decodes
// the rows into memory and closes the file. Column names match
// exported fields or csv tags exactly. Use csv:"-" to skip a field.
// An error discards partial rows and preserves the path and cause.
func ReadCSV[T any](
	path string,
	opts ...Option,
) IOE.IOEither[error, []T] {
	return F.Pipe4(
		opts,
		configure,
		F.Bind1of2(decodeReader[T, *os.File]),
		IOEF.Read[[]T](IOEF.Open(path)),
		IOE.MapLeft[[]T](FPERR.OnError("%s", path)),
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
			F.Bind1st(recoverEOF[[]byte], A.Empty[byte]()),
		),
		IOE.Map[error](F.Flow2(B.ToString, bomLength)),
		IOE.Chain(IOE.Eitherize1(r.Discard)),
		IOE.MapTo[error, int](r),
	)
}

func headerWidth(cfg config) int {
	return F.Pipe2(cfg, headers.Get, A.Size[string])
}

// readerFor sets the record width explicitly for headerless
// data. Otherwise encoding/csv infers it from the header.
func readerFor(cfg config, src *bufio.Reader) *csv.Reader {
	delim := comma.Get(cfg)
	cmt := comment.Get(cfg)
	cols := headerWidth(cfg)
	return F.Pipe4(
		io.Reader(src),
		csv.NewReader,
		separator.Set(delim),
		prefix.Set(cmt),
		width.Set(cols),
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

// decodeReader configures a fresh parser for each input stream.
func decodeReader[T any, R io.Reader](
	cfg config,
	src R,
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
		IOE.ChainEitherK(F.Bind1st(compile[T], r.FieldPos)),
		IOE.Chain(F.Bind1st(scan[T], r)),
	)
}

// readRow reads and decodes one CSV record, returning None at EOF.
func readRow[T any](
	r *csv.Reader,
	dec rowDecoder[T],
) IOE.IOEither[error, O.Option[T]] {
	return F.Pipe4(
		r.Read,
		IOE.TryCatchError[[]string],
		IOE.Map[error](O.Some[[]string]),
		IOE.OrElse(
			F.Bind1st(
				recoverEOF[O.Option[[]string]],
				O.None[[]string](),
			),
		),
		IOE.ChainEitherK(O.Fold(
			F.Constant(E.Of[error](O.None[T]())),
			F.Flow2(dec, E.Map[error](O.Some[T])),
		)),
	)
}

// scan reads one record per step in constant stack space.
func scan[T any](
	r *csv.Reader,
	dec rowDecoder[T],
) IOE.IOEither[error, []T] {
	return F.Pipe2(
		A.Empty[T](),
		IOE.TailRec(F.Bind1st(next[T], readRow(r, dec))),
		IOE.MapLeft[[]T](FPERR.OnError("CSV data")),
	)
}

// next distinguishes an empty input from an invalid record.
func next[T any](
	row IOE.IOEither[error, O.Option[T]],
	rows []T,
) IOE.IOEither[error, batch[T]] {
	return F.Pipe1(
		row,
		IOE.Map[error](O.Fold(
			F.Constant(TR.Land[[]T](rows)),
			F.Flow2(
				F.Bind1st(A.Append[T], rows),
				TR.Bounce[[]T, []T],
			),
		)),
	)
}
