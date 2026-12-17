//go:build !nogui

package main

import (
	"context"
	"fmt"
	"image/color"
	"slices"
	"strings"
	"sync"
	"time"

	"gioui.org/app"
	"gioui.org/font"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/text"
	"gioui.org/unit"
	"gioui.org/widget"
	"gioui.org/widget/material"
)

// The window edits the two accounts and picks their devices. Saving writes config.json, which the
// running program reloads within a second.

type deviceRow struct {
	FoundDevice
	on widget.Bool
}

type account struct {
	name    string
	key     widget.Editor // API key or token
	url     widget.Editor // OpenShock server; PiShock uses the saved URL
	find    widget.Clickable
	rows    []*deviceRow
	message string
	busy    bool
}

type window struct {
	w          *app.Window
	th         *material.Theme
	configPath string

	mu        sync.Mutex // guards the account fields that background lookups change
	pishock   account
	openshock account
	save      widget.Clickable
	test      widget.Clickable
	message   string
	scroll    widget.List
}

var (
	colorOK    = color.NRGBA{R: 0x1b, G: 0x7f, B: 0x3b, A: 0xff}
	colorWarn  = color.NRGBA{R: 0xa6, G: 0x5f, B: 0x00, A: 0xff}
	colorAlarm = color.NRGBA{R: 0xc0, G: 0x1c, B: 0x28, A: 0xff}
	colorMuted = color.NRGBA{R: 0x60, G: 0x60, B: 0x60, A: 0xff}
)

// windowMain runs the window system on the main goroutine. It does not return.
func windowMain() { app.Main() }

// runWindow shows the window until it is closed. It returns an error if no window can be opened.
func runWindow(configPath string) error {
	ui := &window{w: new(app.Window), th: material.NewTheme(), configPath: configPath}
	ui.w.Option(app.Title("Noita Shock Plus"), app.Size(unit.Dp(560), unit.Dp(720)))
	ui.scroll.Axis = layout.Vertical
	ui.pishock.name = "PiShock"
	ui.openshock.name = "OpenShock"
	for _, e := range []*widget.Editor{&ui.pishock.key, &ui.openshock.key, &ui.openshock.url} {
		e.SingleLine = true
	}
	ui.pishock.key.Mask = '•'
	ui.openshock.key.Mask = '•'
	ui.load()
	status.update(func(s *Status) { s.onChange = ui.w.Invalidate })
	defer status.update(func(s *Status) { s.onChange = nil })

	var ops op.Ops
	for {
		switch e := ui.w.Event().(type) {
		case app.DestroyEvent:
			return e.Err
		case app.FrameEvent:
			gtx := app.NewContext(&ops, e)
			ui.layout(gtx)
			e.Frame(gtx.Ops)
		}
	}
}

// load fills the window from config.json.
func (ui *window) load() {
	cfg, err := loadConfig(ui.configPath)
	if err != nil {
		ui.message = "config.json: " + err.Error()
		cfg = defaultConfig()
	}
	ui.pishock.key.SetText(cfg.PiShock.APIKey)
	ui.openshock.key.SetText(cfg.OpenShock.Token)
	ui.openshock.url.SetText(cfg.OpenShock.URL)
	for _, id := range cfg.PiShock.ShockerIDs {
		ui.pishock.addRow(FoundDevice{ID: id, Name: cfg.PiShock.Names[id]}, true)
	}
	for _, code := range cfg.PiShock.ShareCodes {
		ui.pishock.addRow(FoundDevice{ID: code, Name: cfg.PiShock.Names[code], Share: true}, true)
	}
	for _, id := range cfg.OpenShock.ShockerIDs {
		ui.openshock.addRow(FoundDevice{ID: id, Name: cfg.OpenShock.Names[id]}, true)
	}
}

// addRow adds a device, or updates the name of one that is already listed.
func (a *account) addRow(d FoundDevice, on bool) {
	d.ID = strings.TrimSpace(d.ID)
	if d.ID == "" {
		return
	}
	for _, r := range a.rows {
		if r.ID == d.ID && r.Share == d.Share {
			if d.Name != "" {
				r.Name = d.Name
			}
			return
		}
	}
	r := &deviceRow{FoundDevice: d}
	r.on.Value = on
	a.rows = append(a.rows, r)
}

// config returns config.json with the window's accounts and devices. The caller holds ui.mu.
func (ui *window) config() (*Config, error) {
	cfg, err := loadConfig(ui.configPath)
	if err != nil {
		return nil, fmt.Errorf("config.json: %w", err)
	}
	cfg.PiShock.APIKey = strings.TrimSpace(ui.pishock.key.Text())
	cfg.OpenShock.Token = strings.TrimSpace(ui.openshock.key.Text())
	if u := strings.TrimSpace(ui.openshock.url.Text()); u != "" {
		cfg.OpenShock.URL = u
	}
	cfg.PiShock.ShockerIDs, cfg.PiShock.ShareCodes, cfg.OpenShock.ShockerIDs = []string{}, []string{}, []string{}
	cfg.PiShock.Names, cfg.OpenShock.Names = map[string]string{}, map[string]string{}
	for _, r := range ui.pishock.rows {
		if r.Name != "" {
			cfg.PiShock.Names[r.ID] = r.Name
		}
		switch {
		case !r.on.Value:
		case r.Share:
			cfg.PiShock.ShareCodes = append(cfg.PiShock.ShareCodes, r.ID)
		default:
			cfg.PiShock.ShockerIDs = append(cfg.PiShock.ShockerIDs, r.ID)
		}
	}
	for _, r := range ui.openshock.rows {
		if r.Name != "" {
			cfg.OpenShock.Names[r.ID] = r.Name
		}
		if r.on.Value {
			cfg.OpenShock.ShockerIDs = append(cfg.OpenShock.ShockerIDs, r.ID)
		}
	}
	return cfg, nil
}

// handle reacts to clicks. It runs at the start of each frame, with ui.mu held.
func (ui *window) handle(gtx layout.Context) {
	if ui.pishock.find.Clicked(gtx) {
		key := ui.pishock.key.Text()
		cfg, err := loadConfig(ui.configPath)
		base := defaultConfig().PiShock.URL
		if err == nil {
			base = cfg.PiShock.URL
		}
		ui.find(&ui.pishock, func(ctx context.Context) ([]FoundDevice, error) { return listPiShock(ctx, base, key) })
	}
	if ui.openshock.find.Clicked(gtx) {
		token, base := ui.openshock.key.Text(), strings.TrimSpace(ui.openshock.url.Text())
		ui.find(&ui.openshock, func(ctx context.Context) ([]FoundDevice, error) { return listOpenShock(ctx, base, token) })
	}
	if ui.save.Clicked(gtx) {
		cfg, err := ui.config()
		if err == nil {
			err = saveConfig(ui.configPath, cfg)
		}
		if err != nil {
			ui.message = "Not saved: " + err.Error()
		} else {
			ui.message = "Saved. The new settings apply right away."
			logf("Settings saved")
		}
	}
	if ui.test.Clicked(gtx) {
		ui.runTest()
	}
}

// find asks an account for its devices in the background.
func (ui *window) find(a *account, list func(context.Context) ([]FoundDevice, error)) {
	if strings.TrimSpace(a.key.Text()) == "" {
		a.message = "Enter the key first."
		return
	}
	a.busy, a.message = true, "Looking for devices..."
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
		defer cancel()
		found, err := list(ctx)
		ui.mu.Lock()
		for _, d := range found {
			a.addRow(d, false)
		}
		a.busy = false
		switch {
		case err != nil && len(found) > 0:
			a.message = fmt.Sprintf("Found %d. %v", len(found), err)
		case err != nil:
			a.message = err.Error()
		case len(found) == 0:
			a.message = "No devices on this account."
		default:
			a.message = fmt.Sprintf("Found %d. Tick the ones to use, then save.", len(found))
		}
		ui.mu.Unlock()
		ui.w.Invalidate()
	}()
}

// runTest sends one gentle vibration to every ticked device, with the settings as shown.
func (ui *window) runTest() {
	cfg, err := ui.config()
	if err != nil {
		ui.message = err.Error()
		return
	}
	ui.message = "Testing..."
	go func() {
		var results []string
		try := func(ready error, out Output) {
			if ready != nil {
				return
			}
			err := out.Send(context.Background(), &Command{"vibrate", 20, 500})
			if err != nil {
				results = append(results, out.Name()+": "+err.Error())
				logf("Test, %s: %v", out.Name(), err)
				return
			}
			results = append(results, out.Name()+": sent")
			logf("Test, %s: accepted, the devices should vibrate", out.Name())
		}
		try(cfg.piShockReady(), newPiShock(cfg))
		try(cfg.openShockReady(), newOpenShock(cfg))
		msg := "Tick a device and enter its account key first."
		if len(results) > 0 {
			msg = "Test: " + strings.Join(results, ". ")
		}
		ui.mu.Lock()
		ui.message = msg
		ui.mu.Unlock()
		ui.w.Invalidate()
	}()
}

// --- layout ---

func (ui *window) layout(gtx layout.Context) layout.Dimensions {
	ui.mu.Lock()
	defer ui.mu.Unlock()
	ui.handle(gtx)
	th := ui.th
	sections := []layout.Widget{
		ui.statusSection,
		func(gtx layout.Context) layout.Dimensions { return ui.accountSection(gtx, &ui.pishock, false) },
		func(gtx layout.Context) layout.Dimensions { return ui.accountSection(gtx, &ui.openshock, true) },
		ui.buttons,
		ui.logSection,
	}
	return material.List(th, &ui.scroll).Layout(gtx, len(sections), func(gtx layout.Context, i int) layout.Dimensions {
		return layout.Inset{Top: unit.Dp(12), Bottom: unit.Dp(4), Left: unit.Dp(16), Right: unit.Dp(16)}.Layout(gtx, sections[i])
	})
}

func (ui *window) label(gtx layout.Context, text string, c color.NRGBA) layout.Dimensions {
	l := material.Body2(ui.th, text)
	l.Color = c
	return l.Layout(gtx)
}

func heading(th *material.Theme, text string) layout.Widget {
	l := material.H6(th, text)
	l.Font.Weight = font.SemiBold
	return l.Layout
}

func (ui *window) statusSection(gtx layout.Context) layout.Dimensions {
	found, alive, stopped, _ := status.snapshot()
	text, c := "Game running, sending to the devices below", colorOK
	switch {
	case !found:
		text, c = "Noita's save folder not found yet. Start the game once.", colorWarn
	case stopped:
		text, c = "Emergency stop is on. Shift + the stop key in the game turns shocks back on.", colorAlarm
	case !alive:
		text, c = "Waiting for the game", colorMuted
	}
	return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
		layout.Rigid(heading(ui.th, "Status")),
		layout.Rigid(func(gtx layout.Context) layout.Dimensions { return ui.label(gtx, text, c) }),
	)
}

func (ui *window) accountSection(gtx layout.Context, a *account, withURL bool) layout.Dimensions {
	th := ui.th
	keyName := "API key"
	if withURL {
		keyName = "API token"
	}
	children := []layout.FlexChild{
		layout.Rigid(heading(th, a.name)),
		layout.Rigid(ui.field(keyName, &a.key)),
	}
	if withURL {
		children = append(children, layout.Rigid(ui.field("Server", &a.url)))
	}
	children = append(children, layout.Rigid(func(gtx layout.Context) layout.Dimensions {
		return layout.Inset{Top: unit.Dp(6), Bottom: unit.Dp(4)}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
			return layout.Flex{Alignment: layout.Middle}.Layout(gtx,
				layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					b := material.Button(th, &a.find, "Find devices")
					if a.busy {
						gtx = gtx.Disabled()
					}
					return b.Layout(gtx)
				}),
				layout.Rigid(layout.Spacer{Width: unit.Dp(10)}.Layout),
				layout.Flexed(1, func(gtx layout.Context) layout.Dimensions { return ui.label(gtx, a.message, colorMuted) }),
			)
		})
	}))
	if len(a.rows) == 0 {
		children = append(children, layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return ui.label(gtx, "No devices yet. Enter the key and press Find devices.", colorMuted)
		}))
	}
	for _, r := range a.rows {
		children = append(children, layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			name := r.Name
			if name == "" {
				name = "Shocker"
			}
			kind := "ID"
			if r.Share {
				kind = "share code"
			}
			return material.CheckBox(th, &r.on, fmt.Sprintf("%s  (%s %s)", name, kind, r.ID)).Layout(gtx)
		}))
	}
	return layout.Flex{Axis: layout.Vertical}.Layout(gtx, children...)
}

func (ui *window) field(name string, e *widget.Editor) layout.Widget {
	return func(gtx layout.Context) layout.Dimensions {
		return layout.Inset{Top: unit.Dp(4)}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
			return layout.Flex{Alignment: layout.Middle}.Layout(gtx,
				layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					gtx.Constraints.Min.X = gtx.Dp(unit.Dp(80))
					return material.Body1(ui.th, name).Layout(gtx)
				}),
				layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
					border := widget.Border{Color: colorMuted, CornerRadius: unit.Dp(3), Width: unit.Dp(1)}
					return border.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
						return layout.UniformInset(unit.Dp(6)).Layout(gtx, material.Editor(ui.th, e, "").Layout)
					})
				}),
			)
		})
	}
}

func (ui *window) buttons(gtx layout.Context) layout.Dimensions {
	return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return layout.Flex{}.Layout(gtx,
				layout.Rigid(material.Button(ui.th, &ui.save, "Save").Layout),
				layout.Rigid(layout.Spacer{Width: unit.Dp(10)}.Layout),
				layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					b := material.Button(ui.th, &ui.test, "Test with a vibration")
					b.Background = colorMuted
					return b.Layout(gtx)
				}),
			)
		}),
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			if ui.message == "" {
				return layout.Dimensions{}
			}
			c := colorMuted
			if strings.HasPrefix(ui.message, "Not saved") || strings.HasPrefix(ui.message, "config.json") {
				c = colorAlarm
			}
			return layout.Inset{Top: unit.Dp(6)}.Layout(gtx, func(gtx layout.Context) layout.Dimensions { return ui.label(gtx, ui.message, c) })
		}),
	)
}

func (ui *window) logSection(gtx layout.Context) layout.Dimensions {
	_, _, _, lines := status.snapshot()
	children := []layout.FlexChild{layout.Rigid(heading(ui.th, "Recent activity"))}
	for _, line := range slices.Backward(lines) {
		children = append(children, layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			l := material.Caption(ui.th, line)
			l.Color = colorMuted
			l.MaxLines = 2
			l.Alignment = text.Start
			return l.Layout(gtx)
		}))
	}
	return layout.Flex{Axis: layout.Vertical}.Layout(gtx, children...)
}
