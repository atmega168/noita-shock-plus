package main

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"strings"
)

// Config is config.json. Everything the settings page also has can be overridden from the game.
type Config struct {
	PiShock struct {
		Enabled      bool     `json:"enabled"`
		MaxIntensity int      `json:"max_intensity"`
		Username     string   `json:"username"`              // only to look up devices
		APIKey       string   `json:"api_key,omitempty"`     // kept in the system keyring, see secrets.go
		ShockerIDs   []string `json:"shocker_ids,omitempty"` // V3 IDs, not used by the legacy API; older files have them
		ShareCodes   []string `json:"share_codes"`
		URL          string   `json:"api_url"`
		// Names maps shocker IDs and share codes to the names shown in the window.
		Names map[string]string `json:"names,omitempty"`
	} `json:"pishock"`
	OpenShock struct {
		Enabled      bool              `json:"enabled"`
		MaxIntensity int               `json:"max_intensity"`
		Token        string            `json:"api_token,omitempty"`
		ShockerIDs   []string          `json:"shocker_ids"`
		URL          string            `json:"api_url"`
		Names        map[string]string `json:"names,omitempty"`
	} `json:"openshock"`
	Operation     string `json:"operation"`
	MaxDurationMs int    `json:"max_duration_ms"`
	CooldownMs    int    `json:"cooldown_ms"`
	Fire          struct {
		Enabled           bool `json:"enabled"`
		ShockIntensity    int  `json:"shock_intensity"`
		ShockMs           int  `json:"shock_ms"`
		IntervalMs        int  `json:"interval_ms"`
		VibrateIntensity  int  `json:"vibrate_intensity"`
		IgnoreHitsBelowMs int  `json:"ignore_hits_below_ms"`
	} `json:"fire"`
	NoitaSave string `json:"noita_save"`
}

func defaultConfig() *Config {
	c := &Config{Operation: "shock", MaxDurationMs: 2000, CooldownMs: 1000}
	c.PiShock.MaxIntensity = 25
	c.PiShock.ShareCodes = []string{}
	c.PiShock.URL = piShockLegacyURL
	c.OpenShock.MaxIntensity = 25
	c.OpenShock.ShockerIDs = []string{}
	c.OpenShock.URL = "https://api.openshock.app"
	c.Fire.Enabled = true
	c.Fire.ShockIntensity = 5
	c.Fire.ShockMs = 300
	c.Fire.IntervalMs = 500
	c.Fire.VibrateIntensity = 20
	c.Fire.IgnoreHitsBelowMs = 100
	return c
}

func parseConfig(data []byte) (*Config, error) {
	c := defaultConfig()
	d := json.NewDecoder(bytes.NewReader(bytes.TrimPrefix(data, []byte("\xef\xbb\xbf")))) // Notepad may add a BOM
	d.DisallowUnknownFields()                                                             // catches typos
	if err := d.Decode(c); err != nil {
		return nil, err
	}
	return c, c.validate()
}

// saveConfig writes the file. It goes through a temporary file, so the running program never
// reads half of it.
func saveConfig(path string, c *Config) error {
	if err := c.validate(); err != nil {
		return err
	}
	data, err := json.MarshalIndent(c, "", "    ")
	if err != nil {
		return err
	}
	tmp := path + ".tmp"
	if err := os.WriteFile(tmp, append(data, '\n'), 0o600); err != nil {
		return err
	}
	return os.Rename(tmp, path)
}

// loadConfig reads the file, or creates it with the defaults if there is none.
func loadConfig(path string) (*Config, error) {
	data, err := os.ReadFile(path)
	if errors.Is(err, os.ErrNotExist) {
		c := defaultConfig()
		data, _ = json.MarshalIndent(c, "", "    ")
		return c, os.WriteFile(path, append(data, '\n'), 0o600)
	}
	if err != nil {
		return nil, err
	}
	return parseConfig(data)
}

func (c *Config) validate() error {
	between := func(name string, v, lo, hi int) error {
		if v < lo || v > hi {
			return fmt.Errorf("%s must be between %d and %d", name, lo, hi)
		}
		return nil
	}
	if _, ok := operations[c.Operation]; !ok {
		return fmt.Errorf(`operation must be "shock", "vibrate" or "beep"`)
	}
	if c.Fire.ShockMs >= c.Fire.IntervalMs {
		return errors.New("fire: shock_ms must be shorter than interval_ms")
	}
	return errors.Join(
		between("pishock: max_intensity", c.PiShock.MaxIntensity, 1, 100),
		between("openshock: max_intensity", c.OpenShock.MaxIntensity, 1, 100),
		between("max_duration_ms", c.MaxDurationMs, 300, 15000),
		between("cooldown_ms", c.CooldownMs, 0, 60000),
		between("fire: shock_intensity", c.Fire.ShockIntensity, 1, 100),
		between("fire: vibrate_intensity", c.Fire.VibrateIntensity, 1, 100),
		between("fire: shock_ms", c.Fire.ShockMs, 100, 2000),
		between("fire: interval_ms", c.Fire.IntervalMs, 300, 10000),
	)
}

// withGame applies the settings page, sent as a flag named
// nsp_cfg_<use page>_<pishock>_<max>_<openshock>_<max>_<operation>_<fire>_<fire shock>_<max ms>_<cooldown>
func (c *Config) withGame(v []int) *Config {
	if len(v) != 10 || v[0] != 1 {
		return c
	}
	n := *c
	n.PiShock.Enabled, n.PiShock.MaxIntensity = v[1] == 1, v[2]
	n.OpenShock.Enabled, n.OpenShock.MaxIntensity = v[3] == 1, v[4]
	for name, code := range operations {
		if code == v[5] {
			n.Operation = name
		}
	}
	n.Fire.Enabled, n.Fire.ShockIntensity = v[6] == 1, v[7]
	n.MaxDurationMs, n.CooldownMs = v[8], v[9]
	if err := n.validate(); err != nil {
		logf("Ignoring the settings page: %v", err)
		return c
	}
	return &n
}

func (c *Config) piShockReady() error {
	if strings.TrimSpace(c.PiShock.Username) == "" || strings.TrimSpace(c.PiShock.APIKey) == "" {
		return errors.New("enter the PiShock username and API key")
	}
	if len(c.PiShock.ShareCodes) == 0 {
		return errors.New("add a PiShock share code")
	}
	return nil
}

func (c *Config) openShockReady() error {
	if strings.TrimSpace(c.OpenShock.Token) == "" {
		return errors.New("enter the OpenShock API token")
	}
	if len(c.OpenShock.ShockerIDs) == 0 {
		return errors.New("select an OpenShock device")
	}
	return nil
}
