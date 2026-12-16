package main

import (
	"os"
	"os/exec"
	"testing"
	"time"
)

func TestWaitForExit(t *testing.T) {
	if os.Getenv("NSP_SLEEP") != "" { // the process that is watched
		time.Sleep(time.Second)
		return
	}
	exe, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	c := exec.Command(exe, "-test.run=TestWaitForExit")
	c.Env = append(os.Environ(), "NSP_SLEEP=1")
	if err := c.Start(); err != nil {
		t.Fatal(err)
	}
	go c.Wait()
	start := time.Now()
	if err := waitForExit(c.Process.Pid); err != nil {
		t.Fatal(err)
	}
	if d := time.Since(start); d < 500*time.Millisecond || d > 5*time.Second {
		t.Fatal("returned after", d)
	}
}
