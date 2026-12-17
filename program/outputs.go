package main

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"maps"
	"net/http"
	"strings"
	"time"
)

var userAgent = "NoitaShockPlus/" + version + " (https://github.com/atmega168/noita-shock-plus)"

// Output sends commands to one service.
type Output interface {
	Name() string
	Send(ctx context.Context, c *Command) error
}

// refusedError means that the service answered and did not run the command.
type refusedError struct {
	status int
	reason string
}

func (e *refusedError) Error() string {
	return fmt.Sprintf("refused (HTTP %d): %s", e.status, e.reason)
}

var client = &http.Client{
	Timeout: 5 * time.Second,
	// never follow a redirect, it would carry the API key along
	CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
}

// post never retries: a request that timed out may still have been delivered.
func post(ctx context.Context, addr, header, key string, body any, reasons map[int]string) error {
	data, err := json.Marshal(body)
	if err != nil {
		return err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, addr, bytes.NewReader(data))
	if err != nil {
		return err
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("User-Agent", userAgent)
	req.Header.Set(header, strings.TrimSpace(key))
	resp, err := client.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	text, _ := io.ReadAll(io.LimitReader(resp.Body, 64<<10))
	if resp.StatusCode/100 == 2 {
		return nil
	}
	reason, ok := reasons[resp.StatusCode]
	if !ok {
		reason = strings.TrimSpace(string(text[:min(len(text), 300)]))
	}
	return &refusedError{resp.StatusCode, reason}
}

// PiShock, legacy API: https://docs.pishock.com/pishock/api-documentation/pishock-legacy-api-documentation.html
// Each shocker is reached through a share code. Durations are whole seconds, 1 to 15.
type PiShock struct {
	url, username, key string
	codes              []string
}

// piShockLegacyURL is the default server. Old config files have the V3 address, which is replaced.
const piShockLegacyURL = "https://do.pishock.com"

func piShockBase(c *Config) string {
	u := strings.TrimRight(strings.TrimSpace(c.PiShock.URL), "/")
	if u == "" || strings.Contains(u, "api.pishock.com") {
		return piShockLegacyURL
	}
	return u
}

func newPiShock(c *Config) *PiShock {
	p := &PiShock{url: piShockBase(c) + "/api/apioperate", username: strings.TrimSpace(c.PiShock.Username), key: strings.TrimSpace(c.PiShock.APIKey)}
	for _, code := range c.PiShock.ShareCodes {
		if code = strings.TrimSpace(code); code != "" {
			p.codes = append(p.codes, code)
		}
	}
	return p
}

func (p *PiShock) Name() string { return "PiShock" }

// piShockSeconds turns milliseconds into the whole seconds the legacy API takes.
func piShockSeconds(ms int) int { return clamp((ms+999)/1000, 1, 15) }

// piShockReplies are the documented answers. All come with HTTP 200.
var piShockReplies = map[string]bool{ // true: the command certainly did not run
	"Operation Succeeded.":                                       false,
	"This code doesn’t exist.":                                   true,
	"This code doesn't exist.":                                   true,
	"Not Authorized.":                                            true,
	"Shocker is Paused, unable to send command.":                 true,
	"Device currently not connected.":                            true,
	"This share code has already been used by somebody else.":    true,
	"Unknown Op, use 0 for shock, 1 for vibrate and 2 for beep.": true,
}

func (p *PiShock) Send(ctx context.Context, c *Command) error {
	if c.Op == "stop" {
		return nil // the legacy API has no stop
	}
	body := map[string]any{
		"Username": p.username, "Apikey": p.key, "Name": "Noita Shock Plus",
		"Op": operations[c.Op], "Duration": piShockSeconds(c.Ms),
	}
	if c.Op != "beep" {
		body["Intensity"] = c.Intensity
	}
	results := make(chan error, len(p.codes))
	for _, code := range p.codes {
		go func() {
			b := maps.Clone(body)
			b["Code"] = code
			results <- piShockPost(ctx, p.url, b)
		}()
	}
	return worst(results, len(p.codes))
}

func piShockPost(ctx context.Context, addr string, body map[string]any) error {
	data, err := json.Marshal(body)
	if err != nil {
		return err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, addr, bytes.NewReader(data))
	if err != nil {
		return err
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("User-Agent", userAgent)
	resp, err := client.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	text, _ := io.ReadAll(io.LimitReader(resp.Body, 64<<10))
	reply := strings.TrimSpace(string(text))
	if resp.StatusCode/100 != 2 {
		return &refusedError{resp.StatusCode, reply[:min(len(reply), 300)]}
	}
	if reply == "Operation Succeeded." {
		return nil
	}
	refused, known := piShockReplies[reply]
	if refused || !known && (strings.HasPrefix(reply, "Intensity must be") || strings.HasPrefix(reply, "Duration must be")) {
		return &refusedError{resp.StatusCode, reply}
	}
	return errors.New(reply[:min(len(reply), 300)])
}

// worst waits for all results. If any shocker may have run the command, the result must not
// be a refusedError.
func worst(results chan error, n int) error {
	var errs []error
	ran := false
	for range n {
		err := <-results
		var refused *refusedError
		if err == nil || !errors.As(err, &refused) {
			ran = true
		}
		if err != nil {
			errs = append(errs, err)
		}
	}
	if len(errs) == 0 {
		return nil
	}
	if !ran {
		return errs[0]
	}
	return errors.New(errors.Join(errs...).Error()) // hides the refusedError type
}

// OpenShock, v2 API, also works with a self-hosted server.
type OpenShock struct {
	token, url string
	ids        []string
}

func newOpenShock(c *Config) *OpenShock {
	return &OpenShock{c.OpenShock.Token, strings.TrimRight(c.OpenShock.URL, "/") + "/2/shockers/control", c.OpenShock.ShockerIDs}
}

func (o *OpenShock) Name() string { return "OpenShock" }

func (o *OpenShock) Send(ctx context.Context, c *Command) error {
	kind := map[string]string{"shock": "Shock", "vibrate": "Vibrate", "beep": "Sound", "stop": "Stop"}[c.Op]
	shocks := []map[string]any{}
	for _, id := range o.ids {
		shocks = append(shocks, map[string]any{
			"id": strings.TrimSpace(id), "type": kind, "intensity": c.Intensity, "duration": c.Ms,
		})
	}
	body := map[string]any{"shocks": shocks, "customName": "Noita Shock Plus"}
	return post(ctx, o.url, "Open-Shock-Token", o.token, body, map[int]string{
		401: "API token not accepted",
		403: "the token or share does not allow this",
		404: "shocker ID not found",
		412: "the shocker is paused",
		429: "too many requests, OpenShock allows 120 per minute",
	})
}
