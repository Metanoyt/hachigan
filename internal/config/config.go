package config

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"time"

	"gopkg.in/yaml.v3"
)

type Config struct {
	Kubeconfig      string              `yaml:"kubeconfig"`
	RefreshInterval time.Duration       `yaml:"-"`
	Namespaces      []string            `yaml:"namespaces"`
	Observability   ObservabilityConfig `yaml:"observability"`

	RefreshIntervalRaw string `yaml:"refreshInterval"`
}

type ObservabilityConfig struct {
	PrometheusEndpoint string        `yaml:"prometheusEndpoint"`
	LokiEndpoint       string        `yaml:"lokiEndpoint"`
	RefreshInterval    time.Duration `yaml:"-"`
	RequestTimeout     time.Duration `yaml:"-"`
	LogLookback        time.Duration `yaml:"-"`

	RefreshIntervalRaw string `yaml:"refreshInterval"`
	RequestTimeoutRaw  string `yaml:"requestTimeout"`
	LogLookbackRaw     string `yaml:"logLookback"`
}

func Default() Config {
	return Config{
		RefreshInterval: 30 * time.Second,
		Observability: ObservabilityConfig{
			PrometheusEndpoint: "http://localhost:9090",
			LokiEndpoint:       "http://localhost:3100",
			RefreshInterval:    30 * time.Second,
			RequestTimeout:     5 * time.Second,
			LogLookback:        15 * time.Minute,
		},
	}
}

func Load(path string) (Config, error) {
	cfg := Default()
	if path == "" {
		return cfg, nil
	}

	data, err := os.ReadFile(path)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return cfg, nil
		}
		return Config{}, err
	}
	if err := yaml.Unmarshal(data, &cfg); err != nil {
		return Config{}, err
	}
	if err := parseDurations(&cfg); err != nil {
		return Config{}, err
	}
	if cfg.RefreshInterval == 0 {
		cfg.RefreshInterval = Default().RefreshInterval
	}
	if cfg.Observability.RefreshInterval == 0 {
		cfg.Observability.RefreshInterval = Default().Observability.RefreshInterval
	}
	if cfg.Observability.RequestTimeout == 0 {
		cfg.Observability.RequestTimeout = Default().Observability.RequestTimeout
	}
	if cfg.Observability.LogLookback == 0 {
		cfg.Observability.LogLookback = Default().Observability.LogLookback
	}
	if cfg.Observability.PrometheusEndpoint == "" {
		cfg.Observability.PrometheusEndpoint = Default().Observability.PrometheusEndpoint
	}
	if cfg.Observability.LokiEndpoint == "" {
		cfg.Observability.LokiEndpoint = Default().Observability.LokiEndpoint
	}
	if strings.HasPrefix(cfg.Kubeconfig, "~/") || strings.HasPrefix(cfg.Kubeconfig, `~\`) {
		home, err := os.UserHomeDir()
		if err != nil {
			return Config{}, err
		}
		cfg.Kubeconfig = filepath.Join(home, cfg.Kubeconfig[2:])
	}
	return cfg, nil
}

func parseDurations(cfg *Config) error {
	if cfg.RefreshIntervalRaw != "" {
		duration, err := time.ParseDuration(cfg.RefreshIntervalRaw)
		if err != nil {
			return err
		}
		cfg.RefreshInterval = duration
	}
	if cfg.Observability.RefreshIntervalRaw != "" {
		duration, err := time.ParseDuration(cfg.Observability.RefreshIntervalRaw)
		if err != nil {
			return err
		}
		cfg.Observability.RefreshInterval = duration
	}
	if cfg.Observability.RequestTimeoutRaw != "" {
		duration, err := time.ParseDuration(cfg.Observability.RequestTimeoutRaw)
		if err != nil {
			return err
		}
		cfg.Observability.RequestTimeout = duration
	}
	if cfg.Observability.LogLookbackRaw != "" {
		duration, err := time.ParseDuration(cfg.Observability.LogLookbackRaw)
		if err != nil {
			return err
		}
		cfg.Observability.LogLookback = duration
	}
	return nil
}
