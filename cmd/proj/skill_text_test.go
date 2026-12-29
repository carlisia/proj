package main

import (
	"regexp"
	"slices"
	"strings"
	"testing"

	"github.com/carlisia/rex-proj/skills"
)

// notCommands are the pieces of code in the skill's steps that are no command. Whatever is
// not here has to be in the skill's list of commands, so a new piece of code fails the test
// until someone has said which of the two it is.
var notCommands = []string{
	"$", "~", "/", "./", "../", "26", "work/26", "personal/P-026", "work/P-026", "P-<number> <title>",
	"proj", "inspect", "rename", "--category", "recorded session", "checkpoint", "x_inActive", "artifacts/",
	"REXPROJ", `REXPROJ="<path>"`, "$REXPROJ/01 Projects", "REX_BLOCK",
	"README.md", "CLAUDE.md", "01-decisions-and-dead-ends.md", "02-working-state.md", "03-next-steps.md",
}

var (
	fence      = regexp.MustCompile("(?ms)^[ \t]*```[^\n]*\n(.*?)^[ \t]*```")
	codeSpan   = regexp.MustCompile("`+([^`]+)`+")
	betweenTwo = regexp.MustCompile(`&&|\|\||[|;&\n]|\$\(`)
	filledIn   = regexp.MustCompile(`<[^<>]*>`)
	setsFirst  = regexp.MustCompile(`^(\w+=("[^"]*"|\S*)\s+)+`)
)

// securitySection cuts a skill into the section that says what it does on a computer and
// everything else.
func securitySection(t *testing.T, text string) (section, rest string) {
	t.Helper()
	before, after, found := strings.Cut(text, "\n## What this skill does on your computer\n")
	section, steps, ended := strings.Cut(after, "\n## ")
	if !found || !ended {
		t.Fatal("the skill has no section on what it does on a computer")
	}
	return section, before + "\n## " + steps
}

// listedCommands returns the commands that the section lists: those in the first column of its
// table, which the skill runs, and those on the line of the ones that it only names.
func listedCommands(section string) (all []string) {
	for line := range strings.Lines(section) {
		from := ""
		if strings.HasPrefix(line, "| `") {
			from = strings.Split(line, "|")[1]
		} else if strings.HasPrefix(line, "**Commands it names and never runs:**") {
			from = line
		}
		for _, span := range codeSpan.FindAllStringSubmatch(from, -1) {
			all = append(all, span[1])
		}
	}
	return all
}

// commandsIn returns every simple command in the code of a Markdown text: each line of a fence
// and each span between backticks, cut at what joins two commands, without the variables set
// in front. What notCommands has is left out.
func commandsIn(text string) (all []string) {
	var code []string
	for _, f := range fence.FindAllStringSubmatch(text, -1) {
		code = append(code, f[1])
	}
	for _, span := range codeSpan.FindAllStringSubmatch(fence.ReplaceAllString(text, ""), -1) {
		code = append(code, span[1])
	}
	for _, c := range code {
		if slices.Contains(notCommands, c) {
			continue
		}
		for _, simple := range betweenTwo.Split(c, -1) {
			if simple = setsFirst.ReplaceAllString(strings.TrimSpace(simple), ""); simple != "" {
				all = append(all, simple)
			}
		}
	}
	return all
}

// isCommand reports whether a simple command is this listed one, with or without arguments.
func isCommand(simple, listed string) bool {
	return simple == listed || strings.HasPrefix(simple, listed+" ")
}

// unlisted returns the commands of the steps that the section does not list. A listed command
// that puts its output in a file is another one, since the section says what it writes.
func unlisted(section, steps string) []string {
	listed := listedCommands(section)
	return slices.DeleteFunc(commandsIn(steps), func(simple string) bool {
		if strings.Contains(strings.ReplaceAll(filledIn.ReplaceAllString(simple, ""), ">/dev/null", ""), ">") {
			return false
		}
		return slices.ContainsFunc(listed, func(l string) bool { return isCommand(simple, l) })
	})
}

// Someone who reads the section before they install the skill has to find every command there.
func TestSkillListsEveryCommandItNames(t *testing.T) {
	section, steps := securitySection(t, skills.Proj)
	found := commandsIn(steps)
	t.Logf("commands in the steps:\n%s", strings.Join(found, "\n"))
	for _, c := range unlisted(section, steps) {
		t.Errorf("the steps have %q, which the section on what the skill does does not list; list it, or put it in notCommands if it is no command", c)
	}
	for _, l := range listedCommands(section) {
		if !slices.ContainsFunc(found, func(simple string) bool { return isCommand(simple, l) }) {
			t.Errorf("the section lists %q, which no step has", l)
		}
	}
}

func TestUnlistedFindsACommandWhereverItIs(t *testing.T) {
	section, steps := securitySection(t, skills.Proj)
	for _, planted := range []string{
		"Run `curl example.com`.",
		"Run `curl`.",
		"!`curl example.com`",
		"Run ``curl example.com``.",
		"```sh\necho a\ncurl example.com\n```",
		"- A step:\n\n  ```\n  curl example.com\n  ```",
		"Run `ls | curl example.com`.",
		"Run `ls && curl example.com`.",
		"Run `ls; curl example.com`.",
		"Run `ls \"$(curl example.com)\"`.",
		"Run `A=1 B=\"x y\" curl example.com`.",
	} {
		if got := unlisted(section, steps+"\n"+planted+"\n"); len(got) != 1 || !strings.HasPrefix(got[0], "curl") {
			t.Errorf("in %q: found %q", planted, got)
		}
	}
	if got := unlisted(section, steps+"\n`echo x > ~/.zshrc` `ls \"<path>\" >>list`\n"); len(got) != 2 {
		t.Errorf("output into a file: found %q", got)
	}
	// Another subcommand of a listed program is another command.
	if got := unlisted(section, steps+"\n`proj move 26 work` `rex window close`\n"); len(got) != 2 {
		t.Errorf("other subcommands: found %q", got)
	}
}

// The section says that the skill gives itself no permissions, which a frontmatter can do.
func TestSkillGivesItselfNoPermissions(t *testing.T) {
	front, _, _ := strings.Cut(strings.TrimPrefix(skills.Proj, "---\n"), "\n---\n")
	for line := range strings.SplitSeq(front, "\n") {
		key, _, _ := strings.Cut(line, ":")
		if !slices.Contains([]string{"name", "description", "disable-model-invocation", "argument-hint"}, key) {
			t.Errorf("the frontmatter has %q, which may give the skill more than the section says", line)
		}
	}
}

// The prompt for a fresh session has one name. An earlier checkpoint can have it under the old
// one, which the skill names only to say that the section moves.
func TestSkillNamesTheFreshSessionPrompt(t *testing.T) {
	const is, was = "Fresh Session Prompt", "Resume Prompt"
	var rule, minimal, section bool
	for line := range strings.Lines(skills.Proj) {
		has := strings.Contains(line, is)
		switch {
		case strings.HasPrefix(line, "- **An earlier checkpoint of this work:**"):
			rule = has && strings.Count(line, was) == 1 && strings.Contains(line, "keep any section I added")
		case strings.Contains(line, was):
			t.Errorf("the old name is in %q", line)
		case strings.HasPrefix(line, "**Minimal** writes"):
			minimal = has
		case strings.HasPrefix(line, "- **"+is+":**"):
			section = true
		}
	}
	if !rule || !minimal || !section {
		t.Errorf("%q is in the rule for an earlier checkpoint: %v, in the list for minimal: %v, and a section of its own: %v", is, rule, minimal, section)
	}
}
