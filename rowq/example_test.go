package rowq_test

import (
	"errors"
	"fmt"

	A "github.com/IBM/fp-go/v2/array"
	E "github.com/IBM/fp-go/v2/either"
	F "github.com/IBM/fp-go/v2/function"
	IO "github.com/IBM/fp-go/v2/io"
	IOE "github.com/IBM/fp-go/v2/ioeither"
	O "github.com/IBM/fp-go/v2/option"
	R "github.com/IBM/fp-go/v2/record"
	T "github.com/IBM/fp-go/v2/tuple"

	ioeutils "github.com/dictyBase/fp-go-loom/ioeitherutils"
	predord "github.com/dictyBase/fp-go-loom/predicate/ord"
	Q "github.com/dictyBase/fp-go-loom/rowq"
)

const (
	annotations  = "testdata/annotations.csv"
	publications = "testdata/publications.csv"
)

type annotation struct {
	ID       int    `csv:"id"`
	Gene     string `csv:"gene"`
	Term     string `csv:"term"`
	Evidence string `csv:"evidence"`
	PMID     int    `csv:"pmid"`
}

type publication struct {
	PMID  int    `csv:"pmid"`
	Title string `csv:"title"`
}

func gene(a annotation) string     { return a.Gene }
func term(a annotation) string     { return a.Term }
func evidence(a annotation) string { return a.Evidence }
func pmid(a annotation) int        { return a.PMID }
func paperID(p publication) int    { return p.PMID }

var isIDA = F.Flow2(evidence, predord.StrEq("IDA"))

func display[T any](value T) string { return fmt.Sprint(value) }

// printResult formats either outcome before writing it once.
func printResult[T any](
	result IOE.IOEither[error, T],
) IO.IO[string] {
	return F.Pipe3(
		result,
		IOE.Map[error](display[T]),
		IOE.GetOrElseOf(error.Error),
		IO.Chain(IO.Printf[string]("%s\n")),
	)
}

func ExampleReadCSV() {
	F.Pipe3(
		Q.ReadCSV[annotation](annotations),
		IOE.Map[error](
			F.Flow2(A.Filter(isIDA), Q.CollectBy(gene, term)),
		),
		printResult[map[string][]string],
		IO.Run[string],
	)
	// Output:
	// map[acaA:[T5] carA:[T4] sadA:[T1]]
}

func ExampleDistinctBy() {
	F.Pipe3(
		Q.ReadCSV[annotation](annotations),
		IOE.Map[error](
			F.Flow3(
				Q.OrderBy(Q.Desc(pmid)),
				Q.DistinctBy(gene),
				A.Map(pmid),
			),
		),
		printResult[[]int],
		IO.Run[string],
	)
	// Output:
	// [105 104 103]
}

type (
	tables    = T.Tuple2[[]annotation, []publication]
	citation  = Q.Joined[annotation, publication]
	reference = Q.Joined[annotation, O.Option[publication]]
)

// sampleTables keeps both CSV reads in the same error channel.
func sampleTables() IOE.IOEither[error, tables] {
	return IOE.SequenceT2(
		Q.ReadCSV[annotation](annotations),
		Q.ReadCSV[publication](publications),
	)
}

func title(m citation) string { return m.Right.Title }

// titles preserves citation order even when the papers are shuffled.
func titles(rows []annotation, papers []publication) []string {
	return F.Pipe2(
		rows,
		Q.InnerJoin(papers, pmid, paperID),
		A.Map(title),
	)
}

func ExampleInnerJoin() {
	F.Pipe3(
		sampleTables(),
		IOE.Map[error](T.Tupled2(titles)),
		printResult[[]string],
		IO.Run[string],
	)
	// Output:
	// [Study A Study B Study C Study E]
}

func paper(m reference) O.Option[publication] { return m.Right }

func cited(
	m reference,
) int {
	return m.Left.PMID
}

var missing = F.Flow2(paper, O.IsNone[publication])

// missingIDs checks each publication identifier once.
func missingIDs(rows []annotation, papers []publication) []int {
	return F.Pipe4(
		rows,
		Q.DistinctBy(pmid),
		Q.LeftJoin(papers, pmid, paperID),
		A.Filter(missing),
		A.Map(cited),
	)
}

func ExampleLeftJoin() {
	F.Pipe3(
		sampleTables(),
		IOE.Map[error](T.Tupled2(missingIDs)),
		printResult[[]int],
		IO.Run[string],
	)
	// Output:
	// [104]
}

const (
	strains = "testdata/strains.tsv"
	badPMID = "testdata/bad-pmid.csv"
)

type strain struct {
	ID      string `csv:"id"`
	Gene    string `csv:"gene"`
	Passage *int   `csv:"passage"`
}

type pmidCell struct {
	Gene string `csv:"gene"`
	PMID int    `csv:"pmid"`
}

func strainID(s strain) string      { return s.ID }
func passage(s strain) *int         { return s.Passage }
func annotationID(a annotation) int { return a.ID }

// latest keeps the newest publication per group.
func latest(newest int, a annotation) int {
	return max(newest, pmid(a))
}

var unknownPassage = F.Flow3(
	passage,
	O.FromNillable2[int],
	O.IsNone[int],
)

func ExampleWithHeaders() {
	F.Pipe3(
		Q.ReadCSV[strain](
			strains,
			Q.WithHeaders("id", "gene", "passage"),
			Q.WithDelimiter('\t'),
			Q.WithComment('#'),
			Q.WithNullValues("NA"),
		),
		IOE.Map[error](
			F.Flow2(A.Filter(unknownPassage), A.Map(strainID)),
		),
		printResult[[]string],
		IO.Run[string],
	)
	// Output:
	// [DBS0350002 DBS0350003]
}

// cellPlace names the failed cell or keeps the error text.
func cellPlace(err error) string {
	return F.Pipe3(
		err,
		O.FromValidation(asCellError),
		O.Map(describeCell),
		O.GetOrElse(err.Error),
	)
}

// asCellError adapts errors.As to a validation function.
func asCellError(err error) (*Q.CellError, bool) {
	var cell *Q.CellError
	found := errors.As(err, &cell)
	return cell, found
}

func describeCell(c *Q.CellError) string {
	return fmt.Sprintf(
		"line %d, column %d (%s): %v",
		c.Line, c.Column, c.Name, c.Err,
	)
}

func ExampleCellError() {
	F.Pipe5(
		Q.ReadCSV[pmidCell](badPMID, Q.AllowExtraColumns()),
		IOE.Map[error](A.Size[pmidCell]),
		ioeutils.ToEither[error, int],
		E.Fold(cellPlace, display[int]),
		IO.Printf[string]("%s\n"),
		IO.Run[string],
	)
	// Output:
	// line 3, column 3 (pmid): strconv.ParseInt: parsing "n/a": invalid syntax
}

func ExampleGroupBy() {
	F.Pipe3(
		Q.ReadCSV[annotation](annotations),
		IOE.Map[error](F.Flow2(
			Q.GroupBy(evidence),
			R.Map[string](A.Map(annotationID)),
		)),
		printResult[map[string][]int],
		IO.Run[string],
	)
	// Output:
	// map[IDA:[1 4 5] IMP:[2 3]]
}

func ExampleCountBy() {
	F.Pipe3(
		Q.ReadCSV[annotation](annotations),
		IOE.Map[error](Q.CountBy(evidence)),
		printResult[map[string]int],
		IO.Run[string],
	)
	// Output:
	// map[IDA:3 IMP:2]
}

func ExampleFoldBy() {
	F.Pipe3(
		Q.ReadCSV[annotation](annotations),
		IOE.Map[error](
			Q.FoldBy(gene, F.Constant(0), latest),
		),
		printResult[map[string]int],
		IO.Run[string],
	)
	// Output:
	// map[acaA:105 carA:104 sadA:103]
}

func ExampleFrequencies() {
	F.Pipe3(
		Q.ReadCSV[annotation](annotations),
		IOE.Map[error](Q.Frequencies(gene)),
		printResult[[]Q.Frequency[string]],
		IO.Run[string],
	)
	// Output:
	// [{sadA 2} {acaA 2} {carA 1}]
}

func ExampleOrderBy() {
	F.Pipe3(
		Q.ReadCSV[annotation](annotations),
		IOE.Map[error](F.Flow3(
			Q.OrderBy(Q.Asc(gene), Q.Desc(pmid)),
			Q.Take[annotation](3),
			A.Map(annotationID),
		)),
		printResult[[]int],
		IO.Run[string],
	)
	// Output:
	// [5 2 4]
}
