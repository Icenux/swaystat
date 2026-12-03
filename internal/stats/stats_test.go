package stats

import (
	"os"
	"path/filepath"
	"testing"
	"time"
)

func TestShortStatus(t *testing.T) {
	cases := map[string]string{
		"Up 4 hours":                   "4 h",
		"Up About an hour":             "1 h",
		"Up About a minute":            "1 min",
		"Up Less than a second":        "1 s",
		"Up 5 minutes (healthy)":       "5 min",
		"Up 2 days (Paused)":           "2 d",
		"Up 3 weeks":                   "3 w",
		"Up 2 months":                  "2 mo",
		"Up 1 year":                    "1 y",
		"Restarting (1) 3 seconds ago": "Restarting (1) 3 seconds ago",
	}
	for in, want := range cases {
		if got := ShortStatus(in); got != want {
			t.Errorf("ShortStatus(%q) = %q, want %q", in, got, want)
		}
	}
}

func TestParseProcStat(t *testing.T) {
	line := []byte("1234 (Web Content (x)) S 1 2 3 4 5 6 7 8 9 10 250 50 0 0 20 0 1 0 100 0 0")
	name, ticks, ok := parseProcStat(line)
	if !ok || name != "Web Content (x)" || ticks != 300 {
		t.Fatalf("got %q %d %v", name, ticks, ok)
	}
	if _, _, ok := parseProcStat([]byte("garbage")); ok {
		t.Fatal("garbage parsed")
	}
}

func TestCPUUsage(t *testing.T) {
	a := parseCPULine("cpu  100 0 100 800 0 0 0 0 0 0")
	b := parseCPULine("cpu  150 0 150 900 0 0 0 0 0 0")
	if got := b.usage(a); got != 50 {
		t.Fatalf("usage = %v, want 50", got)
	}
	if got := a.usage(b); got != 0 {
		t.Fatalf("backwards usage = %v, want 0", got)
	}
}

func TestBattery(t *testing.T) {
	dir := t.TempDir()
	old := sysRoot
	sysRoot = dir
	defer func() { sysRoot = old }()
	bat := filepath.Join(dir, "class/power_supply/BAT0")
	if err := os.MkdirAll(bat, 0o755); err != nil {
		t.Fatal(err)
	}
	write := func(name, v string) {
		if err := os.WriteFile(filepath.Join(bat, name), []byte(v+"\n"), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	// Large µAh values used to overflow int64 when multiplied by time.Hour.
	write("capacity", "74")
	write("status", "Discharging")
	write("charge_now", "5182000")
	write("charge_full", "7000000")
	write("current_now", "1727500")
	b := battery()
	if b == nil || b.Percent != 74 {
		t.Fatalf("battery = %+v", b)
	}
	if want := 3 * time.Hour; b.Remaining.Round(time.Minute) != want {
		t.Fatalf("remaining = %v, want %v", b.Remaining, want)
	}
}

func TestMeminfo(t *testing.T) {
	dir := t.TempDir()
	old := procRoot
	procRoot = dir
	defer func() { procRoot = old }()
	data := "MemTotal:       8000 kB\nMemAvailable:   2000 kB\nHugePages_Total:       0\n"
	if err := os.WriteFile(filepath.Join(dir, "meminfo"), []byte(data), 0o644); err != nil {
		t.Fatal(err)
	}
	m := readMeminfo()
	if m["MemTotal"] != 8000*1024 || m["MemAvailable"] != 2000*1024 || m["HugePages_Total"] != 0 {
		t.Fatalf("meminfo = %v", m)
	}
}

func withProc(t *testing.T, files map[string]string) {
	t.Helper()
	dir := t.TempDir()
	old := procRoot
	procRoot = dir
	t.Cleanup(func() { procRoot = old })
	for name, data := range files {
		p := filepath.Join(dir, name)
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, []byte(data), 0o644); err != nil {
			t.Fatal(err)
		}
	}
}

func TestDefaultInterfaceIPv6Only(t *testing.T) {
	withProc(t, map[string]string{
		"net/route": "Iface\tDestination\tGateway\n",
		"net/ipv6_route": "" +
			"00000000000000000000000000000000 00 00000000000000000000000000000000 00 fe800000000000000000000000000001 00000400 00000001 00000000 00000003     lo\n" +
			"00000000000000000000000000000000 00 00000000000000000000000000000000 00 fe800000000000000000000000000001 00000400 00000001 00000000 00000003   wlan0\n",
	})
	if got := defaultInterface(); got != "wlan0" {
		t.Fatalf("defaultInterface = %q", got)
	}
}

func TestDefaultInterfacePrefersIPv4(t *testing.T) {
	withProc(t, map[string]string{
		"net/route":      "Iface\tDestination\tGateway\neth0\t00000000\t0101A8C0\n",
		"net/ipv6_route": "00000000000000000000000000000000 00 00000000000000000000000000000000 00 0 0 0 0 0 wlan0\n",
	})
	if got := defaultInterface(); got != "eth0" {
		t.Fatalf("defaultInterface = %q", got)
	}
}

func TestGlobalIPv6(t *testing.T) {
	withProc(t, map[string]string{"net/if_inet6": "" +
		"fe800000000000000000000000000001 02 40 20 80    wlan0\n" + // link-local
		"2a000000000000000000000000000002 02 40 00 01    wlan0\n" + // temporary
		"2a000000000000000000000000000001 02 40 00 00    wlan0\n" + // stable
		"2a000000000000000000000000000009 03 40 00 00     eth0\n",
	})
	if got := globalIPv6("wlan0"); got != "2a00::1" {
		t.Fatalf("globalIPv6 = %q", got)
	}
	if got := globalIPv6("lo"); got != "" {
		t.Fatalf("globalIPv6(lo) = %q", got)
	}
}

func TestBatteriesAreCombined(t *testing.T) {
	dir := t.TempDir()
	old := sysRoot
	sysRoot = dir
	t.Cleanup(func() { sysRoot = old })
	mk := func(name string, kv map[string]string) {
		d := filepath.Join(dir, "class/power_supply", name)
		if err := os.MkdirAll(d, 0o755); err != nil {
			t.Fatal(err)
		}
		for k, v := range kv {
			if err := os.WriteFile(filepath.Join(d, k), []byte(v), 0o644); err != nil {
				t.Fatal(err)
			}
		}
	}
	mk("BAT0", map[string]string{"capacity": "50", "status": "Discharging", "energy_now": "10000000", "energy_full": "20000000", "power_now": "5000000"})
	mk("BAT1", map[string]string{"capacity": "100", "status": "Unknown", "energy_now": "20000000", "energy_full": "20000000", "power_now": "0"})
	b := battery()
	if b == nil || b.Percent != 75 || b.Status != "Discharging" || b.Remaining != 6*time.Hour {
		t.Fatalf("battery = %+v", b)
	}
}
