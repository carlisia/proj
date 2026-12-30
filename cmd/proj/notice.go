package main

import (
	"context"
	"fmt"
	"io"
	"os"
	"os/exec"
	"strconv"
	"strings"
	"sync"
	"syscall"
	"time"

	"github.com/carlisia/rex-proj/internal/board"
	"github.com/carlisia/rex-proj/internal/lock"
)

// oneNotifier returns give for one board at a time: the first that has a notice to give, and
// after it has closed the next that does. Every board that is up sees the same sessions, so
// without it each of them would give the same notice. The others get board.ErrNotGiven until that
// board has given theirs, so that the next one gives what it left, and the record of what was
// given keeps that one from giving any twice.
func oneNotifier(give func(board.Notice) error) func(board.Notice) error {
	var (
		mu   sync.Mutex
		turn *os.File
	)
	return func(n board.Notice) error {
		mu.Lock()
		defer mu.Unlock()
		// The lock is on a file. Once that is gone, as from a cache folder that was emptied,
		// another board can have the lock on the file that takes its place.
		if turn != nil && !inPlace(turn) {
			turn.Close()
			turn = nil
		}
		if turn == nil {
			held, err := lock.Try("notify")
			if err != nil {
				return err
			}
			turn = held
		}
		all := givenNotices()
		one, known := all[n.ID]
		if turn == nil && !one.Over {
			return board.ErrNotGiven
		}
		// One that is not over was begun by a board that has closed since. Its command goes on.
		if known {
			return nil
		}
		all[n.ID] = given{At: time.Now()}
		all.keep()
		mu.Unlock()
		err := give(n)
		mu.Lock()
		if all = givenNotices(); err != nil {
			delete(all, n.ID)
		} else {
			all[n.ID] = given{At: time.Now(), Over: true}
		}
		all.keep()
		return err
	}
}

// inPlace reports whether an open file is still the one at its path.
func inPlace(f *os.File) bool {
	held, err := f.Stat()
	if err != nil {
		return false
	}
	now, err := os.Stat(f.Name())
	return err == nil && os.SameFile(held, now)
}

// notifyLimit is how long the command of a notice may run.
const notifyLimit = 20 * time.Second

// runNotify runs the user's command for a notice, in a shell. The notice is in the command's
// environment, and not in its text, so that no word of a session reaches the shell as code.
func runNotify(command string, n board.Notice) error { return notifyWithin(notifyLimit, command, n) }

// watched runs a command, $2, in a shell of its own, and ends their process group once $1
// seconds are over, also when the board that started it is gone by then.
const watched = `(sleep "$1" & s=$!; trap 'kill $s' TERM; wait $s && kill -KILL 0) >/dev/null 2>&1 &
sh -c "$2"; code=$?; kill $!; exit $code`

// noticeText is how many bytes of what a session asks a notice's command gets at most. macOS
// starts no command whose arguments and environment take more than 1 MiB.
const noticeText = 100 << 10

func notifyWithin(limit time.Duration, command string, n board.Notice) error {
	ctx, cancel := context.WithTimeout(context.Background(), limit)
	defer cancel()
	cmd := exec.CommandContext(ctx, "sh", "-c", watched, "sh", strconv.Itoa(int(limit.Seconds())+1), command)
	endsWhole(cmd)
	// What the command says goes to a file. A pipe would break when the board quits, and end a
	// command that still has its notice to give.
	out, unsaid := os.CreateTemp("", "proj-notify-")
	if unsaid == nil {
		defer out.Close()
		_ = os.Remove(out.Name())
		cmd.Stdout, cmd.Stderr = out, out
	}
	cmd.Env = append(os.Environ(),
		"PROJ_NOTIFY_NAME="+n.Name,
		"PROJ_NOTIFY_STATE="+n.State,
		"PROJ_NOTIFY_TEXT="+strings.ToValidUTF8(n.Text[:min(len(n.Text), noticeText)], ""),
		"PROJ_NOTIFY_COUNT="+strconv.Itoa(n.Count),
	)
	err := cmd.Run()
	switch {
	case ctx.Err() != nil:
		return fmt.Errorf("notify: no answer in %s", limit)
	case err != nil && unsaid != nil:
		return fmt.Errorf("notify: %w", err)
	case err != nil:
		said, _ := io.ReadAll(io.NewSectionReader(out, 0, 4096))
		return fmt.Errorf("notify: %w: %s", err, strings.TrimSpace(string(said)))
	}
	return nil
}

// endsWhole puts a command in a process group of its own, which ends as a whole with the
// command's context: what the command started can outlive it and hold its output open.
func endsWhole(cmd *exec.Cmd) {
	cmd.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}
	cmd.Cancel = func() error { return syscall.Kill(-cmd.Process.Pid, syscall.SIGKILL) }
	cmd.WaitDelay = time.Second
}
