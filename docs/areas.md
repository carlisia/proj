# Areas

`proj` is a board for the Rex terminal that shows a person's projects and their open Claude Code sessions side by side. An area is a part of it that one builder can change through files that no other area edits; the words for what the board shows are those of [GLOSSARY.md](../GLOSSARY.md).

## Areas

| Area | Owns | Tests | Check |
| --- | --- | --- | --- |
| List | `internal/board/list*` | `internal/board/list*_test.go`, `internal/board/model_test.go` | `go test -race ./internal/board/` |
| Detail | `internal/board/detail*`, `internal/board/said*` | `internal/board/detail*_test.go`, `internal/board/said*_test.go` | `go test -race ./internal/board/` |
| Projects view | `internal/board/projects*`, `internal/board/card*` | `internal/board/projects*_test.go`, `internal/board/order_test.go` | `go test -race ./internal/board/` |
| Header | `internal/board/header*`, `internal/board/filter*` | `internal/board/header*_test.go` | `go test -race ./internal/board/` |
| Transcript reader | `internal/claude/` | in its folder | `go test -race ./internal/claude/` |
| Rex | `internal/rex/` | in its folder | `go test -race ./internal/rex/` |
| Project store | `internal/project/` | in its folder | `go test -race ./internal/project/` |
| Worker store | `internal/worker/` | in its folder | `go test -race ./internal/worker/` |
| Locks | `internal/lock/` | in its folder | `go test -race ./internal/lock/` |
| Commands | `cmd/proj/`, `skills/proj/` | in its folder | `go test -race ./cmd/proj/` |
| Shared | `internal/board/` less the files of the four areas above (`:!internal/board/list*`, `:!internal/board/model_test.go`, `:!internal/board/detail*`, `:!internal/board/said*`, `:!internal/board/projects*`, `:!internal/board/card*`, `:!internal/board/order_test.go`, `:!internal/board/header*`, `:!internal/board/filter*`), `go.mod`, `go.sum`, `GLOSSARY.md`, `CLAUDE.md`, `LICENSE`, `docs/`, `assets/`, `scripts/`, `.github/`, `.gitignore`, `.golangci.yml`, `.goreleaser.yaml` | `internal/board/*_test.go`, less the same | `go vet ./... && go test -race ./...` |
| Documents | `README.md`, `CHANGELOG.md` | | |

## Seams

| Seam | Where | Contract |
| --- | --- | --- |
| What the board is given | `board.Options` in `internal/board/board.go`, which `boardCmd` fills in `cmd/proj/board.go` | Through these fields the board reads the projects, the look, the transcripts and the limits, opens a project and gives a notice; a field may be left nil, and its comment says what the board does then. An error of `Load` or of `Sessions` is told in the footer until the next call succeeds, and the board goes on with what it has. A new field changes the seam, and so does another meaning for one. |
| What the board writes | `Project.SetStatus` and `Project.SetRank`, called in `internal/board/projects.go`; the seen file, in `internal/board/seen.go` | These are all that the board itself writes to disk: the status and the rank of a card that the user moved, into the project's `README.md`, and what the user has looked at and cleared, into `Options.SeenFile` under a lock. Anything more that the board writes changes the seam. |
| What the readers return | `rex.OpenSession`, `rex.Worker`, `claude.Activity`, `claude.Commit`, `claude.Step`, `claude.Limits`, `claude.Limit`, `project.Project` | The zero value of a field means "not known", and the board draws without it. A new fact is a new field, and it changes the seam: the field is declared first, alone; filling it is the reader's work and showing it is the work of the area that shows it. |
| Exported names | `cmd/proj` imports every package; `board` imports `claude`, `lock`, `project` and `rex`; `rex` imports `claude` and `lock`; `project` and `worker` import `lock`; `claude` and `lock` import none of them | A package uses another through its exported names alone, and only the command knows `worker`: the board has the workers of a session as `rex.OpenSession.Workers`. What an exported name takes, returns or means holds for every package that uses it, and to change that for a name another package uses changes the seam. |
| The model | The `model` struct and the messages in `internal/board/board.go` | Every area of the board is a set of methods on this one value, and keeps what it must remember between two keys in fields of it. A new field or message is a line in `board.go`, and changes the seam. |
| The open session | `session` in `internal/board/session.go`, which `newSession` makes and `m.joined` joins to the projects; `m.sessions` in `board.go` | All that the list, the detail and a card tell of an open session is in this one value: what draws a session takes it, and looks nothing up. The board makes its sessions at each look, and joins them to the projects again when those change. A new fact to tell of a session changes the seam: it is a field of `session`, filled where the value is made, that lands first; showing it is then the work of the area that shows it. |
| States | `state`, its constants and the table `states` in `internal/board/state.go`; `rex.OpenSession.State` | A state is a constant of the type `state` and a line of `states`, which has its badge, its hue, its group in the list, the button of its card and its label in the detail; `TestEveryStateHasItsTraits` holds the lines to each other. Its word is the one `rex.OpenSession.State` has, with the empty word for no report and the board's own `commit`, and the seen file keeps a hash over it. A new state changes the seam, and so does another word for one. An area that does more for one state than the table tells names the constant, as the filters do in `filter.go`. |
| Names in the board | Every file of `internal/board/`, the tests too | The package is one namespace: a name is declared once in it, and two files that each declare it do not build. The areas call each other's names, such as `m.place`, `m.listWidth`, `m.chosenRow`, `modelText`, `m.renderDetail`, `m.beat` and `m.headerHeight`; what such a name takes, returns or means holds for every area that calls it, and to change that changes the seam. |
| Sizes | `render` and `bodyHeight` in `internal/board/view.go`, `headerHeight` in `header.go`, `listWidth` in `list.go`, `detailWidth` and `renderDetail` in `detail.go` | `render` puts the header over the view that is up and the footer under it, and that view has `bodyHeight` lines. The list and the projects view take the size of the board from the model; `renderDetail` is given a width and a height and returns that many lines for the selected session, so the detail's tests draw it alone in a size of their own. Another height for the header, or another share of the width, changes the seam. |
| Keys | `internal/board/keys.go`: the names of the keys, `keyNames`, the help lines `projectsKeys`, `listKeys` and `findKeys`, `press` and `areaKey`; `listKey` in `list.go`, `projectsKey` in `projects.go`, and `detailKeys` in `detail.go` | A key has one name, a constant on a line of its own, and an entry of its own in the help line of each view that names it. `press` gives a key its name and hands it through `areaKey` to the area whose view is up, `listKey` or `projectsKey`, and does itself what a key means in both views. A new key changes the seam with its line in `keys.go`; what it does is then a case in the function of the area that owns it. |
| Worlds of the tests | `internal/board/helpers_test.go` | The tests of every area of the board build on `newBoard`, `update` and `press`, and those of the list and of the shared files on the sessions of `listLook` and `listBoard`: to change what these make changes the seam, and the tests of other areas with it. The detail's tests have the world of `detail_world_test.go`, which only `frame_detail_test.go` also draws with. |
| Dependencies | `go.mod`, `go.sum` | The repository is one module, so a dependency that is added or raised is added or raised for every area, and changes the seam. `go.sum` is written by the `go` command and by nothing else. |
| Documents | `README.md`, `CHANGELOG.md` | A change edits neither. It leaves a note beside its patch, and the two are written from the notes once the changes are put together, as [releasing.md](releasing.md) says. |

## Rules

1. **A lane edits only the files of its area.** When it finds that it must edit another file, it stops and says which one, and why.
2. **A change where areas meet is named up front and lands first.** That is a change to a Shared file, or one that a seam's contract calls a change of the seam. It is named before the lanes start, and every lane starts from a base that has it.
3. **No lane edits the Documents, `README.md` and `CHANGELOG.md`.** A lane leaves a note, as [releasing.md](releasing.md) says.
