package smoke

import (
	"fmt"
	"net/url"
	"os"
	"strings"
)

const DefaultTimeoutMS = 1000

func LoadConfig(path string) (Config, error) {
	raw, err := os.ReadFile(path)
	if err != nil {
		return Config{}, fmt.Errorf("read config: %w", err)
	}
	cfg, err := ParseConfig(raw)
	if err != nil {
		return Config{}, fmt.Errorf("config %s: %w", path, err)
	}
	return cfg, nil
}

func ParseConfig(raw []byte) (Config, error) {
	var cfg Config
	if err := decodeStrict(raw, &cfg); err != nil {
		return Config{}, err
	}
	if err := cfg.Validate(); err != nil {
		return Config{}, err
	}
	return cfg, nil
}

func (c *Config) Validate() error {
	c.Service = strings.TrimSpace(c.Service)
	c.Version = strings.TrimSpace(c.Version)
	c.ReleaseID = strings.TrimSpace(c.ReleaseID)
	if c.Schema != "" && c.Schema != SchemaVersion {
		return fmt.Errorf("unsupported schema %q", c.Schema)
	}
	if c.Service == "" {
		return fmt.Errorf("service is required")
	}
	if c.Version == "" {
		return fmt.Errorf("version is required")
	}
	if c.ReleaseID == "" {
		c.ReleaseID = c.Version
	}
	if len(c.Probes) == 0 {
		return fmt.Errorf("at least one probe is required")
	}

	seen := make(map[string]struct{}, len(c.Probes))
	for i := range c.Probes {
		probe := &c.Probes[i]
		probe.Name = strings.TrimSpace(probe.Name)
		probe.Method = strings.ToUpper(strings.TrimSpace(probe.Method))
		if probe.Method == "" {
			probe.Method = "GET"
		}
		if probe.Name == "" {
			return fmt.Errorf("probe[%d]: name is required", i)
		}
		if _, exists := seen[probe.Name]; exists {
			return fmt.Errorf("probe name %q is duplicated", probe.Name)
		}
		seen[probe.Name] = struct{}{}
		if probe.Method != "GET" && probe.Method != "HEAD" {
			return fmt.Errorf("probe %q: method %s is not read-only; use GET or HEAD", probe.Name, probe.Method)
		}
		parsed, err := url.Parse(strings.TrimSpace(probe.URL))
		if err != nil || (parsed.Scheme != "http" && parsed.Scheme != "https") || parsed.Host == "" {
			return fmt.Errorf("probe %q: url must be absolute http(s)", probe.Name)
		}
		probe.URL = parsed.String()
		if probe.TimeoutMS < 0 {
			return fmt.Errorf("probe %q: timeout_ms must not be negative", probe.Name)
		}
		if probe.TimeoutMS == 0 {
			probe.TimeoutMS = DefaultTimeoutMS
		}
		if probe.ExpectStatus == 0 {
			probe.ExpectStatus = 200
		}
		if probe.ExpectStatus < 100 || probe.ExpectStatus > 599 {
			return fmt.Errorf("probe %q: expect_status %d is invalid", probe.Name, probe.ExpectStatus)
		}
		if probe.MaxLatencyMS < 0 {
			return fmt.Errorf("probe %q: max_latency_ms must not be negative", probe.Name)
		}
		if probe.Method == "HEAD" &&
			(probe.ExpectBodyContains != "" || len(probe.FailOnBodyContains) > 0) {
			return fmt.Errorf("probe %q: HEAD probes cannot assert a body", probe.Name)
		}
	}
	return nil
}
