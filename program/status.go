package main

import (
	"strings"
	"sync"
)

// status is what the window shows about the running program.
var status = &Status{}

type Status struct {
	mu       sync.Mutex
	found    bool // Noita's save folder
	alive    bool
	stopped  bool
	lines    []string
	onChange func()
}

const statusLines = 8

func (s *Status) update(f func(*Status)) {
	s.mu.Lock()
	f(s)
	notify := s.onChange
	s.mu.Unlock()
	if notify != nil {
		notify()
	}
}

// Write receives log output, so the window can show the latest lines.
func (s *Status) Write(p []byte) (int, error) {
	text := strings.TrimRight(string(p), "\n")
	s.update(func(s *Status) {
		for _, line := range strings.Split(text, "\n") {
			// drop the date, keep the time
			if len(line) > 11 && line[4] == '/' && line[10] == ' ' {
				line = line[11:]
			}
			s.lines = append(s.lines, line)
		}
		if len(s.lines) > statusLines {
			s.lines = s.lines[len(s.lines)-statusLines:]
		}
	})
	return len(p), nil
}

func (s *Status) snapshot() (found, alive, stopped bool, lines []string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.found, s.alive, s.stopped, append([]string(nil), s.lines...)
}
