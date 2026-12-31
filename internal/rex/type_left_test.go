package rex

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// answers puts a rex command first on the path that answers each call of a talk: the process of a
// pane, its screen with an empty prompt, and what is written there. An answer is a line of a shell
// script.
func answers(t *testing.T, process, write string) {
	t.Helper()
	const line = `\u2500\u2500\u2500\u2500\u2500\u2500\u2500\u2500\u2500\u2500`
	script := `#!/bin/sh
while read -r line; do
  case $line in
  *'"method":"process"'*) ` + process + ` ;;
  *'"method":"format"'*) printf '%s\n' '{"found":{"content":"` + line + `\r\n\u276f\u00a0\r\n` + line + `"}}' ;;
  *'"method":"write"'*) ` + write + ` ;;
  *) echo '{"found":{}}' ;;
  esac
done
`
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "rex"), []byte(script), 0o755); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", dir+string(os.PathListSeparator)+os.Getenv("PATH"))
	was := callLimit
	callLimit = time.Second
	t.Cleanup(func() { callLimit = was })
}

// Where Rex stops answering once the message is on its way, the error says that some of it may be in
// the prompt. It does not where nothing was typed.
func TestTypeSaysWhatMayBeLeft(t *testing.T) {
	const left = `; look whether some of "/proj 26" is left in its prompt`
	const hangs = "exec sleep 30"
	inFront := fmt.Sprintf(`echo '{"found":{"foreground":{"pid":%d}}}'`, os.Getpid())
	for name, tt := range map[string]struct {
		process, write, want string
	}{
		"as it types":     {inFront, hangs, "rex api: no answer in 1s" + left},
		"before it types": {hangs, hangs, "rex api: no answer in 1s"},
	} {
		t.Run(name, func(t *testing.T) {
			answers(t, tt.process, tt.write)
			if err := Type(OpenSession{Pane: "p", PID: os.Getpid()}, "/proj 26"); err == nil || err.Error() != tt.want {
				t.Errorf("typing says %v, want %s", err, tt.want)
			}
		})
	}
}

// Where Rex does not say which program has the keys, that is not taken for another program: CloseTab
// closes such a tab.
func TestPromptWhereRexDoesNotSayWhoHasTheKeys(t *testing.T) {
	answers(t, `echo '{"found":{}}'`, "exit 1")
	if _, err := Prompt(OpenSession{Pane: "p", PID: os.Getpid()}); err == nil || errors.Is(err, ErrAway) || !strings.Contains(err.Error(), "cannot be read") {
		t.Errorf("reading the prompt says %v", err)
	}
}
