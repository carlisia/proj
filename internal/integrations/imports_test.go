// Package integrations has a folder for each program or service from outside that rex-proj talks to.
package integrations

import (
	"go/parser"
	"go/token"
	"io/fs"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
)

const (
	module = "github.com/carlisia/rex-proj/"
	within = "internal/integrations/"
)

// Every folder with Go files in this one is an integration. None imports another one, in its tests
// neither, and none of the packages that they share does: what needs two of them is a package outside
// that imports both, as internal/sessions does.
func TestNoIntegrationImportsAnother(t *testing.T) {
	shared := map[string]bool{}
	var check func(pkg string) (files int)
	check = func(pkg string) int {
		files, err := filepath.Glob(filepath.Join("../..", pkg, "*.go"))
		if err != nil {
			t.Fatal(err)
		}
		for _, path := range files {
			file, err := parser.ParseFile(token.NewFileSet(), path, nil, parser.ImportsOnly)
			if err != nil {
				t.Fatal(err)
			}
			for _, spec := range file.Imports {
				imported, err := strconv.Unquote(spec.Path.Value)
				if err != nil {
					t.Fatal(err)
				}
				other, ours := strings.CutPrefix(imported, module)
				switch {
				case !ours || other == pkg:
				case strings.HasPrefix(other, within):
					t.Errorf("%s imports %s", path, other)
				case !shared[other]:
					shared[other] = true
					check(other)
				}
			}
		}
		return len(files)
	}
	found := 0
	err := filepath.WalkDir(".", func(dir string, entry fs.DirEntry, err error) error {
		if err != nil || !entry.IsDir() || dir == "." {
			return err
		}
		if check(within+filepath.ToSlash(dir)) > 0 {
			found++
		}
		return nil
	})
	if err != nil || found == 0 {
		t.Errorf("found %d integrations, %v", found, err)
	}
}
