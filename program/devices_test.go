package main

import (
	"context"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"reflect"
	"testing"
)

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
