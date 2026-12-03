package config

import (
	"os"
	"path/filepath"
	"testing"
	"time"
)

func TestMissingFileGivesDefaults(t *testing.T) {
	cfg, err := Load(filepath.Join(t.TempDir(), "none.toml"))
	if err != nil {
		t.Fatal(err)
	}
	if cfg.Style.Font != "" || !cfg.PublicIP.Enabled || cfg.Interval.Duration != 5*time.Second {
		t.Fatalf("unexpected defaults: %+v", cfg)
	}
}

func TestOverrides(t *testing.T) {
	p := filepath.Join(t.TempDir(), "c.toml")
	data := "outputs = [\"eDP-1\"]\ninterval = \"2s\"\n[style]\nradius = 4\n[sections]\nprocesses = false\n"
	if err := os.WriteFile(p, []byte(data), 0o644); err != nil {
		t.Fatal(err)
	}
	cfg, err := Load(p)
	if err != nil {
		t.Fatal(err)
	}
	if len(cfg.Outputs) != 1 || cfg.Interval.Duration != 2*time.Second || cfg.Style.Radius != 4 || cfg.Sections.Processes {
		t.Fatalf("overrides not applied: %+v", cfg)
	}
	if !cfg.Sections.CPU || cfg.Style.Font != "" {
		t.Fatal("untouched keys lost their defaults")
	}
}

func TestRejectsBadInput(t *testing.T) {
	for _, data := range []string{"typo_key = 1\n", "layer = \"middle\"\n", "interval = \"10ms\"\n"} {
		p := filepath.Join(t.TempDir(), "c.toml")
		if err := os.WriteFile(p, []byte(data), 0o644); err != nil {
			t.Fatal(err)
		}
		if _, err := Load(p); err == nil {
			t.Errorf("%q: expected an error", data)
		}
	}
}
