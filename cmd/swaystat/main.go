// Command swaystat draws a system-stats panel on the desktop layer of a
// wlr-layer-shell compositor such as Sway.
package main

import (
	"flag"
	"fmt"
	"os"

	"github.com/Icenux/swaystat/internal/config"
	"github.com/Icenux/swaystat/internal/panel"
	"github.com/Icenux/swaystat/internal/stats"
	"github.com/Icenux/swaystat/internal/ui"
)

var version = "dev" // set with -ldflags "-X main.version=..."

var layers = map[string]ui.Layer{
	"background": ui.LayerBackground,
	"bottom":     ui.LayerBottom,
	"top":        ui.LayerTop,
	"overlay":    ui.LayerOverlay,
}

func main() {
	cfgPath := flag.String("config", config.DefaultPath(), "config file")
	layer := flag.String("layer", "", "override the configured layer (background, bottom, top, overlay)")
	showVersion := flag.Bool("version", false, "print the version and exit")
	flag.Parse()

	if *showVersion {
		fmt.Println("swaystat", version)
		return
	}

	cfg, err := config.Load(*cfgPath)
	if err != nil {
		fmt.Fprintln(os.Stderr, "swaystat:", err)
		os.Exit(2)
	}
	if *layer != "" {
		cfg.Layer = *layer
	}
	l, ok := layers[cfg.Layer]
	if !ok {
		fmt.Fprintf(os.Stderr, "swaystat: unknown layer %q\n", cfg.Layer)
		os.Exit(2)
	}

	if !ui.Init() {
		os.Exit(1)
	}
	if cfg.Style.Font == "" {
		cfg.Style.Font = ui.SystemFont()
	}
	if cfg.Style.Font == "" {
		cfg.Style.Font = "Sans 10"
	}

	col := stats.New(cfg)
	p := panel.New(cfg, col)

	os.Exit(ui.Run(ui.Options{
		Layer:       l,
		MarginTop:   cfg.MarginTop,
		MarginRight: cfg.MarginRight,
		IntervalMS:  int(cfg.Interval.Milliseconds()),
		Outputs:     cfg.Outputs,
	}, p))
}
