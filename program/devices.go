package main

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"sort"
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

// PiShock device lookup, as described in
// https://docs.pishock.com/pishock/api-documentation/pishock-api-documentation.html
// These endpoints take the key in the query string, so errors never include the URL.
var (
	piShockAuthURL = "https://auth.pishock.com"
	piShockPSURL   = "https://ps.pishock.com"
)

// getQuery is get for endpoints that take the credentials as query parameters.
func getQuery(ctx context.Context, addr string, out any) error {
	err := get(ctx, addr, "", "", out, map[int]string{401: "not accepted", 403: "not allowed"})
	var uerr *url.Error
	if errors.As(err, &uerr) {
		return uerr.Err // drops the URL with the key in it
	}
	return err
}

// listPiShock returns the account's own shockers and those shared with it.
func listPiShock(ctx context.Context, username, key string) ([]FoundDevice, error) {
	username, key = strings.TrimSpace(username), strings.TrimSpace(key)
	if username == "" || key == "" {
		return nil, errors.New("enter the username and the API key")
	}
	var user struct{ UserID int }
	q := url.Values{"apikey": {key}, "username": {username}}
	err := getQuery(ctx, piShockAuthURL+"/Auth/GetUserIfAPIKeyValid?"+q.Encode(), &user)
	switch {
	case err != nil && !strings.Contains(err.Error(), "HTTP"):
		return nil, fmt.Errorf("cannot reach PiShock: %w", err)
	case err != nil || user.UserID == 0:
		return nil, errors.New("username or API key not accepted")
	}
	auth := url.Values{"UserId": {strconv.Itoa(user.UserID)}, "Token": {key}, "api": {"true"}}

	var hubs []struct {
		Name     string
		Shockers []struct {
			Name      string
			ShockerID int
		}
	}
	if err := getQuery(ctx, piShockPSURL+"/PiShock/GetUserDevices?"+auth.Encode(), &hubs); err != nil {
		return nil, fmt.Errorf("devices: %w", err)
	}
	var out []FoundDevice
	for _, hub := range hubs {
		for _, s := range hub.Shockers {
			name := s.Name
			if hub.Name != "" {
				name += " (" + hub.Name + ")"
			}
			out = append(out, FoundDevice{ID: strconv.Itoa(s.ShockerID), Name: name})
		}
	}

	var byOwner map[string][]int
	if err := getQuery(ctx, piShockPSURL+"/PiShock/GetShareCodesByOwner?"+auth.Encode(), &byOwner); err != nil {
		return out, fmt.Errorf("shared shockers: %w", err)
	}
	shareQuery := url.Values{}
	for k, v := range auth {
		shareQuery[k] = v
	}
	for _, ids := range byOwner {
		for _, id := range ids {
			shareQuery.Add("shareIds", strconv.Itoa(id))
		}
	}
	if len(shareQuery["shareIds"]) == 0 {
		return out, nil
	}
	var shared map[string][]struct {
		ShockerName string
		ShareCode   string
	}
	if err := getQuery(ctx, piShockPSURL+"/PiShock/GetShockersByShareIds?"+shareQuery.Encode(), &shared); err != nil {
		return out, fmt.Errorf("shared shockers: %w", err)
	}
	owners := make([]string, 0, len(shared))
	for owner := range shared {
		owners = append(owners, owner)
	}
	sort.Strings(owners)
	for _, owner := range owners {
		for _, s := range shared[owner] {
			if s.ShareCode != "" {
				out = append(out, FoundDevice{ID: s.ShareCode, Name: s.ShockerName + " (shared by " + owner + ")", Share: true})
			}
		}
	}
	return out, nil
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
