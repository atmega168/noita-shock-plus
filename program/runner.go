package main

import (
	"context"
	"errors"
	"sync"
	"time"
)

const tick = 20 * time.Millisecond

// Runner drives one output on its own goroutine, so a slow service cannot hold up the other.
type Runner struct {
	make  func(*Config) (Output, int, error) // returns the output and its max intensity
	on    func(*Config) bool
	label string
	fx    *Effects

	mu       sync.Mutex
	cfg      *Config
	in       Input
	hits     []Hit
	inFlight context.CancelFunc // set while a command other than stop is being sent

	engine Engine
	output Output
	used   *Config
}

func newRunner(label string, minMs, maxMs int, canStop bool, fx *Effects, on func(*Config) bool, build func(*Config) (Output, int, error)) *Runner {
	return &Runner{label: label, on: on, make: build, fx: fx,
		in: Input{Blocked: true}, engine: Engine{minMs: minMs, maxMs: maxMs, canStop: canStop, blocked: true}}
}

// Post hands over the latest state. A block also aborts a request that is still under way.
func (r *Runner) Post(cfg *Config, in Input, hits []Hit) {
	r.mu.Lock()
	defer r.mu.Unlock()
	in.Blocked = in.Blocked || !r.on(cfg)
	r.cfg, r.in = cfg, in
	if in.Blocked {
		r.hits = nil
		if r.inFlight != nil {
			r.inFlight()
		}
		return
	}
	r.hits = append(r.hits, hits...)
}

func (r *Runner) Run(ctx context.Context) {
	for t := time.NewTicker(tick); ; {
		select {
		case <-ctx.Done():
			t.Stop()
			return
		case <-t.C:
			r.step()
		}
	}
}

func (r *Runner) step() {
	r.mu.Lock()
	cfg, in, hits := r.cfg, r.in, r.hits
	r.hits = nil
	r.mu.Unlock()
	if cfg == nil {
		return
	}
	if cfg != r.used {
		r.used = cfg
		r.configure(cfg)
	}
	if r.output == nil {
		return
	}
	now := time.Now()
	for _, h := range hits {
		r.engine.AddHit(h, in.Burning, now)
	}
	hadHit := r.engine.pending != nil
	c := r.engine.Tick(now, in)
	if c == nil {
		return
	}
	hit := hadHit && r.engine.pending == nil && c.Op != "stop"

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	if c.Op != "stop" {
		r.mu.Lock()
		if r.in.Blocked { // stopped in the meantime
			r.mu.Unlock()
			return
		}
		r.inFlight = cancel
		r.mu.Unlock()
	}
	err := r.output.Send(ctx, c)
	r.mu.Lock()
	r.inFlight = nil
	r.mu.Unlock()

	var refused *refusedError
	r.engine.Sent(c, hit, err == nil, errors.As(err, &refused), time.Now())
	if err != nil {
		logf("%s: %s, intensity %d%%, %d ms: %v", r.label, c.Op, c.Intensity, c.Ms, err)
		return
	}
	logf("%s: %s, intensity %d%%, %d ms", r.label, c.Op, c.Intensity, c.Ms)
	r.fx.Show(c.Op, ms(c.Ms))
}

func (r *Runner) configure(cfg *Config) {
	// keep the old output while switched off, a stop may still have to go out
	if !r.on(cfg) && r.output != nil {
		return
	}
	out, limit, err := r.make(cfg)
	if err != nil {
		if r.on(cfg) {
			logf("%s is switched on but not ready: %v", r.label, err)
		}
		r.output = nil
		return
	}
	r.output = out
	r.engine.cfg, r.engine.maxIntensity = cfg, limit
	if r.on(cfg) {
		logf("%s: ready, limit %d%%", r.label, limit)
	}
}

func piShockRunner(fx *Effects) *Runner {
	return newRunner("PiShock", 1000, 15000, false, fx, // the legacy API takes whole seconds
		func(c *Config) bool { return c.PiShock.Enabled },
		func(c *Config) (Output, int, error) { return newPiShock(c), c.PiShock.MaxIntensity, c.piShockReady() })
}

func openShockRunner(fx *Effects) *Runner {
	return newRunner("OpenShock", 300, 65535, true, fx,
		func(c *Config) bool { return c.OpenShock.Enabled },
		func(c *Config) (Output, int, error) {
			return newOpenShock(c), c.OpenShock.MaxIntensity, c.openShockReady()
		})
}
