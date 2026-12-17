package main

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strconv"
	"strings"
)

// FoundDevice is a shocker that an account can use.
type FoundDevice struct {
	ID    string // shocker ID, or the share code if Share is set
	Name  string
	Share bool // PiShock only: shared with this account by someone else
}

// get fetches JSON from a service. reasons explains status codes.
func get(ctx context.Context, addr, header, key string, out any, reasons map[int]string) error {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, addr, nil)
	if err != nil {
		return err
	}
	req.Header.Set("Accept", "application/json")
	req.Header.Set("User-Agent", userAgent)
	req.Header.Set(header, strings.TrimSpace(key))
	resp, err := client.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	data, err := io.ReadAll(io.LimitReader(resp.Body, 4<<20))
	if err != nil {
		return err
	}
	if resp.StatusCode/100 != 2 {
		if reason, ok := reasons[resp.StatusCode]; ok {
			return fmt.Errorf("%s (HTTP %d)", reason, resp.StatusCode)
		}
		return fmt.Errorf("HTTP %d: %s", resp.StatusCode, strings.TrimSpace(string(data[:min(len(data), 200)])))
	}
	return json.Unmarshal(data, out)
}

// listPiShock returns the account's own shockers and those shared with it.
func listPiShock(ctx context.Context, base, key string) ([]FoundDevice, error) {
	base = strings.TrimRight(base, "/")
	reasons := map[int]string{401: "API key not accepted", 403: "API key is not allowed to do this"}

	var owned any
	var out []FoundDevice
	switch err := get(ctx, base+"/Shockers", "X-PiShock-Api-Key", key, &owned, reasons); {
	case err == nil:
		out = piShockOwned(owned)
	case strings.Contains(err.Error(), "HTTP 404"): // no shockers of its own
	default:
		return nil, err
	}

	var shared []struct {
		Name      string
		ShareCode string
		OwnedBy   string
	}
	if err := get(ctx, base+"/Share/GetShared", "X-PiShock-Api-Key", key, &shared, reasons); err != nil {
		return out, fmt.Errorf("shared shockers: %w", err)
	}
	for _, s := range shared {
		if s.ShareCode == "" {
			continue
		}
		name := s.Name
		if s.OwnedBy != "" {
			name += " (shared by " + s.OwnedBy + ")"
		}
		out = append(out, FoundDevice{ID: s.ShareCode, Name: name, Share: true})
	}
	return out, nil
}

// piShockOwned reads the response of GET /Shockers, which the API description leaves open.
// It accepts a list of shockers, a list of hubs with a Shockers list, or an object with either.
func piShockOwned(v any) []FoundDevice {
	var out []FoundDevice
	var walk func(any)
	walk = func(v any) {
		switch x := v.(type) {
		case []any:
			for _, item := range x {
				walk(item)
			}
		case map[string]any:
			fields := map[string]any{}
			for k, val := range x {
				fields[strings.ToLower(k)] = val
			}
			if inner, ok := fields["shockers"]; ok {
				walk(inner)
				return
			}
			id := idString(fields["shockerid"])
			if id == "" {
				id = idString(fields["id"])
			}
			if id != "" {
				name, _ := fields["name"].(string)
				out = append(out, FoundDevice{ID: id, Name: name})
			}
		}
	}
	walk(v)
	return out
}

func idString(v any) string {
	switch x := v.(type) {
	case float64:
		return strconv.FormatInt(int64(x), 10)
	case string:
		return x
	}
	return ""
}

// listOpenShock returns the account's own shockers.
func listOpenShock(ctx context.Context, base, token string) ([]FoundDevice, error) {
	var resp struct {
		Data []struct {
			Name     string `json:"name"`
			Shockers []struct {
				ID   string `json:"id"`
				Name string `json:"name"`
			} `json:"shockers"`
		} `json:"data"`
	}
	err := get(ctx, strings.TrimRight(base, "/")+"/1/shockers/own", "Open-Shock-Token", token, &resp,
		map[int]string{401: "API token not accepted", 403: "the token does not allow this"})
	if err != nil {
		return nil, err
	}
	var out []FoundDevice
	for _, hub := range resp.Data {
		for _, s := range hub.Shockers {
			name := s.Name
			if hub.Name != "" {
				name += " (" + hub.Name + ")"
			}
			out = append(out, FoundDevice{ID: s.ID, Name: name})
		}
	}
	return out, nil
}
