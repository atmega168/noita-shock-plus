package main

import (
	"testing"
	"time"
)

func testEngine(canStop bool) *Engine {
	minMs := 16
	if canStop {
		minMs = 300
	}
	return &Engine{cfg: defaultConfig(), maxIntensity: 25, minMs: minMs, maxMs: 15000, canStop: canStop}
}

// play runs the engine for d in 20 ms steps and returns everything it sent.
func play(e *Engine, t *time.Time, d time.Duration, in Input) (out []Command) {
	for end := t.Add(d); t.Before(end); *t = t.Add(tick) {
		pending := e.pending != nil
		if c := e.Tick(*t, in); c != nil {
			out = append(out, *c)
			e.Sent(c, pending && e.pending == nil && c.Op != "stop", true, false, *t)
		}
	}
	return out
}

func count(cs []Command, op string) (n int) {
	for _, c := range cs {
		if c.Op == op {
			n++
		}
	}
	return n
}

func TestHitsAreScaledAndCapped(t *testing.T) {
	now := time.Unix(1000, 0)
	e := testEngine(true)
	e.AddHit(Hit{100, 9000}, false, now)
	got := play(e, &now, time.Second, Input{})
	if len(got) != 1 || got[0] != (Command{"shock", 25, 2000}) {
		t.Fatal(got)
	}
	e = testEngine(true)
	e.AddHit(Hit{1, 1}, false, now)
	if got = play(e, &now, time.Second, Input{}); got[0] != (Command{"shock", 1, 300}) {
		t.Fatal(got)
	}
}

func TestHitsDuringCooldownMerge(t *testing.T) {
	now := time.Unix(1000, 0)
	e := testEngine(false)
	e.AddHit(Hit{20, 500}, false, now)
	first := play(e, &now, 100*time.Millisecond, Input{})
	e.AddHit(Hit{80, 200}, false, now)
	e.AddHit(Hit{40, 900}, false, now)
	if got := play(e, &now, 1300*time.Millisecond, Input{}); len(got) != 0 {
		t.Fatal("sent during the cooldown", got)
	}
	if got := play(e, &now, time.Second, Input{}); len(first) != 1 || len(got) != 1 || got[0] != (Command{"shock", 20, 900}) {
		t.Fatal(first, got)
	}
}

func TestFirePattern(t *testing.T) {
	now := time.Unix(1000, 0)
	e := testEngine(false)
	got := play(e, &now, 3*time.Second, Input{Burning: true})
	if count(got, "shock") != 6 || count(got, "vibrate") != 6 || got[0] != (Command{"shock", 5, 300}) || got[1] != (Command{"vibrate", 20, 200}) {
		t.Fatal(got)
	}
	e.AddHit(Hit{5, 40}, true, now) // burn damage
	if e.pending != nil {
		t.Fatal("burn damage became a hit")
	}
}

func TestLongBurnLeavesRoomForDeath(t *testing.T) {
	now := time.Unix(1000, 0)
	e := testEngine(true)
	if got := play(e, &now, time.Minute, Input{Burning: true}); len(got) > 100 {
		t.Fatal(len(got), "requests in a minute")
	}
	e.AddHit(Hit{100, 1000}, false, now)
	if got := play(e, &now, time.Second, Input{}); len(got) != 1 {
		t.Fatal(got)
	}
}

func TestStop(t *testing.T) {
	now := time.Unix(1000, 0)
	for _, canStop := range []bool{true, false} {
		e := testEngine(canStop)
		e.AddHit(Hit{100, 2000}, false, now)
		play(e, &now, 100*time.Millisecond, Input{})
		e.AddHit(Hit{100, 2000}, false, now)
		got := play(e, &now, 5*time.Second, Input{Blocked: true, Burning: true})
		if canStop && (len(got) != 1 || got[0].Op != "stop") || !canStop && len(got) != 0 {
			t.Fatal(got)
		}
		if got = play(e, &now, 5*time.Second, Input{}); len(got) != 0 {
			t.Fatal("a hit survived the stop", got)
		}
	}
}

func TestFailedStopIsRepeated(t *testing.T) {
	now := time.Unix(1000, 0)
	e := testEngine(true)
	e.running = now.Add(time.Second)
	n := 0
	for range 10 {
		if c := e.Tick(now, Input{Blocked: true}); c != nil {
			n++
			e.Sent(c, false, false, false, now)
		}
	}
	if n != stopAttempts {
		t.Fatal(n)
	}
}

func TestSettingsPageOverridesConfig(t *testing.T) {
	c := defaultConfig()
	g := c.withGame([]int{1, 1, 40, 0, 30, 1, 0, 7, 1500, 2000})
	if !g.PiShock.Enabled || g.PiShock.MaxIntensity != 40 || g.Operation != "vibrate" || g.Fire.Enabled || g.MaxDurationMs != 1500 || g.CooldownMs != 2000 {
		t.Fatalf("%+v", g)
	}
	for _, bad := range [][]int{nil, {1, 1}, {0, 1, 40, 0, 30, 1, 0, 7, 1500, 2000}, {1, 1, 400, 0, 30, 1, 0, 7, 1500, 2000}} {
		if c.withGame(bad) != c {
			t.Fatal(bad)
		}
	}
	if _, err := parseConfig([]byte(`{"pishock":{"api_kay":"x"}}`)); err == nil {
		t.Fatal("typo accepted")
	}
}

// PiShock's legacy API runs every command for at least a second. The fire pattern stretches to
// fit instead of sending commands faster than they can run.
func TestFireStretchesForLongMinimum(t *testing.T) {
	now := time.Unix(1000, 0)
	e := &Engine{cfg: defaultConfig(), maxIntensity: 25, minMs: 1000, maxMs: 15000}
	var last time.Time
	for end := now.Add(10 * time.Second); now.Before(end); now = now.Add(tick) {
		if c := e.Tick(now, Input{Burning: true}); c != nil {
			if !last.IsZero() && now.Sub(last) < time.Second {
				t.Fatalf("%v sent %v after the previous one", *c, now.Sub(last))
			}
			if c.Ms != 1000 {
				t.Fatalf("got %v", *c)
			}
			last = now
			e.Sent(c, false, true, false, now)
		}
	}
	if last.IsZero() {
		t.Fatal("nothing sent")
	}
}
