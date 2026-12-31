package sessions

import (
	"go/parser"
	"go/token"
	"io/fs"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
)

// integrations are the packages that each talk to one program from outside, by their folders.
var integrations = []string{"amp", "claude", "codex", "rex"}

// No integration imports another one, in its tests neither: what needs two of them is a package that
// imports both, as this one does.
func TestNoIntegrationImportsAnother(t *testing.T) {
	const internal = "github.com/carlisia/rex-proj/internal/"
	for _, name := range integrations {
		files := 0
		err := filepath.WalkDir(filepath.Join("..", name), func(path string, _ fs.DirEntry, err error) error {
			if err != nil || filepath.Ext(path) != ".go" {
				return err
			}
			files++
			file, err := parser.ParseFile(token.NewFileSet(), path, nil, parser.ImportsOnly)
			if err != nil {
				return err
			}
			for _, spec := range file.Imports {
				imported, err := strconv.Unquote(spec.Path.Value)
				if err != nil {
					return err
				}
				for _, other := range integrations {
					if other != name && strings.HasPrefix(imported+"/", internal+other+"/") {
						t.Errorf("%s imports %s", path, imported)
					}
				}
			}
			return nil
		})
		if err != nil || files == 0 {
			t.Errorf("%s: read %d files, %v", name, files, err)
		}
	}
}
