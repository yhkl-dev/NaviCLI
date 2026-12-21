package config

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/spf13/viper"
)

// setupConfig isolates the loader from the developer's real config: HOME
// points at an empty temp dir (so $HOME/.config paths miss) and the process
// cwd holds the test config, if any.
func setupConfig(t *testing.T, contents string) {
	t.Helper()
	t.Setenv("HOME", t.TempDir())
	dir := t.TempDir()
	if contents != "" {
		if err := os.WriteFile(filepath.Join(dir, "config.toml"), []byte(contents), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	t.Chdir(dir)
	viper.Reset()
}

const validConfig = `
[server]
url = "http://navidrome.local:4533"
username = "user"
password = "secret"

[player]
http_timeout = 30
`

func TestLoadValid(t *testing.T) {
	setupConfig(t, validConfig)
	cfg, err := Load()
	if err != nil {
		t.Fatalf("Load: %v", err)
	}
	if cfg.Server.URL != "http://navidrome.local:4533" || cfg.Server.Username != "user" || cfg.Server.Password != "secret" {
		t.Fatalf("unexpected server config: %+v", cfg.Server)
	}
	if cfg.Player.HTTPTimeout != 30 {
		t.Fatalf("timeout: got %d, want 30", cfg.Player.HTTPTimeout)
	}
	// Unset keys must fall back to defaults.
	if cfg.UI.PageSize != 20 || cfg.UI.ProgressBarWidth != 30 {
		t.Fatalf("ui defaults not applied: %+v", cfg.UI)
	}
	if cfg.Client.ID != "navicli" || cfg.Client.APIVersion != "1.16.1" {
		t.Fatalf("client defaults not applied: %+v", cfg.Client)
	}
}

func TestLoadMissingFile(t *testing.T) {
	setupConfig(t, "")
	_, err := Load()
	if err == nil || !strings.Contains(err.Error(), "failed to read config file") {
		t.Fatalf("want read error, got %v", err)
	}
}

func TestLoadMissingOrEmptyCredentials(t *testing.T) {
	cases := map[string]string{
		"no password":    "[server]\nurl = \"http://h:1\"\nusername = \"u\"\n",
		"empty password": "[server]\nurl = \"http://h:1\"\nusername = \"u\"\npassword = \"\"\n",
		"empty username": "[server]\nurl = \"http://h:1\"\nusername = \"\"\npassword = \"p\"\n",
		"no url":         "[server]\nusername = \"u\"\npassword = \"p\"\n",
	}
	for name, body := range cases {
		t.Run(name, func(t *testing.T) {
			setupConfig(t, body)
			_, err := Load()
			if err == nil || !strings.Contains(err.Error(), "missing required config") {
				t.Fatalf("want missing-config error, got %v", err)
			}
		})
	}
}

func TestLoadInvalidURL(t *testing.T) {
	for _, raw := range []string{"localhost:4533", "ftp://host:21", "http://"} {
		t.Run(raw, func(t *testing.T) {
			setupConfig(t, "[server]\nurl = \""+raw+"\"\nusername = \"u\"\npassword = \"p\"\n")
			_, err := Load()
			if err == nil || !strings.Contains(err.Error(), "invalid server.url") {
				t.Fatalf("want url error for %q, got %v", raw, err)
			}
		})
	}
}

func TestLoadZeroTimeout(t *testing.T) {
	setupConfig(t, "[server]\nurl = \"http://h:1\"\nusername = \"u\"\npassword = \"p\"\n[player]\nhttp_timeout = 0\n")
	_, err := Load()
	if err == nil || !strings.Contains(err.Error(), "http_timeout") {
		t.Fatalf("want timeout error, got %v", err)
	}
}

func TestLoadInvalidPageSize(t *testing.T) {
	for _, size := range []string{"0", "-5"} {
		t.Run(size, func(t *testing.T) {
			setupConfig(t, "[server]\nurl = \"http://h:1\"\nusername = \"u\"\npassword = \"p\"\n[ui]\npage_size = "+size+"\n")
			_, err := Load()
			if err == nil || !strings.Contains(err.Error(), "ui.page_size") {
				t.Fatalf("want page_size error for %s, got %v", size, err)
			}
		})
	}
}
