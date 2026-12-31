// Package github asks GitHub for the releases of rex-proj.
package github

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"path"
	"strings"
	"time"
)

// Releases is where GitHub has the releases of rex-proj. A test puts a server of its own there.
var Releases = "https://github.com/carlisia/rex-proj/releases"

// Latest returns the tag of the latest release. The fixed URL of a file, from, leads to the same file
// under that tag, which is to. After the repository gets another name, it leads to the fixed URL
// there first. Whether the tag is one of rex-proj is for the caller to check.
func Latest(ctx context.Context, file string) (tag, from, to string, err error) {
	fixed := "/latest/download/" + file
	from = Releases + fixed
	answer, _, err := get(ctx, from, func(next *http.Request, asked []*http.Request) error {
		if strings.HasSuffix(next.URL.Path, fixed) && len(asked) < 10 {
			return nil
		}
		return http.ErrUseLastResponse
	})
	if err != nil {
		return "", "", "", err
	}
	under, err := answer.Location()
	if err != nil {
		return "", "", "", fmt.Errorf("%s names no release; try again later", from)
	}
	return path.Base(path.Dir(under.Path)), from, under.String(), nil
}

// Fetch returns a file of a release.
func Fetch(ctx context.Context, release, name string) ([]byte, error) {
	_, data, err := get(ctx, Releases+"/download/"+release+"/"+name, nil)
	return data, err
}

// fetchLimit is how long one file may take, and fetchMost how large it may be.
const (
	fetchLimit = 10 * time.Minute
	fetchMost  = 200 << 20
)

// silenceLimit is how long a server may send nothing. A test makes it shorter.
var silenceLimit = 30 * time.Second

// heard is a reader that calls a function each time that something was read.
type heard struct {
	io.Reader
	on func()
}

func (h heard) Read(p []byte) (int, error) {
	n, err := h.Reader.Read(p)
	if n > 0 {
		h.on()
	}
	return n, err
}

// get asks for a URL, and returns the answer and what it holds. redirect is as in http.Client.
func get(ctx context.Context, from string, redirect func(*http.Request, []*http.Request) error) (*http.Response, []byte, error) {
	ctx, stop := context.WithCancelCause(ctx)
	defer stop(nil)
	silence := time.AfterFunc(silenceLimit, func() { stop(fmt.Errorf("the server sent nothing for %v", silenceLimit)) })
	defer silence.Stop()
	request, err := http.NewRequestWithContext(ctx, http.MethodGet, from, nil)
	if err != nil {
		return nil, nil, err
	}
	answer, err := (&http.Client{Timeout: fetchLimit, CheckRedirect: redirect}).Do(request)
	if on, ok := errors.AsType[*url.Error](err); ok {
		return nil, nil, fmt.Errorf("cannot reach %s: %w; check your connection and run the command again", from, on.Err)
	}
	if err != nil {
		return nil, nil, err
	}
	defer func() { _ = answer.Body.Close() }()
	if answer.StatusCode >= http.StatusBadRequest {
		return nil, nil, fmt.Errorf("%s answers %s; try again later", from, answer.Status)
	}
	silence.Reset(silenceLimit)
	data, err := io.ReadAll(io.LimitReader(heard{answer.Body, func() { silence.Reset(silenceLimit) }}, fetchMost+1))
	if err != nil {
		return nil, nil, fmt.Errorf("%s broke off: %w; check your connection and run the command again", from, err)
	}
	if len(data) > fetchMost {
		return nil, nil, fmt.Errorf("%s is larger than any rex-proj; try again later", from)
	}
	return answer, data, nil
}
