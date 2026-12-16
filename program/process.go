package main

import (
	"errors"
	"os"
	"runtime"
	"syscall"
	"time"
)

// waitForExit returns nil once the process has ended, or an error if it cannot be watched.
func waitForExit(pid int) error {
	p, err := os.FindProcess(pid)
	if err != nil {
		return err
	}
	if runtime.GOOS == "windows" { // also inside Proton
		_, err = p.Wait()
		return err
	}
	// elsewhere only child processes can be waited for
	for {
		err := p.Signal(syscall.Signal(0))
		if errors.Is(err, os.ErrProcessDone) {
			return nil
		}
		if err != nil {
			return err
		}
		time.Sleep(200 * time.Millisecond)
	}
}
