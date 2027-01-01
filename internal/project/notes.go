package project

import (
	"os"
	"path/filepath"
	"sync"
)

// Notes keeps what the README.md of each project gave, for a caller that reads the projects again
// and again, as a board does at each look. A README.md is read again only when the disk says
// that it is another file than at the last read, or was written or changed since. The zero value
// is ready, and it is safe for concurrent use.
type Notes struct {
	mu   sync.Mutex
	kept map[string]keptNote // by the path of the README.md
}

// keptNote is what a README.md gave when the disk said this of it.
type keptNote struct {
	was     stamp
	project Project
	cwd     string // as read returns it
}

// Current is the function Current, but for each README.md that is as it was at the last call:
// that one is not read again. What a project has from the disk beside its README.md is taken
// anew at each call.
func (n *Notes) Current(root string) ([]Project, error) {
	n.mu.Lock()
	defer n.mu.Unlock()
	// A project that is gone takes what was kept of it along.
	last, now := n.kept, map[string]keptNote{}
	n.kept = now
	return current(root, func(f folder) (Project, error) {
		readme := filepath.Join(f.dir, readmeName)
		// One that is off the disk is asked for and answered by the read.
		if Cloud.Missing(readme) {
			return f.load()
		}
		was, known := stampOf(readme)
		k, kept := last[readme]
		if !known || !kept || k.was != was {
			p, cwd, err := f.read()
			// A file that was written while it was read is not the one that the stamp is of.
			if after, still := stampOf(readme); err != nil || !known || !still || after != was {
				p.Cwd = p.Where(cwd)
				return p, err
			}
			k = keptNote{was, p, cwd}
		}
		now[readme] = k
		p := k.project
		p.folder, _ = os.Stat(f.dir)
		p.Cwd = p.Where(k.cwd)
		return p, nil
	})
}
