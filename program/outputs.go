package main

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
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

// PiShock, V3 API: https://api.pishock.com/swagger
type PiShock struct {
	key  string
	urls []string
}

func newPiShock(c *Config) *PiShock {
	base := strings.TrimRight(c.PiShock.URL, "/") + "/Shockers/"
	p := &PiShock{key: c.PiShock.APIKey}
	for _, id := range c.PiShock.ShockerIDs {
		p.urls = append(p.urls, base+"OperateById/"+url.PathEscape(strings.TrimSpace(id)))
	}
	for _, code := range c.PiShock.ShareCodes {
		p.urls = append(p.urls, base+"OperateByShare/"+url.PathEscape(strings.TrimSpace(code)))
	}
	return p
}

func (p *PiShock) Name() string { return "PiShock" }

func (p *PiShock) Send(ctx context.Context, c *Command) error {
	body := map[string]any{"Operation": operations[c.Op], "Intensity": c.Intensity, "Duration": c.Ms}
	results := make(chan error, len(p.urls))
	for _, u := range p.urls {
		go func() {
			results <- post(ctx, u, "X-PiShock-Api-Key", p.key, body, map[int]string{
				401: "API key not accepted",
				403: "API key is not allowed to do this",
				404: "shocker ID or share code not found",
				405: "this operation is disabled for the shocker or share",
				406: "the PiShock is not running V3 firmware, update it on pishock.com",
				410: "the share is locked",
				412: "intensity is above the limit set on pishock.com",
				416: "duration is outside the limits set on pishock.com",
				503: "the shocker or share is paused",
			})
		}()
	}
	return worst(results, len(p.urls))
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
