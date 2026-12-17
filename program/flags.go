package main

import (
	"errors"
	"os"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"sync"
	"time"
)

// Noita keeps a persistent flag as a file, and safe mods may create those. That makes them the
// one channel that works for every mod. All names start with nsp_:
//
//	game to program
//	  nsp_alive_<1-9>_<burning>      changes several times a second while the game runs
//	  nsp_hit_<slot>_<strength>_<ms> one hit, deleted here once it has been read
//	  nsp_cfg_...                    the settings page, see Config.withGame
//	  nsp_estop                      emergency stop, only the game removes it
//	program to game
//	  nsp_fx_shock, nsp_fx_vibrate   exist while a command is running
const prefix = "nsp_"

// beatTimeout: no new heartbeat for this long means the game has frozen, crashed or closed.
const beatTimeout = time.Second

type State struct {
	Beat    string
	Burning bool
	Stopped bool
	Game    []int
	Hits    []Hit
}

func readFlags(dir string) (State, error) {
	var s State
	d, err := os.Open(dir)
	if err != nil {
		return s, err
	}
	names, err := d.Readdirnames(-1)
	d.Close()
	if err != nil {
		return s, err
	}
	var newest time.Time
	for _, name := range names {
		rest, ok := strings.CutPrefix(name, prefix)
		if !ok {
			continue
		}
		kind, args, _ := strings.Cut(rest, "_")
		v := numbers(args)
		switch {
		case kind == "estop":
			s.Stopped = true
		case kind == "alive" && len(v) == 2:
			// two may exist for a moment while the game swaps them
			if name > s.Beat {
				s.Beat, s.Burning = name, v[1] == 1
			}
		case kind == "hit" && len(v) == 3:
			// only count it if it is really gone, otherwise it would repeat forever
			if os.Remove(filepath.Join(dir, name)) == nil {
				s.Hits = append(s.Hits, Hit{clamp(v[1], 1, 100), v[2]})
			}
		case kind == "cfg":
			info, err := os.Stat(filepath.Join(dir, name))
			if err == nil && (s.Game == nil || info.ModTime().After(newest)) {
				s.Game, newest = v, info.ModTime()
			}
		}
	}
	return s, nil
}

func numbers(s string) []int {
	var out []int
	for _, part := range strings.Split(s, "_") {
		n, err := strconv.Atoi(part)
		if err != nil {
			return nil
		}
		out = append(out, n)
	}
	return out
}

// clearFlags removes hits and effects left over from an earlier session.
func clearFlags(dir string) {
	names, _ := filepath.Glob(filepath.Join(dir, prefix+"*"))
	for _, name := range names {
		base := filepath.Base(name)
		if strings.HasPrefix(base, prefix+"hit_") || strings.HasPrefix(base, prefix+"fx_") || strings.HasPrefix(base, prefix+"alive_") {
			os.Remove(name)
		}
	}
}

// Effects tells the game what is being applied, for the icons and the vignette.
type Effects struct {
	mu    sync.Mutex
	dir   string
	until map[string]time.Time
}

func (f *Effects) Show(op string, d time.Duration) {
	if op != "shock" && op != "vibrate" && op != "stop" {
		return
	}
	f.mu.Lock()
	defer f.mu.Unlock()
	if op == "stop" {
		return // the block that caused it has cleared the effects already
	}
	if end := time.Now().Add(d); end.After(f.until[op]) {
		if f.until == nil {
			f.until = map[string]time.Time{}
		}
		f.until[op] = end
	}
	f.sync()
}

// Update removes what has ended. With clear set it removes everything.
func (f *Effects) Update(clear bool) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if clear {
		for op := range f.until {
			f.until[op] = time.Time{}
		}
	}
	f.sync()
}

func (f *Effects) sync() {
	if f.dir == "" {
		return
	}
	for op, end := range f.until {
		path := filepath.Join(f.dir, prefix+"fx_"+op)
		if time.Now().Before(end) {
			if _, err := os.Stat(path); err != nil {
				os.WriteFile(path, []byte("noita shock plus\n"), 0o644)
			}
		} else if err := os.Remove(path); err == nil || errors.Is(err, os.ErrNotExist) {
			delete(f.until, op)
		}
	}
}

// findFlags returns Noita's flag folder, or "" if the game has never run here.
func findFlags(override string) string {
	const game = "Nolla_Games_Noita"
	var saves []string
	if override != "" {
		// accept save00 itself or the folder above it
		saves = []string{filepath.Join(override, "save00"), override}
	} else if runtime.GOOS == "windows" { // also inside Proton
		saves = []string{filepath.Join(os.Getenv("USERPROFILE"), "AppData", "LocalLow", game, "save00")}
	} else {
		home, _ := os.UserHomeDir()
		data := os.Getenv("XDG_DATA_HOME")
		if data == "" {
			data = filepath.Join(home, ".local", "share")
		}
		for _, steam := range []string{
			filepath.Join(data, "Steam"),
			filepath.Join(home, ".steam", "steam"),
			filepath.Join(home, ".var", "app", "com.valvesoftware.Steam", ".local", "share", "Steam"),
			filepath.Join(home, "snap", "steam", "common", ".local", "share", "Steam"),
		} {
			saves = append(saves, filepath.Join(steam, "steamapps", "compatdata", "881100", "pfx",
				"drive_c", "users", "steamuser", "AppData", "LocalLow", game, "save00"))
		}
	}
	for _, save := range saves {
		flags := filepath.Join(save, "persistent", "flags")
		if info, err := os.Stat(flags); err == nil && info.IsDir() {
			return flags
		}
	}
	return ""
}
