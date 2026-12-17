package bootstrap

import (
	"bytes"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"time"

	"go.laravel.com/config"
	"go.laravel.com/crypt"
)

// localProxies are trusted when TRUSTED_PROXIES is unset, so a reverse proxy on the same machine, such as the Caddy
// that `sesame setup` installs, passes on the visitor's address and HTTPS. Laravel Cloud trusts its own.
var localProxies = []string{"127.0.0.1/32", "::1/128"}

// applyDefaults fills in what a self-hosted install would otherwise have to set. A variable that is set always wins,
// so an install that sets its own, such as on Laravel Cloud, sees no change.
func applyDefaults(cfg *config.Config, env *config.Env, saas bool) {
	unset := func(name string) bool {
		_, ok := env.Lookup(name)
		return !ok
	}

	// Sessions and cache live in the database Sesame already needs, so they survive restarts and every process
	// shares them.
	if cfg.Database.URL != "" {
		if unset("SESSION_DRIVER") {
			cfg.Session.Driver = "database"
		}
		if unset("CACHE_STORE") {
			cfg.Cache.Store = "database"
		}
	}
	if unset("APP_NAME") {
		cfg.App.Name = "Sesame Mail"
		if unset("MAIL_FROM_NAME") {
			cfg.Mail.FromName = cfg.App.Name
		}
	}
	if cfg.Mail.SES.Region == "" {
		cfg.Mail.SES.Region = env.String("AWS_REGION", "")
	}
	if unset("MAIL_MAILER") && !saas && cfg.App.Env != config.Local && cfg.App.Env != config.Testing {
		cfg.Mail.Mailer = "sesame"
	}
}

// useKeyFile keeps a generated APP_KEY in storage/app.key when none is set, so a self-hosted install has no key to
// make or lose track of. Laravel Cloud sets its own key and empties storage on each deploy, so it never gets one.
func useKeyFile(cfg *config.Config) {
	if cfg.App.Key != "" || cfg.App.Cloud || cfg.App.Env == config.Testing {
		return
	}

	path := filepath.Join(cfg.App.BasePath, "storage", "app.key")
	key, err := readOrCreateKey(path, cfg.App.Cipher)
	if err != nil {
		fmt.Fprintf(os.Stderr, "Couldn't keep the application key in %s: %v. Set APP_KEY instead.\n", path, err)
		return
	}
	cfg.App.Key = key
}

// readOrCreateKey reads the key at path, or creates it. Processes starting together agree on one key: only one can
// create the file, and the others wait for it to be written.
func readOrCreateKey(path string, cipher crypt.Cipher) (string, error) {
	for range 40 {
		raw, err := os.ReadFile(path)
		if err == nil {
			if key := string(bytes.TrimSpace(raw)); key != "" {
				return key, nil
			}
			time.Sleep(25 * time.Millisecond)
			continue
		}
		if !errors.Is(err, fs.ErrNotExist) {
			return "", err
		}

		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			return "", err
		}
		file, err := os.OpenFile(path, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o600)
		if errors.Is(err, fs.ErrExist) {
			continue
		}
		if err != nil {
			return "", err
		}
		key := crypt.GenerateKey(cipher)
		_, err = file.WriteString(key + "\n")

		return key, errors.Join(err, file.Close())
	}

	return "", errors.New("the file stays empty")
}
