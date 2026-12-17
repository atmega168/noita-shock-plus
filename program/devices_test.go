package main

import (
	"context"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
)

func TestListPiShock(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		q := r.URL.Query()
		switch r.URL.Path {
		case "/Auth/GetUserIfAPIKeyValid":
			if q.Get("apikey") != "key" || q.Get("username") != "me" {
				w.WriteHeader(401)
				return
			}
			w.Write([]byte(`{"UserID": 7, "Username": "me"}`))
			return
		}
		if q.Get("UserId") != "7" || q.Get("Token") != "key" || q.Get("api") != "true" {
			w.WriteHeader(401)
			return
		}
		switch r.URL.Path {
		case "/PiShock/GetUserDevices":
			w.Write([]byte(`[{"clientId": 1, "name": "Hub", "shockers": [{"name": "Arm", "shockerId": 5, "isPaused": false}]}]`))
		case "/PiShock/GetShareCodesByOwner":
			w.Write([]byte(`{"sam": [11, 12]}`))
		case "/PiShock/GetShockersByShareIds":
			if !reflect.DeepEqual(q["shareIds"], []string{"11", "12"}) {
				w.WriteHeader(400)
				return
			}
			w.Write([]byte(`{"sam": [{"shareId": 11, "shockerName": "Thigh", "shareCode": "ABC"}, {"shareId": 12, "shockerName": "Arm", "shareCode": "DEF"}]}`))
		}
	}))
	defer srv.Close()
	piShockAuthURL, piShockPSURL = srv.URL, srv.URL
	got, err := listPiShock(context.Background(), "me", "key")
	want := []FoundDevice{
		{ID: "5", Name: "Arm (Hub)"},
		{ID: "ABC", Name: "Thigh (shared by sam)", Share: true},
		{ID: "DEF", Name: "Arm (shared by sam)", Share: true},
	}
	if err != nil || !reflect.DeepEqual(got, want) {
		t.Fatalf("got %+v, %v", got, err)
	}
	if _, err := listPiShock(context.Background(), "me", "wrong"); err == nil || strings.Contains(err.Error(), "wrong") {
		t.Fatalf("wrong key: %v", err)
	}
}

func TestPiShockErrorsHideTheKey(t *testing.T) {
	piShockAuthURL = "http://127.0.0.1:1" // nothing listens here
	_, err := listPiShock(context.Background(), "me", "secretkey")
	if err == nil || strings.Contains(err.Error(), "secretkey") {
		t.Fatalf("got %v", err)
	}
}

func TestListOpenShock(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/1/shockers/own" || r.Header.Get("Open-Shock-Token") != "tok" {
			w.WriteHeader(404)
			return
		}
		w.Write([]byte(`{"data":[{"id":"h","name":"Hub","shockers":[{"id":"s1","name":"Arm"}]}]}`))
	}))
	defer srv.Close()
	got, err := listOpenShock(context.Background(), srv.URL+"/", "tok")
	if err != nil || !reflect.DeepEqual(got, []FoundDevice{{ID: "s1", Name: "Arm (Hub)"}}) {
		t.Fatalf("got %+v, %v", got, err)
	}
}

func TestSaveConfigRoundTrip(t *testing.T) {
	path := filepath.Join(t.TempDir(), "config.json")
	c := defaultConfig()
	c.OpenShock.Token = "tok"
	c.OpenShock.ShockerIDs = []string{"s1"}
	c.OpenShock.Names = map[string]string{"s1": "Arm"}
	if err := saveConfig(path, c); err != nil {
		t.Fatal(err)
	}
	got, err := loadConfig(path)
	if err != nil || !reflect.DeepEqual(got, c) {
		t.Fatalf("got %+v, %v", got, err)
	}
}
