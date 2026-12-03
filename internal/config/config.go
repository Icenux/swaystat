// Package config loads ~/.config/swaystat/config.toml. Every key is
// optional; missing keys keep the defaults from Default().
package config

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"time"

	"github.com/BurntSushi/toml"
)

type Config struct {
	// Outputs limits the panel to these connectors (e.g. "eDP-1");
	// empty means every monitor.
	Outputs     []string `toml:"outputs"`
	Layer       string   `toml:"layer"` // background, bottom, top, overlay
	Interval    Duration `toml:"interval"`
	MarginTop   int      `toml:"margin_top"`
	MarginRight int      `toml:"margin_right"`
	// MinWidth is the narrowest the panel gets, in logical pixels.
	MinWidth int `toml:"min_width"`

	Style      Style      `toml:"style"`
	Thresholds Thresholds `toml:"thresholds"`
	Sections   Sections   `toml:"sections"`
	Disk       Disk       `toml:"disk"`
	Network    Network    `toml:"network"`
	PublicIP   PublicIP   `toml:"public_ip"`
	Containers Containers `toml:"containers"`
	Processes  Processes  `toml:"processes"`
}

type Style struct {
	Font       string  `toml:"font"` // Pango font description; "" = the desktop UI font
	LineHeight float64 `toml:"line_height"`
	// SectionGap is the empty space between sections, as a fraction of a line.
	SectionGap float64 `toml:"section_gap"`
	PaddingX   int     `toml:"padding_x"`
	PaddingY   int     `toml:"padding_y"`
	Radius     int     `toml:"radius"`
	Background string  `toml:"background"` // #rrggbbaa
	Text       string  `toml:"text"`
	Label      string  `toml:"label"`
	Dim        string  `toml:"dim"`
	OK         string  `toml:"ok"`
	Warn       string  `toml:"warn"`
	Crit       string  `toml:"crit"`
}

type Thresholds struct {
	Warn     int `toml:"warn"` // percent
	Crit     int `toml:"crit"`
	TempWarn int `toml:"temp_warn"` // °C
	TempCrit int `toml:"temp_crit"`
}

type Sections struct {
	CPU        bool `toml:"cpu"`
	Memory     bool `toml:"memory"`
	Swap       bool `toml:"swap"`
	Disk       bool `toml:"disk"`
	System     bool `toml:"system"` // uptime + battery
	Network    bool `toml:"network"`
	Containers bool `toml:"containers"`
	Processes  bool `toml:"processes"`
}

type Disk struct {
	Path string `toml:"path"`
}

type Network struct {
	// Interface to report; empty follows the default route.
	Interface string `toml:"interface"`
	// Refresh for SSID and Tailscale, which need external commands.
	Refresh Duration `toml:"refresh"`
}

type PublicIP struct {
	Enabled bool     `toml:"enabled"`
	URL     string   `toml:"url"`
	Refresh Duration `toml:"refresh"`
}

type Containers struct {
	// Socket of the Docker-compatible API; empty tries DOCKER_HOST,
	// /var/run/docker.sock and the rootless Podman socket.
	Socket  string   `toml:"socket"`
	Refresh Duration `toml:"refresh"`
}

type Processes struct {
	Count int `toml:"count"`
}

func Default() Config {
	return Config{
		Layer:       "bottom",
		Interval:    Duration{5 * time.Second},
		MarginTop:   40,
		MarginRight: 40,
		MinWidth:    220,
		Style: Style{
			Font:       "",
			LineHeight: 1.45,
			SectionGap: 0.4,
			PaddingX:   15,
			PaddingY:   13,
			Radius:     12,
			Background: "#0000008c",
			Text:       "#33ff33",
			Label:      "#4da6ff",
			Dim:        "#3a3a3a",
			OK:         "#33ff33",
			Warn:       "#ffa500",
			Crit:       "#ff3333",
		},
		Thresholds: Thresholds{Warn: 60, Crit: 85, TempWarn: 80, TempCrit: 90},
		Sections: Sections{
			CPU: true, Memory: true, Swap: true, Disk: true,
			System: true, Network: true, Containers: true, Processes: true,
		},
		Disk:       Disk{Path: "/"},
		Network:    Network{Refresh: Duration{30 * time.Second}},
		PublicIP:   PublicIP{Enabled: true, URL: "https://icanhazip.com", Refresh: Duration{5 * time.Minute}},
		Containers: Containers{Refresh: Duration{30 * time.Second}},
		Processes:  Processes{Count: 3},
	}
}

// DefaultPath is $XDG_CONFIG_HOME/swaystat/config.toml.
func DefaultPath() string {
	dir, err := os.UserConfigDir()
	if err != nil {
		return ""
	}
	return filepath.Join(dir, "swaystat", "config.toml")
}

// Load reads path over the defaults. A missing file is not an error.
func Load(path string) (Config, error) {
	cfg := Default()
	if path == "" {
		return cfg, nil
	}
	md, err := toml.DecodeFile(path, &cfg)
	if errors.Is(err, fs.ErrNotExist) {
		return cfg, nil
	}
	if err != nil {
		return cfg, fmt.Errorf("%s: %w", path, err)
	}
	if undec := md.Undecoded(); len(undec) > 0 {
		return cfg, fmt.Errorf("%s: unknown key %q", path, undec[0].String())
	}
	return cfg, cfg.validate()
}

func (c Config) validate() error {
	switch c.Layer {
	case "background", "bottom", "top", "overlay":
	default:
		return fmt.Errorf("layer: %q is not background, bottom, top or overlay", c.Layer)
	}
	if c.Interval.Duration < 500*time.Millisecond {
		return fmt.Errorf("interval: %s is below 500ms", c.Interval)
	}
	if c.Thresholds.Warn > c.Thresholds.Crit {
		return errors.New("thresholds: warn is above crit")
	}
	return nil
}

// Duration accepts TOML strings like "5s" or "2m".
type Duration struct{ time.Duration }

func (d *Duration) UnmarshalText(b []byte) error {
	v, err := time.ParseDuration(string(b))
	if err != nil {
		return err
	}
	d.Duration = v
	return nil
}

func (d Duration) MarshalText() ([]byte, error) { return []byte(d.String()), nil }
