package main

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"sync"
	"testing"

	"github.com/zalando/go-keyring"
)

func TestPiShockShareInfo(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var body map[string]string
		json.NewDecoder(r.Body).Decode(&body)
		if r.URL.Path != "/api/GetShockerInfo" || body["Username"] != "me" || body["Apikey"] != "key" {
			w.Write([]byte("Not Authorized."))
			return
		}
		if body["Code"] != "ABC" {
			w.Write([]byte("This code doesn’t exist."))
			return
		}
		w.Write([]byte(`{"clientId": 1, "id": 5, "name": "Arm", "paused": false, "maxIntensity": 50, "maxDuration": 5, "online": true}`))
	}))
	defer srv.Close()
	if name, err := piShockShareInfo(context.Background(), srv.URL, "me", "key", " ABC "); err != nil || name != "Arm" {
		t.Fatalf("got %q, %v", name, err)
	}
	if _, err := piShockShareInfo(context.Background(), srv.URL, "me", "key", "XYZ"); err == nil || err.Error() != "This code doesn’t exist." {
		t.Fatalf("unknown code: %v", err)
	}
	if _, err := piShockShareInfo(context.Background(), srv.URL, "me", "wrong", "ABC"); err == nil || err.Error() != "Not Authorized." {
		t.Fatalf("wrong key: %v", err)
	}
}

func TestPiShockLegacyOperate(t *testing.T) {
	var got []map[string]any
	var mu sync.Mutex
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var body map[string]any
		json.NewDecoder(r.Body).Decode(&body)
		mu.Lock()
		got = append(got, body)
		mu.Unlock()
		if r.URL.Path != "/api/apioperate" {
			w.WriteHeader(404)
			return
		}
		if body["Code"] == "PAUSED" {
			w.Write([]byte("Shocker is Paused, unable to send command."))
			return
		}
		w.Write([]byte("Operation Succeeded."))
	}))
	defer srv.Close()
	c := defaultConfig()
	c.PiShock.URL, c.PiShock.Username, c.PiShock.APIKey = srv.URL, "me", "key"
	c.PiShock.ShareCodes = []string{"ABC"}
	if err := newPiShock(c).Send(context.Background(), &Command{"shock", 30, 1200}); err != nil {
		t.Fatal(err)
	}
	want := map[string]any{"Username": "me", "Apikey": "key", "Code": "ABC", "Name": "Noita Shock Plus",
		"Op": float64(0), "Intensity": float64(30), "Duration": float64(2)}
	if !reflect.DeepEqual(got[0], want) {
		t.Fatalf("sent %v", got[0])
	}
	c.PiShock.ShareCodes = []string{"PAUSED"}
	var refused *refusedError
	if err := newPiShock(c).Send(context.Background(), &Command{"vibrate", 30, 300}); !errors.As(err, &refused) {
		t.Fatalf("paused: %v", err)
	}
	for ms, s := range map[int]int{1: 1, 1000: 1, 1001: 2, 20000: 15} {
		if piShockSeconds(ms) != s {
			t.Errorf("%d ms became %d s", ms, piShockSeconds(ms))
		}
	}
	if b := piShockBase(&Config{}); b != piShockLegacyURL {
		t.Error(b)
	}
	c.PiShock.URL = "https://api.pishock.com"
	if b := piShockBase(c); b != piShockLegacyURL {
		t.Error("old V3 address kept:", b)
	}
}

func TestSecretsStayOutOfTheFile(t *testing.T) {
	keyring.MockInit()
	path := filepath.Join(t.TempDir(), "config.json")
	c := defaultConfig()
	c.PiShock.APIKey, c.OpenShock.Token = "pkey", "otok"
	if err := saveConfig(path, c); err != nil { // as an older version wrote it
		t.Fatal(err)
	}
	migrateSecrets(path)
	data, _ := os.ReadFile(path)
	if strings.Contains(string(data), "pkey") || strings.Contains(string(data), "otok") {
		t.Fatal("keys still in config.json")
	}
	loaded, err := loadConfig(path)
	if err != nil {
		t.Fatal(err)
	}
	if err := loadSecrets(loaded); err != nil || loaded.PiShock.APIKey != "pkey" || loaded.OpenShock.Token != "otok" {
		t.Fatalf("got %q %q, %v", loaded.PiShock.APIKey, loaded.OpenShock.Token, err)
	}
	loaded.OpenShock.Token = ""
	if err := saveWithSecrets(path, loaded); err != nil {
		t.Fatal(err)
	}
	if _, err := keyring.Get(keyringService, "openshock-api-token"); !errors.Is(err, keyring.ErrNotFound) {
		t.Fatal("cleared token still in the keyring")
	}
}
