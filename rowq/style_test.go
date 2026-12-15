package rowq_test

import (
	"testing"

	"github.com/dictyBase/fp-go-loom/loomcheck"
	PC "github.com/dictyBase/fp-go-loom/pipelinecheck"
)

// TestFunctionalStyle keeps future row queries under loom's own checks.
func TestFunctionalStyle(t *testing.T) {
	t.Parallel()
	loomcheck.Require(t, loomcheck.Config{})
	PC.RequireNoImperativeLoop(t, PC.Config{})
	PC.RequireNoImperativeBranch(t, PC.Config{})
	PC.RequireNoDirectApply(t, PC.Config{})
	PC.RequireNoPopulatedStruct(t, PC.Config{})
	PC.RequireNoLocalPipeClosure(t, PC.Config{})
	PC.RequireNoFlap(t, PC.Config{})
	PC.RequireNoBoolExpr(t, PC.Config{})
	PC.RequireNoNewPipe(t, PC.Config{})
	PC.RequireNoRedundantFold(t, PC.Config{})
	PC.RequireNoIfErrInTryCatch(t, PC.Config{})
	PC.RequireNoNonRawTryCatchCallback(t, PC.Config{})
	PC.RequireTrivialDelegate(t, PC.Config{})
}
