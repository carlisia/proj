package main

import (
	"fmt"

	"github.com/carlisia/rex-proj/internal/integrations/macos/clipboard"
)

// toClipboard puts text on the clipboard of a Mac. Its error has none of the text.
func toClipboard(text string) error {
	if err := clipboard.Copy(text); err != nil {
		return fmt.Errorf("not copied: %w", err)
	}
	return nil
}
