package stats

import (
	"bufio"
	"bytes"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"syscall"
	"time"
)

// procRoot and sysRoot are variables so tests can point them at fixtures.
var (
	procRoot = "/proc"
	sysRoot  = "/sys"
)

const clockTicks = 100 // USER_HZ on every Linux architecture we target

type cpuTimes struct{ busy, total uint64 }

func readCPUTimes() (cpuTimes, error) {
	f, err := os.Open(filepath.Join(procRoot, "stat"))
	if err != nil {
		return cpuTimes{}, err
	}
	defer f.Close()
	line, err := bufio.NewReader(f).ReadString('\n')
	if err != nil {
		return cpuTimes{}, err
	}
	return parseCPULine(line), nil
}

// parseCPULine reads the aggregate "cpu" line of /proc/stat.
// Busy = user+nice+system+iowait+irq+softirq, like the original script.
func parseCPULine(line string) cpuTimes {
	f := strings.Fields(line)
	var v [7]uint64
	for i := 1; i < len(f) && i <= 7; i++ {
		v[i-1], _ = strconv.ParseUint(f[i], 10, 64)
	}
	busy := v[0] + v[1] + v[2] + v[4] + v[5] + v[6]
	return cpuTimes{busy: busy, total: busy + v[3]}
}

func (cur cpuTimes) usage(prev cpuTimes) float64 {
	dt := cur.total - prev.total
	if cur.total <= prev.total || cur.busy < prev.busy {
		return 0
	}
	return 100 * float64(cur.busy-prev.busy) / float64(dt)
}

// readMeminfo returns /proc/meminfo values in bytes.
func readMeminfo() map[string]uint64 {
	m := map[string]uint64{}
	b, err := os.ReadFile(filepath.Join(procRoot, "meminfo"))
	if err != nil {
		return m
	}
	for _, line := range strings.Split(string(b), "\n") {
		key, rest, ok := strings.Cut(line, ":")
		if !ok {
			continue
		}
		f := strings.Fields(rest)
		if len(f) == 0 {
			continue
		}
		v, err := strconv.ParseUint(f[0], 10, 64)
		if err != nil {
			continue
		}
		if len(f) > 1 && f[1] == "kB" {
			v *= 1024
		}
		m[key] = v
	}
	return m
}

func uptime() time.Duration {
	b, err := os.ReadFile(filepath.Join(procRoot, "uptime"))
	if err != nil {
		return 0
	}
	f := strings.Fields(string(b))
	if len(f) == 0 {
		return 0
	}
	sec, _ := strconv.ParseFloat(f[0], 64)
	return time.Duration(sec * float64(time.Second))
}

func diskUsage(path string) (used, total uint64, ok bool) {
	var st syscall.Statfs_t
	if err := syscall.Statfs(path, &st); err != nil || st.Blocks == 0 {
		return 0, 0, false
	}
	bs := uint64(st.Bsize)
	total = st.Blocks * bs
	return total - st.Bfree*bs, total, true
}

// topProcs ranks processes by CPU time used since the previous sample.
// Processes not seen in the previous sample are skipped, so short-lived
// helpers do not flash up with inflated numbers.
func (c *Collector) topProcs(dt float64, first bool) []Proc {
	entries, err := os.ReadDir(procRoot)
	if err != nil {
		return nil
	}
	cur := make(map[int]uint64, len(entries))
	var out []Proc
	for _, e := range entries {
		pid, err := strconv.Atoi(e.Name())
		if err != nil {
			continue
		}
		b, err := os.ReadFile(filepath.Join(procRoot, e.Name(), "stat"))
		if err != nil {
			continue
		}
		name, ticks, ok := parseProcStat(b)
		if !ok {
			continue
		}
		cur[pid] = ticks
		prev, seen := c.procPrev[pid]
		if first || !seen || ticks < prev || dt <= 0 {
			continue
		}
		pct := 100 * float64(ticks-prev) / clockTicks / dt
		if pct > 0 {
			out = append(out, Proc{Name: name, CPU: pct})
		}
	}
	c.procPrev = cur
	sort.Slice(out, func(i, j int) bool { return out[i].CPU > out[j].CPU })
	if n := c.cfg.Processes.Count; len(out) > n {
		out = out[:n]
	}
	return out
}

// parseProcStat returns comm and utime+stime from /proc/<pid>/stat.
// comm may contain spaces and parentheses, so split at the last ')'.
func parseProcStat(b []byte) (string, uint64, bool) {
	open := bytes.IndexByte(b, '(')
	end := bytes.LastIndexByte(b, ')')
	if open < 0 || end < open {
		return "", 0, false
	}
	f := strings.Fields(string(b[end+1:]))
	// f[0] is field 3 (state); utime and stime are fields 14 and 15.
	if len(f) < 13 {
		return "", 0, false
	}
	ut, err1 := strconv.ParseUint(f[11], 10, 64)
	st, err2 := strconv.ParseUint(f[12], 10, 64)
	if err1 != nil || err2 != nil {
		return "", 0, false
	}
	return string(b[open+1 : end]), ut + st, true
}
