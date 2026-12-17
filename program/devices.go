package main

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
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
	if header != "" {
		req.Header.Set(header, strings.TrimSpace(key))
	}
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

// piShockShareInfo checks a share code with the legacy API and returns the shocker's name.
func piShockShareInfo(ctx context.Context, base, username, key, code string) (string, error) {
	username, key, code = strings.TrimSpace(username), strings.TrimSpace(key), strings.TrimSpace(code)
	if username == "" || key == "" {
		return "", errors.New("enter the PiShock username and API key first")
	}
	if code == "" {
		return "", errors.New("enter a share code")
	}
	data, err := json.Marshal(map[string]string{"Username": username, "Apikey": key, "Code": code})
	if err != nil {
		return "", err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, strings.TrimRight(base, "/")+"/api/GetShockerInfo", bytes.NewReader(data))
	if err != nil {
		return "", err
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("User-Agent", userAgent)
	resp, err := client.Do(req)
	if err != nil {
		return "", err
	}
	defer resp.Body.Close()
	body, _ := io.ReadAll(io.LimitReader(resp.Body, 64<<10))
	var info struct{ Name string }
	if resp.StatusCode/100 != 2 || json.Unmarshal(body, &info) != nil {
		// errors come back as plain text, like the operate replies
		text := strings.TrimSpace(string(body))
		if text == "" {
			text = fmt.Sprintf("HTTP %d", resp.StatusCode)
		}
		return "", errors.New(text[:min(len(text), 200)])
	}
	return info.Name, nil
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
