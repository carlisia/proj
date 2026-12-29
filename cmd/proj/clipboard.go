package main

import (
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"strings"
	"time"
)

// clipboardLimit is how long pbcopy may take.
const clipboardLimit = 5 * time.Second

// toClipboard puts text on the clipboard of a Mac. Its error has none of the text.
func toClipboard(text string) error {
	ctx, cancel := context.WithTimeout(context.Background(), clipboardLimit)
	defer cancel()
	cmd := exec.CommandContext(ctx, "pbcopy")
	endsWhole(cmd)
	cmd.Stdin = strings.NewReader(text)
	cmd.Env = append(os.Environ(), "LC_ALL=en_US.UTF-8") // pbcopy reads text in the encoding of the locale
	switch err := cmd.Run(); {
	case ctx.Err() != nil:
		return errors.New("not copied: pbcopy did not answer")
	case err != nil:
		return fmt.Errorf("not copied: pbcopy: %w", err)
	}
	return nil
}
