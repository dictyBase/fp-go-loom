package rowq_test

import (
	"strings"
	"testing"

	"github.com/dictyBase/fp-go-loom/loomcheck"
	PC "github.com/dictyBase/fp-go-loom/pipelinecheck"
)

// TestFunctionalStyle keeps future row queries under loom's own checks.
func TestFunctionalStyle(t *testing.T) {
	t.Parallel()
	cfg := PC.Config{
		IsEntrypoint: func(name string) bool {
			return strings.HasPrefix(name, "run") ||
				strings.HasPrefix(name, "Run")
		},
		RequirePointFreeSeed:      true,
		RequirePointFreeBranching: true,
		RequireTrivialDelegate:    true,
	}
	loomcheck.Require(t, loomcheck.Config{})
	PC.Require(t, cfg)
	PC.RequireBareIf(t, cfg)
	PC.RequireSafePrintf(t, cfg)
	PC.RequireNoHandRolledFileJoinInArrayMap(t, cfg)
	PC.RequireNoImperativeLoop(t, cfg)
	PC.RequireNoImperativeBranch(t, cfg)
	PC.RequireNoDirectApply(t, cfg)
	PC.RequireNoPopulatedStruct(t, cfg)
	PC.RequireNoLocalPipeClosure(t, cfg)
	PC.RequireNoFlap(t, cfg)
	PC.RequireNoBoolExpr(t, cfg)
	PC.RequireNoNewPipe(t, cfg)
	PC.RequireNoRedundantFold(t, cfg)
	PC.RequireNoIfErrInTryCatch(t, cfg)
	PC.RequireNoNonRawTryCatchCallback(t, cfg)
	PC.RequireTrivialDelegate(t, cfg)
}
