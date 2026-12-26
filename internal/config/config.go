package config

import (
	"encoding/json"
	"fmt"
	"os"
)

func LoadConfig(path string) (*Config, error) {
	var cfg Config
	if path != "" {
		data, err := os.ReadFile(path)
		if err != nil {
			return nil, fmt.Errorf("read: %w", err)
		}
		if err := json.Unmarshal(data, &cfg); err != nil {
			return nil, fmt.Errorf("parse: %w", err)
		}
	}
	cfg.applyDefaults()
	return &cfg, nil
}

func DefaultConfig() *Config {
	var cfg Config
	cfg.applyDefaults()
	if cfg.Strategy.Chain == nil {
		cfg.Strategy.Chain = []string{}
	}
	return &cfg
}

func (c *Config) applyDefaults() {
	if c.Listen == "" {
		c.Listen = "127.0.0.1:1080"
	}
	// Default strategy split
	c.Strategy.ApplyDefaults()

	if c.DNS.Mode == "" {
		c.DNS.Mode = "system"
	}
	if c.DNS.TimeoutMS <= 0 {
		c.DNS.TimeoutMS = 5000
	}

	// Quad9 DoH defaults
	if c.DNS.DoH.URL == "" {
		c.DNS.DoH.URL = "https://dns.quad9.net/dns-query"
	}
	if c.DNS.DoH.SNI == "" {
		c.DNS.DoH.SNI = "dns.quad9.net"
	}
	if c.DNS.DoH.BootstrapIP == "" {
		c.DNS.DoH.BootstrapIP = "9.9.9.9"
	}

	// Quad9 DoT defaults
	if c.DNS.DoT.Addr == "" {
		c.DNS.DoT.Addr = "9.9.9.9:853"
	}
	if c.DNS.DoT.SNI == "" {
		c.DNS.DoT.SNI = "dns.quad9.net"
	}
	if c.DNS.DoT.BootstrapIP == "" {
		c.DNS.DoT.BootstrapIP = "9.9.9.9"
	}

	// Quad9 plain DNS default
	if c.DNS.Plain.Server == "" {
		c.DNS.Plain.Server = "9.9.9.9:53"
	}
}
