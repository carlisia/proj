package github

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

// serve answers in the place of GitHub, and shortens how long that may send nothing.
func serve(t *testing.T, silence time.Duration, answer http.HandlerFunc) {
	t.Helper()
	server := httptest.NewServer(answer)
	was, limit := Releases, silenceLimit
	t.Cleanup(func() {
		server.Close()
		Releases, silenceLimit = was, limit
	})
	Releases, silenceLimit = server.URL, silence
}

// A connection can stay open with nothing coming through it, as on the network of a hotel or
// after the computer slept.
func TestGivesUpOnAServerThatFallsSilent(t *testing.T) {
	for name, half := range map[string]bool{"before the answer": false, "in the middle of a file": true} {
		t.Run(name, func(t *testing.T) {
			done := make(chan struct{})
			serve(t, 100*time.Millisecond, func(w http.ResponseWriter, _ *http.Request) {
				if half {
					w.Header().Set("Content-Length", "100")
					_, _ = w.Write([]byte("half"))
					w.(http.Flusher).Flush()
				}
				<-done
			})
			t.Cleanup(func() { close(done) })
			_, _, _, latest := Latest(t.Context(), "checksums.txt")
			_, fetched := Fetch(t.Context(), "v0.3.0", "checksums.txt")
			for asked, err := range map[string]error{"Latest": latest, "Fetch": fetched} {
				if err == nil || !strings.Contains(err.Error(), "sent nothing for 100ms") || !strings.Contains(err.Error(), "check your connection") {
					t.Errorf("%s: %v", asked, err)
				}
			}
		})
	}
}

// A file that comes slowly is no silence.
func TestWaitsForASlowFile(t *testing.T) {
	serve(t, 500*time.Millisecond, func(w http.ResponseWriter, _ *http.Request) {
		for range 8 {
			_, _ = w.Write([]byte("x"))
			w.(http.Flusher).Flush()
			time.Sleep(100 * time.Millisecond)
		}
	})
	if data, err := Fetch(t.Context(), "v0.3.0", "checksums.txt"); err != nil || string(data) != "xxxxxxxx" {
		t.Errorf("got %q, %v", data, err)
	}
}
