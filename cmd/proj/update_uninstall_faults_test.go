package main

import (
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/carlisia/rex-proj/internal/lock"
	"github.com/carlisia/rex-proj/internal/worker"
)

// A connection can stay open with nothing coming through it, as on the network of a hotel or
// after the computer slept.
func TestUpdateGivesUpOnAServerThatFallsSilent(t *testing.T) {
	for name, half := range map[string]bool{"before the answer": false, "in the middle of a file": true} {
		t.Run(name, func(t *testing.T) {
			_, file := updateWorld(t, "v0.2.0")
			was, done := textOf(t, file), make(chan struct{})
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				if half {
					w.Header().Set("Content-Length", "100")
					_, _ = w.Write([]byte("half"))
					w.(http.Flusher).Flush()
				}
				<-done
			}))
			defer server.Close()
			defer close(done)
			releases = server.URL
			defer func(limit time.Duration) { silenceLimit = limit }(silenceLimit)
			silenceLimit = 100 * time.Millisecond
			_, err := updated()
			if err == nil {
				t.Fatal("no error")
			}
			for _, says := range []string{"sent nothing for 100ms", "check your connection", "nothing was changed: " + file + " is still v0.2.0"} {
				if !strings.Contains(err.Error(), says) {
					t.Errorf("%v\nwant it to say %q", err, says)
				}
			}
			if textOf(t, file) != was {
				t.Error("the program was changed")
			}
			alone(t, file)
		})
	}
}

// A file that comes slowly is no silence.
func TestUpdateWaitsForASlowFile(t *testing.T) {
	updateWorld(t, "v0.2.0")
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		for range 8 {
			_, _ = w.Write([]byte("x"))
			w.(http.Flusher).Flush()
			time.Sleep(100 * time.Millisecond)
		}
	}))
	defer server.Close()
	releases = server.URL
	defer func(limit time.Duration) { silenceLimit = limit }(silenceLimit)
	silenceLimit = 500 * time.Millisecond
	if data, err := fetch(t.Context(), "v0.3.0", checksums); err != nil || string(data) != "xxxxxxxx" {
		t.Errorf("got %q, %v", data, err)
	}
}

// GitHub leads the addresses of a repository that got another name to the new ones.
func TestUpdateFollowsARepositoryToItsNewName(t *testing.T) {
	hub, file := updateWorld(t, "v0.2.0")
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if rest, old := strings.CutPrefix(r.URL.Path, "/old/"); old {
			http.Redirect(w, r, "/new/"+rest, http.StatusMovedPermanently)
			return
		}
		http.StripPrefix("/new", http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if strings.HasPrefix(r.URL.Path, "/latest/") {
				http.Redirect(w, r, "/new/download/"+hub.latest+"/"+filepath.Base(r.URL.Path), http.StatusFound)
				return
			}
			hub.ServeHTTP(w, r)
		})).ServeHTTP(w, r)
	}))
	defer server.Close()
	releases = server.URL + "/old"
	out, err := updated()
	if err != nil || !strings.Contains(out, "updated: "+file+" from v0.2.0 to v0.3.0\n") {
		t.Errorf("%q, %v", out, err)
	}
}

func TestUpdateLeavesAProgramThatIsNoLongerTheOneItStartedFrom(t *testing.T) {
	for name, meanwhile := range map[string]func(file string) error{
		"built from a checkout": func(file string) error {
			if err := os.WriteFile(file+".new", []byte("a build"), 0o755); err != nil {
				return err
			}
			return os.Rename(file+".new", file)
		},
		"written in place": func(file string) error { return os.WriteFile(file, []byte("a build"), 0o755) },
		"removed":          os.Remove,
	} {
		t.Run(name, func(t *testing.T) {
			hub, file := updateWorld(t, "v0.2.0")
			var is string
			hub.arrived = func() {
				if err := meanwhile(file); err != nil {
					t.Error(err)
				}
				is = tree(t, filepath.Dir(file))
			}
			out, err := updated()
			if err == nil || !strings.Contains(err.Error(), file+" was replaced or removed meanwhile") || strings.Contains(err.Error(), "still") {
				t.Errorf("%q, %v", out, err)
			}
			data, readErr := os.ReadFile(file)
			if name == "removed" && !os.IsNotExist(readErr) || name != "removed" && string(data) != "a build" {
				t.Errorf("the program is %.20q, %v; the folder was %s", data, readErr, is)
			}
		})
	}
}

// Every run that fails after it kept the skill finds the same text again.
func TestUpdateKeepsOneCopyOfASkill(t *testing.T) {
	skillPlace(t)
	if _, err := skill("setup"); err != nil {
		t.Fatal(err)
	}
	s, err := findSkill()
	if err != nil {
		t.Fatal(err)
	}
	s.text += "mine\n"
	first, err := s.keep()
	if err != nil {
		t.Fatal(err)
	}
	time.Sleep(2 * time.Millisecond) // the name has the time in it
	if again, err := s.keep(); err != nil || again != first {
		t.Errorf("kept in %s, %v; want %s", again, err, first)
	}
	s.text += "more\n"
	if other, err := s.keep(); err != nil || other == first || textOf(t, other) != s.text {
		t.Errorf("another text is kept in %s, %v", other, err)
	}
}

// typing answers yes, and has something happen while uninstall asks.
type typing struct{ meanwhile func() }

func (a typing) Read(p []byte) (int, error) {
	a.meanwhile()
	return copy(p, "y\n"), nil
}

// asked runs "proj uninstall" for someone who says yes after something else happened.
func (w *installed) asked(meanwhile func()) (string, error) {
	onTerminal = func() bool { return true }
	var out strings.Builder
	err := uninstall(typing{meanwhile}, &out, false, false)
	return out.String(), err
}

func TestUninstallWaitsForAnUpdate(t *testing.T) {
	w := uninstallWorld(t)
	turn, err := lock.Try("update")
	if err != nil || turn == nil {
		t.Fatal(turn, err)
	}
	half := filepath.Join(filepath.Dir(w.program), newName+"1")
	put(t, half, "half")
	out, err := w.run("", "--yes")
	if err == nil || !strings.Contains(err.Error(), "nothing was removed: a proj update or another proj uninstall runs") {
		t.Errorf("%q, %v", out, err)
	}
	w.wantLeft("cache", "program", "skill")
	if !onDisk(t, half) {
		t.Error("the file of the update that runs is gone")
	}
	turn.Close()
	if out, err := w.run("", "--yes"); err != nil {
		t.Errorf("%q, %v", out, err)
	}
	w.wantLeft()
}

func TestUninstallRemovesWhatIsWrittenWhileItAsks(t *testing.T) {
	w := uninstallWorld(t)
	out, err := w.asked(func() {
		store, err := worker.Open()
		if err != nil {
			t.Error(err)
		}
		if err := store.Put(worker.Worker{ID: "late", Until: time.Now().Add(time.Hour)}); err != nil {
			t.Error(err)
		}
	})
	if err != nil {
		t.Errorf("%q, %v", out, err)
	}
	w.wantLeft()
}

// The program stays to finish the job when a command keeps something while the files go.
func TestUninstallSaysWhatIsWrittenWhileItRemoves(t *testing.T) {
	w := uninstallWorld(t)
	kept, err := findKept()
	if err != nil {
		t.Fatal(err)
	}
	put(t, filepath.Join(w.cache, "workers", strings.Repeat("0b", 16)+".json"), "{}")
	var out strings.Builder
	if err := kept.remove(&out); err == nil || !strings.Contains(err.Error(), "another proj command wrote 1 file to "+w.cache+" meanwhile") {
		t.Errorf("%q, %v", out.String(), err)
	}
}

func TestUninstallAsksAgainWhenTheSkillChangesWhileItAsks(t *testing.T) {
	w := uninstallWorld(t)
	file := filepath.Join(w.skillDir, "SKILL.md")
	out, err := w.asked(func() { put(t, file, textOf(t, file)+"mine\n") })
	if err == nil || !strings.Contains(err.Error(), "nothing was removed: "+w.skillDir+" changed") {
		t.Errorf("%q, %v", out, err)
	}
	w.wantLeft("cache", "program", "skill")
	if !strings.HasSuffix(textOf(t, file), "mine\n") {
		t.Error("the change is gone")
	}
}

// Another program can remove a file first, also the program itself.
func TestUninstallTakesAProgramThatIsGoneForRemoved(t *testing.T) {
	w := uninstallWorld(t)
	calls := 0
	boards = func() ([]int, error) {
		if calls++; calls == 2 { // the last look before the program goes
			if err := os.Remove(w.program); err != nil {
				t.Error(err)
			}
		}
		return nil, nil
	}
	if out, err := w.run("", "--yes"); err != nil {
		t.Errorf("%q, %v", out, err)
	}
	w.wantLeft()
}

// The disk of a Mac takes P-001 and p-001 for one folder, however REXPROJ spells it.
func TestUninstallKnowsTheProjectsByAnotherSpelling(t *testing.T) {
	w := uninstallWorld(t)
	other := filepath.Join(w.home, "WORK")
	if _, err := os.Stat(other); err != nil {
		t.Skip("this disk tells upper case from lower case")
	}
	t.Setenv("REXPROJ", other)
	program := filepath.Join(w.workspace, "P-001 x", "proj")
	put(t, program, "program")
	executable = func() (string, error) { return program, nil }
	out, err := w.run("", "--yes")
	if err != nil || !strings.Contains(out, program+", the program, since it is among your projects") || !onDisk(t, program) {
		t.Errorf("%q, %v", out, err)
	}
	if !inProjects(filepath.Join(other, "not there", "x")) || inProjects(w.home) || inProjects(w.workspace+"-2") {
		t.Error("a path is among the projects when a folder over it is the workspace, there or not")
	}
}
