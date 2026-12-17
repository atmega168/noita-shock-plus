//go:build nogui

// Built with -tags nogui, the program has no window. Tests use this, so they need no graphics
// libraries.
package main

import (
	"context"
	"errors"
)

func runWindow(context.Context, string) error { return errors.New("built without a window") }
