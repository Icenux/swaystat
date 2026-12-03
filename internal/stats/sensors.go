package stats

import (
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"time"
)

func readTrim(path string) string {
	b, err := os.ReadFile(path)
	if err != nil {
		return ""
	}
	return strings.TrimSpace(string(b))
}

func readInt(path string) (int64, bool) {
	v, err := strconv.ParseInt(readTrim(path), 10, 64)
	return v, err == nil
}

func glob(pattern string) []string {
	m, _ := filepath.Glob(pattern)
	sort.Strings(m)
	return m
}

// cpuTemp finds the CPU package temperature: coretemp (Intel) "Package id N",
// k10temp/zenpower (AMD) "Tctl"/"Tdie"; falls back to a CPU thermal zone.
func cpuTemp() (int, bool) {
	for _, d := range glob(filepath.Join(sysRoot, "class/hwmon/hwmon*")) {
		switch readTrim(filepath.Join(d, "name")) {
		case "coretemp", "k10temp", "zenpower":
		default:
			continue
		}
		for _, lf := range glob(filepath.Join(d, "temp*_label")) {
			label := readTrim(lf)
			if !strings.HasPrefix(label, "Package") && label != "Tdie" && label != "Tctl" {
				continue
			}
			if v, ok := readInt(strings.TrimSuffix(lf, "_label") + "_input"); ok {
				return int(v / 1000), true
			}
		}
	}
	for _, z := range glob(filepath.Join(sysRoot, "class/thermal/thermal_zone*")) {
		t := strings.ToLower(readTrim(filepath.Join(z, "type")))
		if !strings.Contains(t, "cpu") && t != "x86_pkg_temp" {
			continue
		}
		if v, ok := readInt(filepath.Join(z, "temp")); ok {
			return int(v / 1000), true
		}
	}
	return 0, false
}

// fanRPM returns the first fan reading of any hwmon chip (applesmc keeps
// its inputs under device/).
func fanRPM() (int, bool) {
	paths := append(glob(filepath.Join(sysRoot, "class/hwmon/hwmon*/fan*_input")),
		glob(filepath.Join(sysRoot, "class/hwmon/hwmon*/device/fan*_input"))...)
	for _, p := range paths {
		if v, ok := readInt(p); ok {
			return int(v), true
		}
	}
	return 0, false
}

// battery combines every BAT* supply into one. Percent and remaining time
// come from summed charge_* / current_now (or energy_* / power_now); when
// the batteries report different units, the capacities are averaged and no
// time is shown.
func battery() *Battery {
	type cell struct {
		capacity, now, full, rate int64
		status                    string
		energy, ok                bool
	}
	var cells []cell
	for _, d := range glob(filepath.Join(sysRoot, "class/power_supply/BAT*")) {
		capacity, ok := readInt(filepath.Join(d, "capacity"))
		if !ok {
			continue
		}
		c := cell{capacity: capacity, status: readTrim(filepath.Join(d, "status"))}
		var okNow, okFull, okRate bool
		c.now, okNow = readInt(filepath.Join(d, "charge_now"))
		c.full, okFull = readInt(filepath.Join(d, "charge_full"))
		c.rate, okRate = readInt(filepath.Join(d, "current_now"))
		if !okNow {
			c.energy = true
			c.now, okNow = readInt(filepath.Join(d, "energy_now"))
			c.full, okFull = readInt(filepath.Join(d, "energy_full"))
			c.rate, okRate = readInt(filepath.Join(d, "power_now"))
		}
		if c.rate < 0 {
			c.rate = -c.rate
		}
		c.ok = okNow && okFull && c.full > 0
		if !okRate {
			c.rate = 0
		}
		cells = append(cells, c)
	}
	if len(cells) == 0 {
		return nil
	}

	b := &Battery{Status: cells[0].status}
	for _, c := range cells {
		if c.status == "Discharging" {
			b.Status = "Discharging"
			break
		}
		if c.status == "Charging" {
			b.Status = "Charging"
		}
	}

	sameUnits := true
	var now, full, rate, capSum int64
	for _, c := range cells {
		capSum += c.capacity
		if !c.ok || c.energy != cells[0].energy {
			sameUnits = false
		}
		now += c.now
		full += c.full
		rate += c.rate
	}
	if !sameUnits {
		b.Percent = int(capSum / int64(len(cells)))
		return b
	}
	b.Percent = int((100*now + full/2) / full)
	if b.Percent > 100 {
		b.Percent = 100
	}
	if rate > 0 {
		switch b.Status {
		case "Discharging":
			b.Remaining = hours(now, rate)
		case "Charging":
			if full > now {
				b.Remaining = hours(full-now, rate)
			}
		}
	}
	return b
}

// hours converts µAh/µA (or µWh/µW) to a duration without overflowing int64.
func hours(amount, rate int64) time.Duration {
	return time.Duration(float64(amount) / float64(rate) * float64(time.Hour))
}
