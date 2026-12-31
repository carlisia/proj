package claude

import (
	"slices"
	"testing"
)

func TestDirsIn(t *testing.T) {
	t.Setenv("HOME", "/home/me")
	for name, tt := range map[string]struct {
		command string
		want    []string
	}{
		"sh, right before":           {"R=/a; git -C $R status", []string{"/a"}},
		"sh, before the command":     {"R=/a git -C $R status", []string{"/a"}},
		"sh, on a line of its own":   {"R=/a\ngit -C ${R} status", []string{"/a"}},
		"sh, export":                 {"export R=/a && cd $R", []string{"/a"}},
		"sh, two at once":            {"A=/a B=/b\ngit -C $A log; git -C $B log", []string{"/a", "/b"}},
		"sh, two at once, exported":  {"export A=/a B=/b; cd $A; cd $B", []string{"/a", "/b"}},
		"sh, in braces":              {"{ R=/a; git -C $R log; }", []string{"/a"}},
		"fish":                       {"set r /a\ngit -C $r status", []string{"/a"}},
		"fish, with flags":           {"set -l --export r /a; and git -C $r status", []string{"/a"}},
		"fish, in a block":           {"begin; set -gx r /a\n  git -C $r status; end", []string{"/a"}},
		"fish, after or":             {"set -q r; or set r /a; cd $r", []string{"/a"}},
		"fish, asked about later":    {"set r /a; set -q r; and cd $r", []string{"/a"}},
		"over two lines":             {"set r \\\n  /a\ngit -C \\\n  $r status", []string{"/a"}},
		"from others":                {"set c ~/code; set r $c/a; git -C $r/b status", []string{"/home/me/code/a/b"}},
		"from HOME":                  {"R=$HOME/a; S=${HOME}/b; cd $R; cd $S", []string{"/home/me/a", "/home/me/b"}},
		"in double quotes":           {`R="$HOME/a b"; git -C "$R/c" status`, []string{"/home/me/a b/c"}},
		"in single quotes":           {`R='/a b'; git -C "$R" status`, []string{"/a b"}},
		"quotes in the middle":       {`R=/a; cd $R/"b c"/d`, []string{"/a/b c/d"}},
		"a space after a backslash":  {`cd /a\ b`, []string{"/a b"}},
		"a relative one":             {"R=../side; git -C $R status", []string{"/side"}},
		"a later value":              {"R=/a; cd $R; R=/b; cd $R", []string{"/a", "/b"}},
		"a value after its use":      {"cd $R; R=/a", nil},
		"no variable":                {"cd /a; git -C 'b c' log", []string{"/a", "/a/b c"}},
		"after a cd":                 {"cd ~/a && git log && cd ../b && git log", []string{"/home/me/a", "/home/me/b"}},
		"git -C moves nobody":        {"git -C /a log; git -C ../b log", []string{"/a", "/b"}},
		"after a cd in brackets":     {"(cd /a && (cd b; ls) && git -C c log); git -C d log", []string{"/a", "/a/b", "/a/c", "/work/d"}},
		"brackets in a title":        {"cd /a && git commit -m 'fix(b): It :)' && git -C c log", []string{"/a", "/a/c"}},
		"back again":                 {"cd /a; cd -; git -C b log; cd /c; git -C d log", []string{"/a", "/c", "/c/d"}},
		"a cd in a message":          {"cd /a && git commit -m 'docs: Say where cd goes' && git -C ../b log", []string{"/a", "/b"}},
		"a cd in a comment":          {"cd /a # then cd into it, or don't\ngit -C b log", []string{"/a", "/a/b"}},
		"a comment after a value":    {"set r /a # the repository\ngit -C $r log", []string{"/a"}},
		"no comment":                 {"cd /a#b; git -C '/a #b' log; cd \"/c\"", []string{"/a#b", "/a #b", "/c"}},
		"in the quotes of another":   {"fish -c 'true; cd /a; ls'", []string{"/a"}},
		"after a cd to who knows":    {"cd $R && git -C b log", nil},
		"not given":                  {"git -C $R status; cd ${S}/a", nil},
		"empty":                      {"R=/a; R=; cd $R/b", nil},
		"a default":                  {"cd ${R:-/a}", nil},
		"single quotes keep it":      {"R=/a; S='$R/b'; cd $S", []string{"/work/$R/b"}},
		"the output of a command":    {"R=/a; R=$(pwd); cd $R; R=`pwd`; cd $R; cd \"$(pwd)\"", nil},
		"its output in fish":         {"set r /a; set r (pwd); cd $r; set r /a/(pwd); cd $r; set r /a (pwd); cd $r", nil},
		"arithmetic":                 {"R=/a; R=$((1 + 2)); cd $R", nil},
		"a glob":                     {"R=/a/*; cd $R; set r /a/?; cd $r; cd /a/[bc]; cd /a/{b,c}", nil},
		"a list in fish":             {"set r /a /b; cd $r; set r /a; set -a r /b; cd $r; set r /a; cd $r[1]", nil},
		"a list in sh":               {"R=/a; R=(/a /b); cd $R", nil},
		"more added":                 {"R=/a; R+=/b; cd $R", nil},
		"taken away":                 {"set r /a; set -e r; cd $r", nil},
		"the variable of a loop":     {"r=/a; for r in /b /c; do git -C $r log; done", nil},
		"from one that is not known": {"set r $c/a; cd $r", nil},
		"an argument that looks so":  {"R=/a; echo R=/b S=/c; cd $R; cd $S", []string{"/a"}},
	} {
		if got := dirsIn(tt.command, "/work"); !slices.Equal(got, tt.want) {
			t.Errorf("%s: %q goes to %q, want %q", name, tt.command, got, tt.want)
		}
	}
}

// A variable holds in the command, and in the fenced block, that gives it a value.
func TestVariablesHoldInTheirBlock(t *testing.T) {
	fence := "```"
	var c content
	c.Text = "R=/a\n" + fence + "sh\nS=/b; cd $R; cd $S\n" + fence + "\ncd $S\n" + fence + "\ncd $S; cd /c\n" + fence + "\n"
	if got := c.dirs("/work"); !slices.Equal(got, []string{"/b", "/c"}) {
		t.Errorf("the message goes to %q", got)
	}
	c = content{}
	c.Input.FilePath = "/it's $x/*/a.md"
	if got := c.dirs("/work"); !slices.Equal(got, []string{"/it's $x/*"}) {
		t.Errorf("the file is in %q", got)
	}
}
