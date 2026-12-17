package main

import (
	"errors"
	"fmt"
	"os"

	"github.com/zalando/go-keyring"
)

// The PiShock API key and the OpenShock API token live in the system keyring (Windows Credential
// Manager, the macOS Keychain, or the Secret Service on Linux), not in config.json.

const keyringService = "noita-shock-plus"

type secretField struct {
	user  string
	value func(*Config) *string
}

var secretFields = []secretField{
	{"pishock-api-key", func(c *Config) *string { return &c.PiShock.APIKey }},
	{"openshock-api-token", func(c *Config) *string { return &c.OpenShock.Token }},
}

// loadSecrets fills in the keys from the keyring. A key still in config.json (from an older
// version) is kept as it is.
func loadSecrets(c *Config) error {
	var errs []error
	for _, f := range secretFields {
		if *f.value(c) != "" {
			continue
		}
		v, err := keyring.Get(keyringService, f.user)
		switch {
		case err == nil:
			*f.value(c) = v
		case !errors.Is(err, keyring.ErrNotFound):
			errs = append(errs, err)
		}
	}
	if len(errs) > 0 {
		return fmt.Errorf("system keyring: %w", errs[0])
	}
	return nil
}

// storeSecrets writes the keys to the keyring. An empty key is removed from it.
func storeSecrets(c *Config) error {
	for _, f := range secretFields {
		var err error
		if v := *f.value(c); v != "" {
			err = keyring.Set(keyringService, f.user, v)
		} else if err = keyring.Delete(keyringService, f.user); errors.Is(err, keyring.ErrNotFound) {
			err = nil
		}
		if err != nil {
			return fmt.Errorf("system keyring: %w", err)
		}
	}
	return nil
}

// withoutSecrets returns a copy of c without the keys, for writing to config.json.
func withoutSecrets(c *Config) *Config {
	n := *c
	for _, f := range secretFields {
		*f.value(&n) = ""
	}
	return &n
}

// saveWithSecrets stores the keys in the keyring and the rest in config.json.
func saveWithSecrets(path string, c *Config) error {
	if err := c.validate(); err != nil {
		return err
	}
	if err := storeSecrets(c); err != nil {
		return err
	}
	return saveConfig(path, withoutSecrets(c))
}

// migrateSecrets moves keys that an older version wrote into config.json to the keyring.
func migrateSecrets(path string) {
	if _, err := os.Stat(path); err != nil {
		return
	}
	c, err := loadConfig(path)
	if err != nil {
		return // reported when the program reads the file
	}
	if c.PiShock.APIKey == "" && c.OpenShock.Token == "" {
		return
	}
	if err := loadSecrets(c); err == nil {
		err = saveWithSecrets(path, c)
	}
	if err != nil {
		logf("The keys stay in config.json for now: %v", err)
		return
	}
	logf("Moved the keys from config.json to the system keyring")
}
