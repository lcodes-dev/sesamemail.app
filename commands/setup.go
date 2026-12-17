package commands

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"io/fs"
	"net"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"runtime"
	"strings"
	"time"

	"go.laravel.com/config"
	"go.laravel.com/console"
	"go.laravel.com/process"
)

// Setup prepares a Linux server to run Sesame: it fills in .env, makes a `sesame` system user, sets up PostgreSQL
// unless DATABASE_URL is set, puts Caddy in front for HTTPS, and installs a systemd service that runs `start`. Each
// step keeps what is already there, so running it again repairs or updates an install.
type Setup struct {
	domain  string
	noProxy bool
}

const (
	serviceUser   = "sesame"
	servicePath   = "/etc/systemd/system/sesame.service"
	caddyfilePath = "/etc/caddy/Caddyfile"
	managedMark   = "# Managed by sesame setup"
	localAddress  = "127.0.0.1:8000"
	socketURL     = "postgres:///sesame?host=/var/run/postgresql"
)

func (*Setup) Name() string { return "setup" }
func (*Setup) Description() string {
	return "Set this Linux server up to run Sesame: PostgreSQL, HTTPS with Caddy, and a systemd service (run with sudo)"
}

func (s *Setup) Flags(flags *flag.FlagSet) {
	flags.StringVar(&s.domain, "domain", "", "The `domain` Sesame answers on, such as mail.example.com")
	flags.BoolVar(&s.noProxy, "no-proxy", false, "Leave HTTPS to your own reverse proxy in front of "+localAddress)
}

func (s *Setup) Run(ctx context.Context, c *console.Console) error {
	if config.From(ctx).App.Cloud {
		c.Error("Laravel Cloud runs Sesame itself: there's nothing to set up on the server.")
		return console.Exit(1)
	}
	if runtime.GOOS != "linux" || os.Geteuid() != 0 {
		c.Error("Run setup as root on the Linux server that will run Sesame: sudo ./sesame setup")
		return console.Exit(1)
	}
	if _, err := os.Stat("/run/systemd/system"); err != nil {
		c.Error("setup runs Sesame as a systemd service, and systemd isn't running here. In a container, use deploy/compose.yml.")
		return console.Exit(1)
	}

	dir, err := installDir()
	if err != nil {
		return err
	}
	envPath := filepath.Join(dir, ".env")
	env, err := os.ReadFile(envPath)
	if err != nil && !errors.Is(err, fs.ErrNotExist) {
		return err
	}
	dotenv := string(env)

	domain, err := s.chooseDomain(ctx, c, dotenv)
	if err != nil {
		return err
	}

	c.Step("Writing " + envPath)
	dotenv = upsertEnv(dotenv, "APP_URL", "https://"+domain)
	if envValue(dotenv, "APP_ENV") == "" {
		dotenv = upsertEnv(dotenv, "APP_ENV", "production")
	}

	if err := ensureUser(ctx, c, dir); err != nil {
		return err
	}
	if envValue(dotenv, "DATABASE_URL") == "" && os.Getenv("DATABASE_URL") == "" {
		if err := ensurePostgres(ctx, c); err != nil {
			return err
		}
		dotenv = upsertEnv(dotenv, "DATABASE_URL", socketURL)
	}
	if err := os.WriteFile(envPath, []byte(dotenv), 0o600); err != nil {
		return err
	}
	if err := run(ctx, c, "chown", "-R", serviceUser+":"+serviceUser, envPath, filepath.Join(dir, "storage")); err != nil {
		return err
	}

	if !s.noProxy {
		if err := ensureCaddy(ctx, c, domain); err != nil {
			return err
		}
	} else {
		c.Info("Point your HTTPS proxy for " + domain + " at http://" + localAddress + ".")
	}
	checkFirewall(ctx, c)
	checkDNS(c, domain)

	if err := ensureService(ctx, c, dir); err != nil {
		return err
	}
	if !waitUntilUp(ctx, 90*time.Second) {
		c.Error("Sesame didn't come up. See why with: journalctl -u sesame -n 50")
		return console.Exit(1)
	}
	c.Success("Sesame is running.")

	_, _ = process.Stdout(c.Stdout()).Stderr(c.Stderr()).Run(ctx, "runuser", "-u", serviceUser, "--", filepath.Join(dir, "sesame"), "doctor")

	return nil
}

func (s *Setup) chooseDomain(ctx context.Context, c *console.Console, dotenv string) (string, error) {
	domain := s.domain
	if domain == "" {
		domain = hostOf(envValue(dotenv, "APP_URL"))
	}
	if domain == "" || domain == "localhost" {
		answer, err := c.Ask(ctx, "Which domain will Sesame answer on?",
			console.Placeholder("mail.example.com"),
			console.Hint("Point its DNS A record at this server. Pass --domain to skip this question."),
			console.Required())
		if err != nil {
			return "", err
		}
		domain = answer
	}
	domain = hostOf(domain)
	if !validDomain.MatchString(domain) {
		return "", console.Usagef("%q isn't a domain name, such as mail.example.com", domain)
	}

	return domain, nil
}

var validDomain = regexp.MustCompile(`^([a-z0-9]([a-z0-9-]*[a-z0-9])?\.)+[a-z]{2,}$`)

// hostOf is the host name in a URL or a bare domain, in lower case.
func hostOf(value string) string {
	value = strings.ToLower(strings.TrimSpace(value))
	value = strings.TrimPrefix(strings.TrimPrefix(value, "https://"), "http://")
	value, _, _ = strings.Cut(value, "/")
	if host, _, err := net.SplitHostPort(value); err == nil {
		return host
	}

	return value
}

// installDir is the folder the binary is in, which holds its .env, public and storage folders.
func installDir() (string, error) {
	executable, err := os.Executable()
	if err != nil {
		return "", err
	}
	executable, err = filepath.EvalSymlinks(executable)

	return filepath.Dir(executable), err
}

func ensureUser(ctx context.Context, c *console.Console, dir string) error {
	if res, err := process.Run(ctx, "id", "-u", serviceUser); err == nil && res.Successful() {
		return nil
	}
	c.Step("Creating the " + serviceUser + " system user")

	return run(ctx, c, "useradd", "--system", "--home-dir", dir, "--no-create-home", "--shell", "/usr/sbin/nologin", serviceUser)
}

func ensurePostgres(ctx context.Context, c *console.Console) error {
	if _, err := exec.LookPath("psql"); err != nil {
		if _, err := exec.LookPath("apt-get"); err != nil {
			c.Error("setup installs PostgreSQL with apt (Debian or Ubuntu). Install PostgreSQL yourself, set DATABASE_URL in .env, and run setup again.")
			return console.Exit(1)
		}
		c.Step("Installing PostgreSQL")
		if err := apt(ctx, c, "update"); err != nil {
			return err
		}
		if !installPostgres18(ctx, c) {
			c.Warn("PostgreSQL 18 isn't available here, so setup installs your distribution's PostgreSQL.")
			if err := apt(ctx, c, "install", "-y", "postgresql"); err != nil {
				return err
			}
		}
	}
	if err := run(ctx, c, "systemctl", "enable", "--now", "postgresql"); err != nil {
		return err
	}

	c.Step("Creating the sesame database")
	if !postgresHas(ctx, "SELECT 1 FROM pg_roles WHERE rolname = 'sesame'") {
		if err := run(ctx, c, "runuser", "-u", "postgres", "--", "createuser", serviceUser); err != nil {
			return err
		}
	}
	if !postgresHas(ctx, "SELECT 1 FROM pg_database WHERE datname = 'sesame'") {
		return run(ctx, c, "runuser", "-u", "postgres", "--", "createdb", "--owner", serviceUser, "sesame")
	}

	return nil
}

// installPostgres18 adds PostgreSQL's own apt repository, which has the version Sesame is tested on.
func installPostgres18(ctx context.Context, c *console.Console) bool {
	const script = "/usr/share/postgresql-common/pgdg/apt.postgresql.org.sh"

	return apt(ctx, c, "install", "-y", "postgresql-common") == nil &&
		run(ctx, c, script, "-y") == nil &&
		apt(ctx, c, "install", "-y", "postgresql-18") == nil
}

func postgresHas(ctx context.Context, query string) bool {
	res, err := process.Run(ctx, "runuser", "-u", "postgres", "--", "psql", "-tAc", query)

	return err == nil && res.Successful() && strings.TrimSpace(res.Output) == "1"
}

func ensureCaddy(ctx context.Context, c *console.Console, domain string) error {
	existing, err := os.ReadFile(caddyfilePath)
	managed := errors.Is(err, fs.ErrNotExist) || strings.Contains(string(existing), managedMark) || isCaddyDefault(string(existing))
	if !managed {
		c.Warn(caddyfilePath + " has your own settings, so setup leaves it alone. Add this site to it:")
		c.Line(caddyfile(domain))
		return nil
	}
	if _, err := exec.LookPath("caddy"); err != nil {
		if busy := portsInUse(); busy != "" {
			c.Warn("Something else already listens on " + busy + ", so setup doesn't install Caddy. Point that proxy for " + domain + " at http://" + localAddress + ".")
			return nil
		}
		if _, err := exec.LookPath("apt-get"); err != nil {
			c.Warn("setup installs Caddy with apt. Install a reverse proxy yourself and point " + domain + " at http://" + localAddress + ".")
			return nil
		}
		c.Step("Installing Caddy for HTTPS")
		if err := apt(ctx, c, "install", "-y", "caddy"); err != nil {
			return err
		}
	}

	c.Step("Serving https://" + domain + " with Caddy")
	if err := os.MkdirAll(filepath.Dir(caddyfilePath), 0o755); err != nil {
		return err
	}
	if err := os.WriteFile(caddyfilePath, []byte(caddyfile(domain)), 0o644); err != nil {
		return err
	}
	if err := run(ctx, c, "systemctl", "enable", "caddy"); err != nil {
		return err
	}

	return run(ctx, c, "systemctl", "reload-or-restart", "caddy")
}

func caddyfile(domain string) string {
	return managedMark + "\n" + domain + " {\n\treverse_proxy " + localAddress + "\n}\n"
}

// isCaddyDefault recognizes the welcome page Caddy's package installs, which setup may replace.
func isCaddyDefault(contents string) bool {
	return strings.Contains(contents, "The Caddyfile is an easy way to configure your Caddy web server.")
}

// portsInUse names the web ports another program holds, or "" when both are free.
func portsInUse() string {
	var busy []string
	for _, port := range []string{"80", "443"} {
		listener, err := net.Listen("tcp", ":"+port)
		if err != nil {
			busy = append(busy, "port "+port)
			continue
		}
		listener.Close()
	}

	return strings.Join(busy, " and ")
}

func checkFirewall(ctx context.Context, c *console.Console) {
	res, err := process.Run(ctx, "ufw", "status")
	if err != nil || !strings.Contains(res.Output, "Status: active") {
		return
	}
	if !strings.Contains(res.Output, "80") || !strings.Contains(res.Output, "443") {
		c.Warn("The ufw firewall is on. Let the web in with: sudo ufw allow 80,443/tcp")
	}
}

func checkDNS(c *console.Console, domain string) {
	addresses, err := net.LookupHost(domain)
	if err != nil || len(addresses) == 0 {
		c.Warn(domain + " doesn't resolve yet. Point its A record at this server; HTTPS starts working once it does.")
		return
	}
	c.Info(domain + " points at " + strings.Join(addresses, ", ") + ". If that isn't this server, fix its A record.")
}

func ensureService(ctx context.Context, c *console.Console, dir string) error {
	c.Step("Installing the sesame service")
	if err := os.WriteFile(servicePath, []byte(serviceUnit(dir)), 0o644); err != nil {
		return err
	}
	for _, args := range [][]string{{"daemon-reload"}, {"enable", "sesame"}, {"restart", "sesame"}} {
		if err := run(ctx, c, "systemctl", args...); err != nil {
			return err
		}
	}

	return nil
}

func serviceUnit(dir string) string {
	return fmt.Sprintf(`[Unit]
Description=Sesame Mail
After=network-online.target postgresql.service
Wants=network-online.target

[Service]
User=%s
WorkingDirectory=%s
ExecStart=%s start
Restart=always
RestartSec=5
TimeoutStopSec=60

[Install]
WantedBy=multi-user.target
`, serviceUser, dir, filepath.Join(dir, "sesame"))
}

func waitUntilUp(ctx context.Context, limit time.Duration) bool {
	client := http.Client{Timeout: 2 * time.Second}
	for deadline := time.Now().Add(limit); time.Now().Before(deadline); time.Sleep(time.Second) {
		request, err := http.NewRequestWithContext(ctx, http.MethodGet, "http://"+localAddress+"/up", nil)
		if err != nil {
			return false
		}
		if response, err := client.Do(request); err == nil {
			response.Body.Close()
			if response.StatusCode == http.StatusOK {
				return true
			}
		}
	}

	return false
}

func apt(ctx context.Context, c *console.Console, args ...string) error {
	_, err := process.EnsureSuccessful().
		Timeout(15*time.Minute).
		Env("DEBIAN_FRONTEND", "noninteractive").
		Stdout(c.Stdout()).
		Stderr(c.Stderr()).
		Run(ctx, "apt-get", args...)

	return err
}

func run(ctx context.Context, c *console.Console, program string, args ...string) error {
	_, err := process.EnsureSuccessful().Timeout(5*time.Minute).Stdout(c.Stdout()).Stderr(c.Stderr()).Run(ctx, program, args...)

	return err
}

// envLine matches the line of a .env file that sets a variable, as key:generate does.
func envLine(name string) *regexp.Regexp {
	return regexp.MustCompile(`(?m)^[ \t]*(?:export[ \t]+)?` + regexp.QuoteMeta(name) + `[ \t]*=.*$`)
}

// upsertEnv sets name to value in a .env file's contents, keeping every other line as it is.
func upsertEnv(contents, name, value string) string {
	line := name + "=" + value
	if pattern := envLine(name); pattern.MatchString(contents) {
		return pattern.ReplaceAllLiteralString(contents, line)
	}
	if contents != "" && !strings.HasSuffix(contents, "\n") {
		contents += "\n"
	}

	return contents + line + "\n"
}

// envValue is name's value in a .env file's contents, or "" when it isn't set.
func envValue(contents, name string) string {
	match := envLine(name).FindString(contents)
	_, value, _ := strings.Cut(match, "=")

	return strings.Trim(strings.TrimSpace(value), `"'`)
}
