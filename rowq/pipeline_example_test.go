package rowq_test

import (
	"strconv"

	A "github.com/IBM/fp-go/v2/array"
	E "github.com/IBM/fp-go/v2/either"
	F "github.com/IBM/fp-go/v2/function"
	IO "github.com/IBM/fp-go/v2/io"
	IOE "github.com/IBM/fp-go/v2/ioeither"
	ORD "github.com/IBM/fp-go/v2/ord"
	P "github.com/IBM/fp-go/v2/predicate"

	ioeutils "github.com/dictyBase/fp-go-loom/ioeitherutils"
	MO "github.com/dictyBase/fp-go-loom/matchopt"
	predord "github.com/dictyBase/fp-go-loom/predicate/ord"
	Q "github.com/dictyBase/fp-go-loom/rowq"
	"github.com/dictyBase/fp-go-loom/strutils"
)

type geneCount = Q.Frequency[string]

func countedGene(f geneCount) string { return f.Value }
func geneTotal(f geneCount) int      { return f.Count }

var (
	atLeast = ORD.Geq(predord.IntOrd)

	earlyPaper = F.Flow2(
		pmid,
		predord.IntBetweenInclusive(101, 104),
	)
	earlyIDA = F.Pipe1(isIDA, P.And(earlyPaper))

	isShared = F.Flow2(geneTotal, atLeast(2))
	tier     = MO.Match("unknown", A.From(
		MO.Const(isShared, "shared"),
		MO.Default(F.Constant1[geneCount]("single")),
	))

	countText = F.Flow2(geneTotal, strconv.Itoa)
	countLine = F.Pipe1(
		A.From(countedGene, countText),
		strutils.ConcatFields[geneCount](strutils.Label),
	)
)

func Example_predicateFilter() {
	F.Pipe3(
		Q.ReadCSV[annotation](annotations),
		IOE.Map[error](
			F.Flow2(A.Filter(earlyIDA), A.Map(gene)),
		),
		printResult[[]string],
		IO.Run[string],
	)
	// Output:
	// [sadA carA]
}

func Example_matchoptTiers() {
	F.Pipe3(
		Q.ReadCSV[annotation](annotations),
		IOE.Map[error](F.Flow2(
			Q.Frequencies(gene),
			Q.CollectBy(tier, countedGene),
		)),
		printResult[map[string][]string],
		IO.Run[string],
	)
	// Output:
	// map[shared:[sadA acaA] single:[carA]]
}

func Example_strutilsReport() {
	F.Pipe3(
		Q.ReadCSV[annotation](annotations),
		IOE.Map[error](F.Flow3(
			Q.Frequencies(gene),
			A.Map(countLine),
			strutils.JoinLines,
		)),
		printResult[string],
		IO.Run[string],
	)
	// Output:
	// sadA: 2
	// acaA: 2
	// carA: 1
}

func Example_toEither() {
	F.Pipe5(
		Q.ReadCSV[annotation](annotations),
		IOE.Map[error](Q.CountBy(evidence)),
		ioeutils.ToEither[error, map[string]int],
		E.Fold(error.Error, display[map[string]int]),
		IO.Printf[string]("%s\n"),
		IO.Run[string],
	)
	// Output:
	// map[IDA:3 IMP:2]
}
