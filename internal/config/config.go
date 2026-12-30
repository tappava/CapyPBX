// Package config loads the PBX's base configuration.
//
// The configuration is a JSON file in the data directory. If it is missing,
// a file with default values is written on first start. Everything that can
// be changed at runtime lives in the database (settings table);
// only values needed before the database is opened are kept here.
package config

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
)

// Config is the startup configuration.
type Config struct {
	// DataDir holds the database, logs, keys and recordings.
	DataDir string `json:"-"`

	HTTP HTTPConfig `json:"http"`
	SIP  SIPConfig  `json:"sip"`
	RTP  RTPConfig  `json:"rtp"`
	Log  LogConfig  `json:"log"`

	// DefaultLanguage is used for new users and for the login page.
	DefaultLanguage string `json:"default_language"`
}

type HTTPConfig struct {
	Listen string `json:"listen"`
}

type SIPConfig struct {
	// Realm for the phones' digest authentication.
	Realm string `json:"realm"`
	// UDP and TCP listen on the same address.
	Listen string `json:"listen"`
	// TLSListen stays empty as long as no certificate is set up.
	TLSListen string `json:"tls_listen"`
	TLSCert   string `json:"tls_cert"`
	TLSKey    string `json:"tls_key"`
	// ExternalIP is put into SDP and Contact. Empty = automatic.
	ExternalIP string `json:"external_ip"`
}

type RTPConfig struct {
	PortMin int `json:"port_min"`
	PortMax int `json:"port_max"`
}

type LogConfig struct {
	// Level per area, e.g. {"sip":"debug","http":"info"}. "default" applies to all others.
	Levels map[string]string `json:"levels"`
	// Retention of rotated files in days.
	RetentionDays int `json:"retention_days"`
	// Also write to the console.
	Console bool `json:"console"`
}

// Default returns sensible defaults for a fresh installation.
func Default() Config {
	return Config{
		HTTP: HTTPConfig{Listen: ":8080"},
		SIP: SIPConfig{
			Realm:     "capypbx",
			Listen:    ":5060",
			TLSListen: ":5061",
		},
		RTP: RTPConfig{PortMin: 10000, PortMax: 10999},
		Log: LogConfig{
			Levels:        map[string]string{"default": "info"},
			RetentionDays: 30,
			Console:       true,
		},
		DefaultLanguage: "de",
	}
}

// FileName is the name of the configuration file in the data directory.
const FileName = "capypbx.json"

// Load reads the configuration from dataDir. If the file does not exist, it
// is created with default values.
func Load(dataDir string) (Config, error) {
	if err := os.MkdirAll(dataDir, 0o750); err != nil {
		return Config{}, fmt.Errorf("create data directory: %w", err)
	}
	path := filepath.Join(dataDir, FileName)
	cfg := Default()
	b, err := os.ReadFile(path)
	switch {
	case errors.Is(err, os.ErrNotExist):
		out, _ := json.MarshalIndent(cfg, "", "  ")
		if err := os.WriteFile(path, out, 0o640); err != nil {
			return Config{}, fmt.Errorf("write configuration: %w", err)
		}
	case err != nil:
		return Config{}, fmt.Errorf("read configuration: %w", err)
	default:
		if err := json.Unmarshal(b, &cfg); err != nil {
			return Config{}, fmt.Errorf("configuration %s is not valid JSON: %w", path, err)
		}
	}
	cfg.DataDir = dataDir
	if err := cfg.Validate(); err != nil {
		return Config{}, err
	}
	return cfg, nil
}

// Validate checks for obvious mistakes.
func (c Config) Validate() error {
	if c.RTP.PortMin <= 0 || c.RTP.PortMax <= c.RTP.PortMin || c.RTP.PortMax > 65535 {
		return fmt.Errorf("rtp port range %d-%d is invalid", c.RTP.PortMin, c.RTP.PortMax)
	}
	if (c.RTP.PortMax-c.RTP.PortMin+1)%2 != 0 {
		// RTP uses even ports, RTCP the next odd one.
		return fmt.Errorf("rtp port range must contain an even number of ports")
	}
	if c.SIP.Realm == "" {
		return fmt.Errorf("sip.realm must not be empty")
	}
	return nil
}

// DefaultDataDir returns the data directory next to the executable.
func DefaultDataDir() string {
	exe, err := os.Executable()
	if err != nil {
		return "data"
	}
	return filepath.Join(filepath.Dir(exe), "data")
}

// Save writes the configuration to its file in the data directory.
func Save(c Config) error {
	if err := c.Validate(); err != nil {
		return err
	}
	out, err := json.MarshalIndent(c, "", "  ")
	if err != nil {
		return err
	}
	path := filepath.Join(c.DataDir, FileName)
	tmp := path + ".tmp"
	if err := os.WriteFile(tmp, append(out, '\n'), 0o640); err != nil {
		return err
	}
	return os.Rename(tmp, path)
}
