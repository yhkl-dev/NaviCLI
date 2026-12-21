package config

import (
	"fmt"
	"net/url"

	"github.com/spf13/viper"
)

func Load() (*Config, error) {
	viper.SetConfigName("config")
	viper.SetConfigType("toml")
	viper.AddConfigPath("$HOME/.config/navicli/")
	viper.AddConfigPath("$HOME/.config/")
	viper.AddConfigPath(".")

	defaults := DefaultConfig()
	viper.SetDefault("ui.page_size", defaults.UI.PageSize)
	viper.SetDefault("ui.progress_bar_width", defaults.UI.ProgressBarWidth)
	viper.SetDefault("player.http_timeout", defaults.Player.HTTPTimeout)
	viper.SetDefault("client.id", defaults.Client.ID)
	viper.SetDefault("client.api_version", defaults.Client.APIVersion)

	if err := viper.ReadInConfig(); err != nil {
		return nil, fmt.Errorf("failed to read config file: %w", err)
	}

	required := []string{
		"server.url",
		"server.username",
		"server.password",
	}
	for _, key := range required {
		// IsSet alone passes for empty strings, which would then fail every
		// request with an opaque error; catch them here instead.
		if !viper.IsSet(key) || viper.GetString(key) == "" {
			return nil, fmt.Errorf("missing required config: %s", key)
		}
	}

	var cfg Config
	if err := viper.Unmarshal(&cfg); err != nil {
		return nil, fmt.Errorf("failed to unmarshal config: %w", err)
	}

	if err := validateServerURL(cfg.Server.URL); err != nil {
		return nil, err
	}
	// Zero or negative would mean "no timeout": requests could hang forever.
	if cfg.Player.HTTPTimeout <= 0 {
		return nil, fmt.Errorf("player.http_timeout must be greater than 0 (got %d)", cfg.Player.HTTPTimeout)
	}
	if cfg.UI.PageSize <= 0 {
		return nil, fmt.Errorf("ui.page_size must be greater than 0 (got %d)", cfg.UI.PageSize)
	}

	return &cfg, nil
}

func validateServerURL(raw string) error {
	u, err := url.Parse(raw)
	if err != nil {
		return fmt.Errorf("invalid server.url %q: %w", raw, err)
	}
	if (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" {
		return fmt.Errorf("invalid server.url %q: must be an http(s) URL, e.g. http://navidrome.local:4533", raw)
	}
	return nil
}
