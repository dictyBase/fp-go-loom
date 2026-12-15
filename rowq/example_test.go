package rowq_test

import (
	"fmt"

	A "github.com/IBM/fp-go/v2/array"
	F "github.com/IBM/fp-go/v2/function"
	IO "github.com/IBM/fp-go/v2/io"
	IOE "github.com/IBM/fp-go/v2/ioeither"
	O "github.com/IBM/fp-go/v2/option"
	T "github.com/IBM/fp-go/v2/tuple"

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
