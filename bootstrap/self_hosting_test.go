package bootstrap

import (
	"os"
	"path/filepath"
	"sync"
	"testing"

	"go.laravel.com/config"
	"go.laravel.com/crypt"
)

func configured(vars map[string]string) *config.Config {
	env := config.NewEnv(vars)
	cfg := config.FromEnv(env)
	applyDefaults(cfg, env, env.Bool("SAAS_ENABLED", false))

	return cfg
}

func TestASelfHostedInstallNeedsOnlyADatabase(t *testing.T) {
	cfg := configured(map[string]string{"DATABASE_URL": "postgres://sesame@localhost/sesame", "AWS_REGION": "eu-south-1"})

	if cfg.Session.Driver != "database" || cfg.Cache.Store != "database" {
		t.Errorf("session = %s, cache = %s", cfg.Session.Driver, cfg.Cache.Store)
	}
	if cfg.App.Name != "Sesame Mail" || cfg.Mail.FromName != "Sesame Mail" {
		t.Errorf("name = %q, from = %q", cfg.App.Name, cfg.Mail.FromName)
	}
	if cfg.Mail.Mailer != "sesame" || cfg.Mail.SES.Region != "eu-south-1" {
		t.Errorf("mailer = %s, ses region = %s", cfg.Mail.Mailer, cfg.Mail.SES.Region)
	}
}

func TestSettingsThatAreSetWin(t *testing.T) {
	cfg := configured(map[string]string{
		"DATABASE_URL":   "postgres://sesame@localhost/sesame",
		"SESSION_DRIVER": "redis",
		"CACHE_STORE":    "redis",
		"APP_NAME":       "Mailroom",
		"MAIL_MAILER":    "smtp",
	})

	if cfg.Session.Driver != "redis" || cfg.Cache.Store != "redis" || cfg.App.Name != "Mailroom" || cfg.Mail.Mailer != "smtp" {
		t.Errorf("session = %s, cache = %s, name = %s, mailer = %s", cfg.Session.Driver, cfg.Cache.Store, cfg.App.Name, cfg.Mail.Mailer)
	}
}

func TestSaasAndLocalKeepTheirOwnMailer(t *testing.T) {
	for _, vars := range []map[string]string{{"SAAS_ENABLED": "true"}, {"APP_ENV": "local"}} {
		if mailer := configured(vars).Mail.Mailer; mailer != "log" {
			t.Errorf("%v: mailer = %s", vars, mailer)
		}
	}
}

func TestWithoutADatabaseSessionsAndCacheStayInProcess(t *testing.T) {
	cfg := configured(nil)

	if cfg.Session.Driver != "cookie" || cfg.Cache.Store != "memory" {
		t.Errorf("session = %s, cache = %s", cfg.Session.Driver, cfg.Cache.Store)
	}
}

func TestTheKeyFileIsMadeOnceAndShared(t *testing.T) {
	path := filepath.Join(t.TempDir(), "storage", "app.key")

	keys := make([]string, 8)
	var wg sync.WaitGroup
	for i := range keys {
		wg.Go(func() {
			key, err := readOrCreateKey(path, crypt.AES256CBC)
			if err != nil {
				t.Error(err)
			}
			keys[i] = key
		})
	}
	wg.Wait()

	for _, key := range keys {
		if key != keys[0] {
			t.Fatalf("keys differ: %v", keys)
		}
	}
	if _, err := crypt.New(keys[0], crypt.AES256CBC); err != nil {
		t.Errorf("key = %q: %v", keys[0], err)
	}
	if info, err := os.Stat(path); err != nil || info.Mode().Perm() != 0o600 {
		t.Errorf("key file: %v %v", info.Mode(), err)
	}
}

func TestCloudAndAnExplicitKeyNeedNoKeyFile(t *testing.T) {
	dir := t.TempDir()
	for _, vars := range []map[string]string{{"LARAVEL_CLOUD": "true"}, {"APP_KEY": crypt.GenerateKey(crypt.AES256CBC)}} {
		vars["APP_BASE_PATH"] = dir
		useKeyFile(config.FromEnv(config.NewEnv(vars)))
	}

	if _, err := os.Stat(filepath.Join(dir, "storage", "app.key")); !os.IsNotExist(err) {
		t.Errorf("key file: %v", err)
	}
}
