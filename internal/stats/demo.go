package stats

import "time"

// Sampler is what the panel reads from: the live Collector or Demo.
type Sampler interface {
	Sample() Snapshot
}

// Demo returns fixed, made-up values: for screenshots that must not show
// real addresses, container or process names.
type Demo struct{}

func (Demo) Sample() Snapshot {
	const gib = 1 << 30
	return Snapshot{
		CPU: 23, Temp: 54, HasTemp: true, Fan: 1800, HasFan: true,
		MemUsed: 52 * gib / 10, MemTotal: 15.5 * gib,
		SwapUsed: 4 * gib / 10, SwapTotal: 8 * gib,
		DiskUsed: 182 * gib, DiskTotal: 465 * gib, HasDisk: true,
		Uptime:  3*time.Hour + 42*time.Minute,
		Battery: &Battery{Percent: 81, Status: "Discharging", Remaining: 4*time.Hour + 5*time.Minute},
		Net: Net{
			Interface: "wlan0", Wireless: true, SSID: "home-wifi",
			LocalIP: "192.168.1.42", PublicIP: "203.0.113.7", Tailscale: "100.64.0.12",
			RxRate: 182 * 1024, TxRate: 24 * 1024,
		},
		Containers:       []Container{{Name: "postgres", Uptime: "2 h"}, {Name: "redis", Uptime: "2 h"}, {Name: "web-app", Uptime: "41 min"}},
		ContainersEngine: true,
		Procs:            []Proc{{Name: "firefox", CPU: 12.4}, {Name: "code", CPU: 6.1}, {Name: "sway", CPU: 2.3}},
	}
}
