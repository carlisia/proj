package claude

import (
	"bytes"
	"errors"
	"fmt"
	"io"
	"os"
	"slices"
)

// Message returns the latest message of a session whole and as Claude wrote it, for the message that
// Activity has line by line. It reads the transcript for it each time.
func Message(session string) (string, error) {
	path, err := transcript(session)
	if err != nil {
		return "", err
	}
	f, err := os.Open(path)
	if err != nil {
		return "", fmt.Errorf("read the last message: %w", err)
	}
	defer f.Close()
	info, err := f.Stat()
	if err != nil {
		return "", fmt.Errorf("read the last message: %w", err)
	}
	for length := int64(1 << 18); ; length *= 4 {
		start := max(0, info.Size()-length)
		tail := make([]byte, info.Size()-start)
		if _, err := f.ReadAt(tail, start); err != nil && !errors.Is(err, io.EOF) {
			return "", fmt.Errorf("read the last message: %w", err)
		}
		if start > 0 {
			_, tail, _ = bytes.Cut(tail, []byte("\n")) // the first line is most likely cut
		}
		for len(tail) > 0 {
			i := bytes.LastIndexByte(tail, '\n')
			e, ok := readEntry(tail[i+1:])
			tail = tail[:max(0, i)]
			if !ok {
				continue
			}
			for _, c := range slices.Backward(e.Message.Content) {
				if c.Type == "text" && c.step().Text != "" {
					return c.Text, nil
				}
			}
		}
		if start == 0 {
			return "", errors.New("this session has no last message")
		}
	}
}
