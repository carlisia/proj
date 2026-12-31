// Package clipboard puts text on the clipboard of a Mac.
package clipboard

import (
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"strings"
	"time"

	"github.com/carlisia/rex-proj/internal/process"
)

// limit is how long pbcopy may take.
const limit = 5 * time.Second

// Copy puts text on the clipboard. Its error has none of the text.
func Copy(text string) error {
	ctx, cancel := context.WithTimeout(context.Background(), limit)
	defer cancel()
	cmd := exec.CommandContext(ctx, "pbcopy")
	process.EndsWhole(cmd)
	cmd.Stdin = strings.NewReader(text)
	cmd.Env = append(os.Environ(), "LC_ALL=en_US.UTF-8") // pbcopy reads text in the encoding of the locale
	switch err := cmd.Run(); {
	case ctx.Err() != nil:
		return errors.New("pbcopy did not answer")
	case err != nil:
		return fmt.Errorf("pbcopy: %w", err)
	}
	return nil
}
