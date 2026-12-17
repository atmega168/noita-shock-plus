package main

import "time"

// operations maps names to the numbers PiShock and the settings page use.
var operations = map[string]int{"shock": 0, "vibrate": 1, "beep": 2}

// Command is one thing to send to one output.
type Command struct {
	Op        string // shock, vibrate, beep or stop
	Intensity int
	Ms        int
}

// Hit is damage or death. Strength is 1-100, relative to the output's max_intensity.
type Hit struct{ Strength, Ms int }

// Input is what the game looks like right now.
type Input struct {
	Burning bool
	Blocked bool // emergency stop, game gone, or output switched off
}

const (
	// OpenShock allows 120 requests per minute, counted in 10 second steps, and the full fire
	// pattern needs 240. A long burn first loses the vibration, then the shocks, so that
	// normal hits and death always get through.
	rateWindow    = 70 * time.Second
	vibrateBudget = 60
	shockBudget   = 100

	// A hit that could not be sent for this long is dropped instead of arriving late.
	maxHitAge = 5 * time.Second

	stopAttempts = 3
)

// Engine decides what one output has to send. It does no I/O and is told the time.
type Engine struct {
	cfg          *Config
	maxIntensity int
	minMs, maxMs int
	canStop      bool

	pending     *Hit
	pendingAt   time.Time
	nextHit     time.Time // end of the cooldown
	running     time.Time // end of the last command
	nextShock   time.Time
	nextVibrate time.Time
	blocked     bool
	stopsLeft   int
	sent        []time.Time
}

func (e *Engine) AddHit(h Hit, burning bool, now time.Time) {
	if burning && e.cfg.Fire.Enabled && h.Ms < e.cfg.Fire.IgnoreHitsBelowMs {
		return // burn damage, the fire pattern covers it
	}
	if e.pending == nil {
		e.pending, e.pendingAt = &h, now
		return
	}
	// hits during the cooldown merge into the strongest one
	e.pending.Strength = max(e.pending.Strength, h.Strength)
	e.pending.Ms = max(e.pending.Ms, h.Ms)
	e.pendingAt = now
}

// Tick returns the command that is due now, or nil.
func (e *Engine) Tick(now time.Time, in Input) *Command {
	if in.Blocked {
		if !e.blocked {
			e.blocked = true
			e.stopsLeft = 0
			if e.canStop && now.Before(e.running) {
				e.stopsLeft = stopAttempts
			}
		}
		e.pending = nil
		e.nextVibrate = time.Time{}
		if e.stopsLeft > 0 {
			e.stopsLeft--
			return &Command{"stop", 0, e.minMs}
		}
		return nil
	}
	e.blocked = false

	if e.pending != nil && now.Sub(e.pendingAt) > maxHitAge {
		e.pending = nil
	}
	if e.pending != nil && !now.Before(e.nextHit) {
		h := *e.pending
		e.pending = nil
		return &Command{
			Op:        e.cfg.Operation,
			Intensity: clamp((h.Strength*e.maxIntensity+50)/100, 1, e.maxIntensity),
			Ms:        e.clampMs(h.Ms),
		}
	}
	if in.Burning && e.cfg.Fire.Enabled && e.cfg.Operation != "beep" {
		return e.fire(now)
	}
	e.nextVibrate = time.Time{}
	return nil
}

func (e *Engine) fire(now time.Time) *Command {
	f := e.cfg.Fire
	if !now.Before(e.nextShock) {
		start := e.nextShock // keep the rhythm, but do not catch up after a pause
		if now.Sub(start) > 100*time.Millisecond {
			start = now
		}
		// An output whose shortest command is longer than the pattern (PiShock: 1 second)
		// stretches it, so commands do not pile up.
		shockMs, period := e.clampMs(f.ShockMs), f.IntervalMs
		if shockMs >= period {
			period = shockMs + e.clampMs(f.IntervalMs-f.ShockMs)
		}
		e.nextShock = start.Add(ms(period))
		e.nextVibrate = start.Add(ms(max(f.ShockMs, shockMs)))
		if e.cfg.Operation == "shock" && e.recent(now) < shockBudget {
			return &Command{"shock", clamp(f.ShockIntensity, 1, e.maxIntensity), shockMs}
		}
	} else if !e.nextVibrate.IsZero() && !now.Before(e.nextVibrate) {
		e.nextVibrate = time.Time{}
		if e.recent(now) < vibrateBudget {
			return &Command{"vibrate", f.VibrateIntensity, e.clampMs(f.IntervalMs - f.ShockMs)}
		}
	}
	return nil
}

// Sent records the result of a command. refused means that it certainly did not run.
func (e *Engine) Sent(c *Command, hit, ok, refused bool, now time.Time) {
	e.sent = append(e.sent, now)
	if c.Op == "stop" {
		if ok { // otherwise try again, a stop is safe to repeat
			e.stopsLeft = 0
			e.running = now
		}
		return
	}
	end := now.Add(ms(c.Ms))
	if !refused {
		e.running = end
	}
	if hit {
		e.nextHit = end.Add(ms(e.cfg.CooldownMs))
		e.nextVibrate = time.Time{}
		if e.nextShock.Before(end) {
			e.nextShock = end
		}
	}
}

func (e *Engine) recent(now time.Time) int {
	for len(e.sent) > 0 && now.Sub(e.sent[0]) > rateWindow {
		e.sent = e.sent[1:]
	}
	return len(e.sent)
}

func (e *Engine) clampMs(v int) int {
	return clamp(clamp(v, 1, e.cfg.MaxDurationMs), e.minMs, e.maxMs)
}

func clamp(v, lo, hi int) int { return max(lo, min(v, hi)) }

func ms(v int) time.Duration { return time.Duration(v) * time.Millisecond }
