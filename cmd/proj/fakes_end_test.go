package main

import (
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"
	"testing"
	"time"
)

// A fake that waits for its test ends too when that test is killed, as one that ran out of time is.
func TestFakesEndWithTheirTest(t *testing.T) {
	self, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	for test, file := range map[string]string{ // the file has the process ID of the fake
		"TestOpenWhileRexIsSlow":    "asked",
		"TestWorkerRunGetsOneCtrlC": "told",
	} {
		t.Run(test, func(t *testing.T) {
			tmp := t.TempDir() // the killed test leaves its folders there
			t.Setenv("TMPDIR", tmp)
			t.Setenv("GOTMPDIR", tmp) // which goes before TMPDIR where it is set
			fake := 0
			// A test that was through before its fake was seen runs again.
			for start := time.Now(); fake == 0; {
				if time.Since(start) > 30*time.Second {
					t.Fatal("its fake was never seen")
				}
				cmd := exec.Command(self, "-test.run=^"+test+"$")
				if err := cmd.Start(); err != nil {
					t.Fatal(err)
				}
				ended := make(chan struct{})
				go func() {
					defer close(ended)
					_ = cmd.Wait()
				}()
				for over := false; fake == 0 && !over; {
					select {
					case <-ended:
						over = true
					default:
						if found, _ := filepath.Glob(filepath.Join(tmp, "*", "*", file)); len(found) > 0 {
							said, _ := os.ReadFile(found[0])
							id, _, _ := strings.Cut(strings.TrimSpace(string(said)), " ")
							fake, _ = strconv.Atoi(id)
						}
						time.Sleep(time.Millisecond)
					}
				}
				_ = cmd.Process.Kill()
				<-ended
			}
			for start := time.Now(); !errors.Is(syscall.Kill(fake, 0), syscall.ESRCH); time.Sleep(10 * time.Millisecond) {
				if time.Since(start) > 10*time.Second {
					_ = syscall.Kill(fake, syscall.SIGKILL)
					t.Fatalf("its fake, process %d, goes on without it", fake)
				}
			}
		})
	}
}
