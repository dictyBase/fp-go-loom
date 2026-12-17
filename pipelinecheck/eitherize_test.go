package pipelinecheck

import (
	"testing"

	"github.com/stretchr/testify/require"
)

//nolint:funlen // table keeps eitherizable cases readable together.
func TestNoEitherizableTryCatch(t *testing.T) {
	cases := []struct {
		name string
		src  string
		want int
	}{
		{
			name: "single stdlib call is eitherizable",
			src: `package testpkg
import (
	"os"
	IOE "github.com/IBM/fp-go/v2/ioeither"
)
func bad(path string) IOE.IOEither[error, *os.File] {
	return IOE.TryCatchError(func() (*os.File, error) {
		return os.OpenFile(path, os.O_APPEND, 0o600)
	})
}`,
			want: 1,
		},
		{
			name: "method call on a client is clean",
			src: `package testpkg
import (
	"io"
	IOE "github.com/IBM/fp-go/v2/ioeither"
)
type Store struct{}
func (Store) OpenObject(key string) (io.ReadCloser, error) { return nil, nil }
func good(store Store, key string) IOE.IOEither[error, io.ReadCloser] {
	return IOE.TryCatchError(func() (io.ReadCloser, error) {
		return store.OpenObject(key)
	})
}`,
			want: 0,
		},
		{
			name: "two result statement is clean",
			src: `package testpkg
import (
	"os"
	IOE "github.com/IBM/fp-go/v2/ioeither"
)
func good(path string) IOE.IOEither[error, string] {
	return IOE.TryCatchError(func() (string, error) {
		return path, os.Remove(path)
	})
}`,
			want: 0,
		},
		{
			name: "local function call is clean",
			src: `package testpkg
import IOE "github.com/IBM/fp-go/v2/ioeither"
func fetch() (string, error) { return "", nil }
func good() IOE.IOEither[error, string] {
	return IOE.TryCatchError(func() (string, error) {
		return fetch()
	})
}`,
			want: 0,
		},
		{
			name: "third party package call is clean",
			src: `package testpkg
import (
	"database/sql"
	"github.com/example/driver"
	IOE "github.com/IBM/fp-go/v2/ioeither"
)
func good(name string) IOE.IOEither[error, *sql.DB] {
	return IOE.TryCatchError(func() (*sql.DB, error) {
		return driver.Open(name)
	})
}`,
			want: 0,
		},
		{
			name: "multi statement body is clean",
			src: `package testpkg
import (
	"os"
	IOE "github.com/IBM/fp-go/v2/ioeither"
)
func good(path string) IOE.IOEither[error, *os.File] {
	return IOE.TryCatchError(func() (*os.File, error) {
		full := path + ".log"
		return os.Create(full)
	})
}`,
			want: 0,
		},
		{
			name: "aliased stdlib import is eitherizable",
			src: `package testpkg
import (
	goos "os"
	IOE "github.com/IBM/fp-go/v2/ioeither"
)
func bad(path string) IOE.IOEither[error, *goos.File] {
	return IOE.TryCatchError(func() (*goos.File, error) {
		return goos.Open(path)
	})
}`,
			want: 1,
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			fset, f := parse(t, tc.src)
			got := checkNoEitherizableTryCatch(
				fset, f, ioeitherAliases(f),
				DefaultAllowEitherizableTryCatchDirective,
			)
			require.Len(t, got, tc.want)
		})
	}
}

func TestNoEitherizableTryCatchMessage(t *testing.T) {
	src := `package testpkg
import (
	"os"
	IOE "github.com/IBM/fp-go/v2/ioeither"
)
func bad(path string) IOE.IOEither[error, *os.File] {
	return IOE.TryCatchError(func() (*os.File, error) {
		return os.OpenFile(path, os.O_APPEND, 0o600)
	})
}`
	fset, f := parse(t, src)
	got := checkNoEitherizableTryCatch(
		fset, f, ioeitherAliases(f),
		DefaultAllowEitherizableTryCatchDirective,
	)
	require.Len(t, got, 1)
	require.Contains(
		t,
		got[0].Message,
		"IOE.Eitherize3(os.OpenFile)",
	)
	require.Equal(t, "bad", got[0].Function)
}

func TestNoEitherizableTryCatchDirective(t *testing.T) {
	src := `package testpkg
import (
	"os"
	IOE "github.com/IBM/fp-go/v2/ioeither"
)
// fp-go:allow-eitherizable-trycatch flags differ per call site
func good(path string) IOE.IOEither[error, *os.File] {
	return IOE.TryCatchError(func() (*os.File, error) {
		return os.OpenFile(path, os.O_APPEND, 0o600)
	})
}`
	fset, f := parse(t, src)
	got := checkNoEitherizableTryCatch(
		fset, f, ioeitherAliases(f),
		DefaultAllowEitherizableTryCatchDirective,
	)
	require.Empty(t, got)
}

func TestNoEitherizableTryCatchDirectiveNeedsReason(
	t *testing.T,
) {
	src := `package testpkg
import (
	"os"
	IOE "github.com/IBM/fp-go/v2/ioeither"
)
// fp-go:allow-eitherizable-trycatch
func bad(path string) IOE.IOEither[error, *os.File] {
	return IOE.TryCatchError(func() (*os.File, error) {
		return os.Open(path)
	})
}`
	fset, f := parse(t, src)
	got := checkNoEitherizableTryCatch(
		fset, f, ioeitherAliases(f),
		DefaultAllowEitherizableTryCatchDirective,
	)
	require.NotEmpty(t, got)
}
