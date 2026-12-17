// Noita Shock Plus reads events from the Noita mod and sends them to PiShock and OpenShock.
package main

import (
	"context"
	"flag"
	"fmt"
	"io"
	"log"
	"net"
	"os"
	"os/signal"
	"path/filepath"
	"reflect"
	"syscall"
	"time"
)

// Set by build.sh, from the tag when GitHub builds a release.
var version = "dev"

// Taken by the running copy, so that a second one can tell and leave.
const instanceAddr = "127.0.0.1:47168"

// Started by the mod, the program quits together with Noita. This is only the fallback if
// Noita's process cannot be watched.
const idleExit = 5 * time.Minute

func logf(format string, args ...any) { log.Printf(format, args...) }

func main() {
	exe, _ := os.Executable()
	folder := filepath.Dir(exe)
	configPath := flag.String("config", filepath.Join(folder, "config.json"), "config file")
	auto := flag.Bool("auto", false, "started by the mod: quit when the game has closed")
	pid := flag.Int("pid", 0, "quit when this process ends")
	test := flag.Bool("test", false, "send one gentle vibration to every service that is set up, then quit")
	flag.Parse()

	if !*test {
		lock, err := net.Listen("tcp", instanceAddr)
		if err != nil {
			fmt.Println("Noita Shock Plus is already running.")
			return
		}
		defer lock.Close()
	}
	// the log never contains keys or tokens
	if f, err := os.Create(filepath.Join(folder, "noita-shock-plus.log")); err == nil {
		log.SetOutput(io.MultiWriter(f, os.Stdout))
		if *auto { // hidden, there may be no working stdout
			log.SetOutput(f)
		}
	}
	logf("Noita Shock Plus %s, settings in %s", version, *configPath)

	if *test {
		os.Exit(runTest(*configPath))
	}
	ctx, cancel := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer cancel()
	if *pid != 0 {
		go func() {
			if err := waitForExit(*pid); err != nil {
				logf("Cannot watch Noita's process: %v", err)
				return
			}
			logf("Noita has closed")
			cancel()
		}()
	}
	run(ctx, *configPath, *auto)
}

func runTest(path string) int {
	cfg, err := loadConfig(path)
	if err != nil {
		logf("config.json: %v", err)
		return 1
	}
	code, tried := 0, 0
	try := func(ready error, out Output) {
		if ready != nil {
			logf("%s: skipped, %v", out.Name(), ready)
			return
		}
		tried++
		if err := out.Send(context.Background(), &Command{"vibrate", 20, 500}); err != nil {
			logf("%s: %v", out.Name(), err)
			code = 1
			return
		}
		logf("%s: accepted, the shocker should have vibrated", out.Name())
	}
	try(cfg.piShockReady(), newPiShock(cfg))
	try(cfg.openShockReady(), newOpenShock(cfg))
	if tried == 0 {
		code = 1
	}
	return code
}

func run(ctx context.Context, configPath string, auto bool) {
	var (
		file, cfg  *Config
		fileTime   time.Time
		nextReload time.Time
		game       []int
		beat       string
		lastBeat   time.Time
		started    = time.Now()
		alive      bool
		stopped    bool
		waiting    bool
		fx         = &Effects{}
		runners    = []*Runner{piShockRunner(fx), openShockRunner(fx)}
	)
	runCtx, stopRunners := context.WithCancel(context.Background())
	defer stopRunners()
	for _, r := range runners {
		go r.Run(runCtx)
	}
	post := func(in Input, hits []Hit) {
		if cfg != nil {
			for _, r := range runners {
				r.Post(cfg, in, hits)
			}
		}
		fx.Update(in.Blocked)
	}

	for t := time.NewTicker(tick); ; {
		select {
		case <-ctx.Done():
			logf("Closing")
			post(Input{Blocked: true}, nil)
			time.Sleep(700 * time.Millisecond) // lets a stop go out
			return
		case <-t.C:
		}
		now := time.Now()

		if now.After(nextReload) {
			nextReload = now.Add(time.Second)
			info, err := os.Stat(configPath)
			if err != nil || !info.ModTime().Equal(fileTime) {
				if c, err := loadConfig(configPath); err != nil {
					logf("config.json: %v", err)
				} else {
					file, cfg = c, c.withGame(game)
				}
				if info, err = os.Stat(configPath); err == nil {
					fileTime = info.ModTime()
				}
			}
			if file != nil && fx.dir == "" {
				if dir := findFlags(file.NoitaSave); dir != "" {
					logf("Watching %s", dir)
					clearFlags(dir)
					fx.mu.Lock()
					fx.dir = dir
					fx.mu.Unlock()
				} else if !waiting {
					waiting = true
					logf("Noita's save folder was not found. Start the game once, or set noita_save in config.json.")
				}
			}
		}
		if auto && now.Sub(lastBeat) > idleExit && now.Sub(started) > idleExit {
			logf("Noita has been gone for a while")
			return
		}
		if fx.dir == "" || file == nil {
			continue
		}

		s, err := readFlags(fx.dir)
		if err != nil {
			logf("Reading flags: %v", err)
			post(Input{Blocked: true}, nil)
			continue
		}
		if !reflect.DeepEqual(s.Game, game) && s.Game != nil {
			game = s.Game
			cfg = file.withGame(game)
		}
		if s.Beat != "" && s.Beat != beat {
			lastBeat = now
		}
		beat = s.Beat
		if was := alive; was != (now.Sub(lastBeat) < beatTimeout) {
			alive = !was
			if alive {
				logf("Noita is running")
			} else {
				logf("Noita stopped responding or was closed, nothing more will be sent")
			}
		}
		if s.Stopped != stopped {
			stopped = s.Stopped
			if stopped {
				logf("EMERGENCY STOP")
			} else {
				logf("Emergency stop lifted")
			}
		}
		post(Input{Burning: s.Burning, Blocked: stopped || !alive}, s.Hits)
	}
}
