package panel

import (
	"testing"
	"time"

	"github.com/Icenux/swaystat/internal/stats"
)

func TestFormatUptime(t *testing.T) {
	cases := map[time.Duration]string{
		4*time.Hour + 31*time.Minute: "4h 31m",
		26*time.Hour + 5*time.Minute: "1d 2h 5m",
		59 * time.Second:             "0h 0m",
	}
	for in, want := range cases {
		if got := formatUptime(in); got != want {
			t.Errorf("formatUptime(%v) = %q, want %q", in, got, want)
		}
	}
}

func TestFormatBattery(t *testing.T) {
	cases := []struct {
		b    stats.Battery
		want string
	}{
		{stats.Battery{Percent: 74, Status: "Discharging", Remaining: 2*time.Hour + 50*time.Minute}, "74% (2h 50m left)"},
		{stats.Battery{Percent: 40, Status: "Charging", Remaining: 21 * time.Minute}, "40% (0h 21m to full)"},
		{stats.Battery{Percent: 100, Status: "Full"}, "100% (full)"},
	}
	for _, c := range cases {
		if got := formatBattery(&c.b); got != c.want {
			t.Errorf("formatBattery(%+v) = %q, want %q", c.b, got, c.want)
		}
	}
}

func TestGiB(t *testing.T) {
	if got := gib(3<<30/2, 2); got != "1.50" {
		t.Fatalf("gib = %q", got)
	}
}
