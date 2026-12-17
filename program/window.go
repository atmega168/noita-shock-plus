//go:build !nogui

package main

import (
	"context"
	"embed"
	"errors"
	"fmt"
	"io/fs"
	"log/slog"
	"strings"
	"time"

	"github.com/wailsapp/wails/v3/pkg/application"
)

// The window is a Wails app with one plain HTML page (frontend/index.html, no build step). The page
// calls the Settings methods below by name. Saving writes config.json, which the running program
// reloads within a second.

//go:embed frontend
var frontend embed.FS

// Device is one shocker in the window.
type Device struct {
	Service string `json:"service"` // "pishock" or "openshock"
	ID      string `json:"id"`      // shocker ID, or the PiShock share code if Share is set
	Name    string `json:"name"`
	Share   bool   `json:"share"`
	On      bool   `json:"on"`
}

// Form is everything the window edits.
type Form struct {
	PiShockUsername string   `json:"pishockUsername"`
	PiShockKey      string   `json:"pishockKey"`
	OpenShockToken  string   `json:"openshockToken"`
	OpenShockURL    string   `json:"openshockUrl"`
	Devices         []Device `json:"devices"`
	Notice          string   `json:"notice,omitempty"` // a problem to show when the window opens
}

// StatusView is the status line and the latest log lines.
type StatusView struct {
	Text  string   `json:"text"`
	Level string   `json:"level"` // ok, wait, warn or alarm
	Lines []string `json:"lines"`
}

// Settings is the service the page calls.
type Settings struct{ configPath string }

func (s *Settings) Load() (Form, error) {
	cfg, err := loadConfig(s.configPath)
	if err != nil {
		return Form{}, fmt.Errorf("config.json: %w", err)
	}
	notice := ""
	if err := loadSecrets(cfg); err != nil {
		notice = err.Error()
	}
	f := Form{
		Notice:          notice,
		PiShockUsername: cfg.PiShock.Username,
		PiShockKey:      cfg.PiShock.APIKey,
		OpenShockToken:  cfg.OpenShock.Token,
		OpenShockURL:    cfg.OpenShock.URL,
		Devices:         []Device{},
	}
	for _, code := range cfg.PiShock.ShareCodes {
		f.Devices = append(f.Devices, Device{Service: "pishock", ID: code, Name: cfg.PiShock.Names[code], Share: true, On: true})
	}
	for _, id := range cfg.OpenShock.ShockerIDs {
		f.Devices = append(f.Devices, Device{Service: "openshock", ID: id, Name: cfg.OpenShock.Names[id], On: true})
	}
	return f, nil
}

// AddShareCode checks a PiShock share code and returns it as a device, named as on PiShock.
func (s *Settings) AddShareCode(f Form, code string) (Device, error) {
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()
	cfg, err := s.config(f)
	if err != nil {
		return Device{}, err
	}
	name, err := piShockShareInfo(ctx, piShockBase(cfg), f.PiShockUsername, f.PiShockKey, code)
	if err != nil {
		return Device{}, err
	}
	return Device{Service: "pishock", ID: strings.TrimSpace(code), Name: name, Share: true, On: true}, nil
}

// FindOpenShock lists the OpenShock devices the token can use. The page merges them into its list.
func (s *Settings) FindOpenShock(f Form) ([]Device, error) {
	if strings.TrimSpace(f.OpenShockToken) == "" {
		return nil, errors.New("enter the API token")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()
	found, err := listOpenShock(ctx, serverURL(f), f.OpenShockToken)
	if err != nil {
		return nil, err
	}
	out := []Device{}
	for _, d := range found {
		out = append(out, Device{Service: "openshock", ID: d.ID, Name: d.Name})
	}
	return out, nil
}

func serverURL(f Form) string {
	if u := strings.TrimSpace(f.OpenShockURL); u != "" {
		return u
	}
	return defaultConfig().OpenShock.URL
}

// config returns config.json with the form applied.
func (s *Settings) config(f Form) (*Config, error) {
	cfg, err := loadConfig(s.configPath)
	if err != nil {
		return nil, fmt.Errorf("config.json: %w", err)
	}
	applyForm(cfg, f)
	return cfg, nil
}

func applyForm(cfg *Config, f Form) {
	cfg.PiShock.Username = strings.TrimSpace(f.PiShockUsername)
	cfg.PiShock.APIKey = strings.TrimSpace(f.PiShockKey)
	cfg.OpenShock.Token = strings.TrimSpace(f.OpenShockToken)
	cfg.OpenShock.URL = serverURL(f)
	cfg.PiShock.ShareCodes, cfg.OpenShock.ShockerIDs = []string{}, []string{}
	cfg.PiShock.Names, cfg.OpenShock.Names = map[string]string{}, map[string]string{}
	for _, d := range f.Devices {
		id := strings.TrimSpace(d.ID)
		if id == "" {
			continue
		}
		switch d.Service {
		case "pishock":
			if d.Name != "" {
				cfg.PiShock.Names[id] = d.Name
			}
			if d.On {
				cfg.PiShock.ShareCodes = append(cfg.PiShock.ShareCodes, id)
			}
		case "openshock":
			if d.Name != "" {
				cfg.OpenShock.Names[id] = d.Name
			}
			if d.On {
				cfg.OpenShock.ShockerIDs = append(cfg.OpenShock.ShockerIDs, id)
			}
		}
	}
}

func (s *Settings) Save(f Form) error {
	cfg, err := s.config(f)
	if err != nil {
		return err
	}
	if err := saveWithSecrets(s.configPath, cfg); err != nil {
		return err
	}
	logf("Settings saved")
	return nil
}

// Test sends one gentle vibration to every selected device, with the settings as shown.
func (s *Settings) Test(f Form) (string, error) {
	cfg, err := s.config(f)
	if err != nil {
		return "", err
	}
	var results []string
	for _, o := range []struct {
		ready error
		out   Output
	}{{cfg.piShockReady(), newPiShock(cfg)}, {cfg.openShockReady(), newOpenShock(cfg)}} {
		if o.ready != nil {
			continue
		}
		if err := o.out.Send(context.Background(), &Command{"vibrate", 20, 500}); err != nil {
			logf("Test, %s: %v", o.out.Name(), err)
			results = append(results, o.out.Name()+": "+err.Error())
			continue
		}
		logf("Test, %s: accepted", o.out.Name())
		results = append(results, o.out.Name()+": sent")
	}
	if len(results) == 0 {
		return "", errors.New("select a device and enter its account key first")
	}
	return strings.Join(results, ". "), nil
}

func (s *Settings) Status() StatusView {
	found, alive, stopped, lines := status.snapshot()
	v := StatusView{Text: "Game running. Sending to the selected devices.", Level: "ok", Lines: lines}
	switch {
	case !found:
		v.Text, v.Level = "Noita's save folder was not found yet. Start the game once.", "warn"
	case stopped:
		v.Text, v.Level = "Emergency stop is on. Shift + the stop key in the game turns shocks back on.", "alarm"
	case !alive:
		v.Text, v.Level = "Waiting for the game.", "wait"
	}
	if v.Lines == nil {
		v.Lines = []string{}
	}
	return v
}

// runWindow shows the window until it is closed or ctx ends. It must run on the main goroutine.
func runWindow(ctx context.Context, configPath string) error {
	assets, err := fs.Sub(frontend, "frontend")
	if err != nil {
		return err
	}
	app := application.New(application.Options{
		Name:     "Noita Shock Plus",
		Services: []application.Service{application.NewService(&Settings{configPath: configPath})},
		Assets:   application.AssetOptions{Handler: application.BundledAssetFileServer(assets)},
		Logger:   slog.New(slog.NewTextHandler(logWriter{}, &slog.HandlerOptions{Level: slog.LevelWarn})),
		Mac:      application.MacOptions{ApplicationShouldTerminateAfterLastWindowClosed: true},
	})
	app.Window.NewWithOptions(application.WebviewWindowOptions{
		Title:  "Noita Shock Plus",
		Width:  620,
		Height: 780,
		URL:    "/",
	})
	go func() {
		<-ctx.Done()
		app.Quit()
	}()
	return app.Run()
}

// logWriter sends Wails warnings to the program log.
type logWriter struct{}

func (logWriter) Write(p []byte) (int, error) {
	logf("Window: %s", strings.TrimSpace(string(p)))
	return len(p), nil
}
