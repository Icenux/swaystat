// Package stats collects the numbers shown on the panel. Cheap values come
// from /proc and /sys on every Sample; values that need a command, a socket
// or the network are refreshed by background goroutines and cached.
package stats

import (
	"context"
	"sync"
	"time"

	"github.com/Icenux/swaystat/internal/config"
)

type Snapshot struct {
	CPU     float64 // percent, all cores
	Temp    int     // °C, package
	HasTemp bool
	Fan     int // RPM
	HasFan  bool

	MemUsed, MemTotal   uint64 // bytes
	SwapUsed, SwapTotal uint64
	DiskUsed, DiskTotal uint64
	HasDisk             bool

	Uptime  time.Duration
	Battery *Battery

	Net Net

	Containers       []Container
	ContainersState  string // non-empty when the list cannot be shown
	ContainersEngine bool   // false when no Docker/Podman socket exists

	Procs []Proc
}

type Battery struct {
	Percent   int
	Status    string        // as reported by the kernel, e.g. "Discharging"
	Remaining time.Duration // to empty or to full; 0 when unknown
}

type Net struct {
	Interface string
	Wireless  bool
	SSID      string  // "" when unknown (no iwctl or nmcli)
	LocalIP   string  // IPv4; "" on IPv6-only links
	LocalIPv6 string  // global address, "" when none
	Tailscale string  // "" when tailscale is not installed
	PublicIP  string  // "" when the lookup is disabled
	RxRate    float64 // bytes/s
	TxRate    float64
}

type Container struct {
	Name   string
	Uptime string // shortened, e.g. "4 h"
}

type Proc struct {
	Name string
	CPU  float64 // percent of one core
}

// Collector keeps the state needed for rates (CPU, network, processes)
// and the cache filled by the background refreshers.
type Collector struct {
	cfg    config.Config
	cancel context.CancelFunc

	// fast path, only touched by Sample
	last     time.Time
	cpuPrev  cpuTimes
	netPrev  netBytes
	procPrev map[int]uint64

	mu         sync.Mutex
	ssid       string
	tailscale  string
	publicIP   string
	containers []Container
	contState  string
	contEngine bool
}

// New starts the background refreshers; Close stops them.
func New(cfg config.Config) *Collector {
	ctx, cancel := context.WithCancel(context.Background())
	c := &Collector{cfg: cfg, cancel: cancel, contState: "(loading…)", contEngine: true}
	if cfg.Sections.Network {
		go every(ctx, cfg.Network.Refresh.Duration, c.refreshNetworkNames)
		if cfg.PublicIP.Enabled {
			c.publicIP = "…"
			go every(ctx, cfg.PublicIP.Refresh.Duration, c.refreshPublicIP)
		}
	}
	if cfg.Sections.Containers {
		go every(ctx, cfg.Containers.Refresh.Duration, c.refreshContainers)
	}
	c.Sample() // prime the rate counters
	return c
}

func (c *Collector) Close() { c.cancel() }

func every(ctx context.Context, d time.Duration, f func(context.Context)) {
	f(ctx)
	t := time.NewTicker(d)
	defer t.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-t.C:
			f(ctx)
		}
	}
}

// Sample reads the current values. Rates are averaged since the last call.
func (c *Collector) Sample() Snapshot {
	now := time.Now()
	dt := now.Sub(c.last).Seconds()
	first := c.last.IsZero()
	c.last = now

	var s Snapshot
	cfg := c.cfg

	if cfg.Sections.CPU {
		cur, err := readCPUTimes()
		if err == nil {
			if !first {
				s.CPU = cur.usage(c.cpuPrev)
			}
			c.cpuPrev = cur
		}
		s.Temp, s.HasTemp = cpuTemp()
		s.Fan, s.HasFan = fanRPM()
	}
	if cfg.Sections.Memory || cfg.Sections.Swap {
		m := readMeminfo()
		s.MemTotal = m["MemTotal"]
		s.MemUsed = s.MemTotal - m["MemAvailable"]
		s.SwapTotal = m["SwapTotal"]
		s.SwapUsed = s.SwapTotal - m["SwapFree"]
	}
	if cfg.Sections.Disk {
		s.DiskUsed, s.DiskTotal, s.HasDisk = diskUsage(cfg.Disk.Path)
	}
	if cfg.Sections.System {
		s.Uptime = uptime()
		s.Battery = battery()
	}
	if cfg.Sections.Network {
		s.Net = c.sampleNet(dt, first)
	}
	if cfg.Sections.Processes {
		s.Procs = c.topProcs(dt, first)
	}

	c.mu.Lock()
	s.Net.SSID = c.ssid
	s.Net.Tailscale = c.tailscale
	s.Net.PublicIP = c.publicIP
	s.Containers = c.containers
	s.ContainersState = c.contState
	s.ContainersEngine = c.contEngine
	c.mu.Unlock()
	return s
}
