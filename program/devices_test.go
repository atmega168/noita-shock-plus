package main

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"reflect"
	"testing"
)

func TestPiShockOwnedShapes(t *testing.T) {
	for _, body := range []string{
		`[{"ShockerId": 12, "Name": "Arm"}, {"shockerId": 13, "name": "Thigh"}]`,
		`[{"HubId": 1, "Name": "Hub", "Shockers": [{"Id": 12, "Name": "Arm"}, {"Id": 13, "Name": "Thigh"}]}]`,
		`{"shockers": [{"id": "12", "name": "Arm"}, {"id": "13", "name": "Thigh"}]}`,
	} {
		var v any
		if err := json.Unmarshal([]byte(body), &v); err != nil {
			t.Fatal(err)
		}
		want := []FoundDevice{{ID: "12", Name: "Arm"}, {ID: "13", Name: "Thigh"}}
		if got := piShockOwned(v); !reflect.DeepEqual(got, want) {
			t.Errorf("%s: got %+v", body, got)
		}
	}
}

func TestListPiShock(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("X-PiShock-Api-Key") != "key" {
			w.WriteHeader(401)
			return
		}
		switch r.URL.Path {
		case "/Shockers":
			w.Write([]byte(`[{"ShockerId": 5, "Name": "Arm"}]`))
		case "/Share/GetShared":
			w.Write([]byte(`[{"Name": "Thigh", "ShareCode": "ABC", "OwnedBy": "sam"}]`))
		}
	}))
	defer srv.Close()
	got, err := listPiShock(context.Background(), srv.URL, "key")
	want := []FoundDevice{{ID: "5", Name: "Arm"}, {ID: "ABC", Name: "Thigh (shared by sam)", Share: true}}
	if err != nil || !reflect.DeepEqual(got, want) {
		t.Fatalf("got %+v, %v", got, err)
	}
	if _, err := listPiShock(context.Background(), srv.URL, "wrong"); err == nil || err.Error() != "API key not accepted (HTTP 401)" {
		t.Fatalf("wrong key: %v", err)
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
