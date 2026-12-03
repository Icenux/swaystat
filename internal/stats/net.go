package stats

import (
	"bufio"
	"context"
	"encoding/hex"
	"io"
	"net"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"time"
)

type netBytes struct{ rx, tx uint64 }

// defaultInterface returns the interface that owns the IPv4 default
// route, or the IPv6 one on IPv6-only networks.
func defaultInterface() string {
	if ifc := scanRoutes("net/route", func(f []string) (string, bool) {
		if len(f) < 3 || f[0] == "Iface" {
			return "", false
		}
		return f[0], f[1] == "00000000"
	}); ifc != "" {
		return ifc
	}
	// /proc/net/ipv6_route: dest destlen src srclen nexthop metric refcnt use flags iface
	return scanRoutes("net/ipv6_route", func(f []string) (string, bool) {
		if len(f) < 10 {
			return "", false
		}
		return f[9], f[1] == "00" && strings.Trim(f[0], "0") == "" && f[9] != "lo"
	})
}

func scanRoutes(name string, match func([]string) (string, bool)) string {
	f, err := os.Open(filepath.Join(procRoot, name))
	if err != nil {
		return ""
	}
	defer f.Close()
	sc := bufio.NewScanner(f)
	for sc.Scan() {
		fl := strings.Fields(sc.Text())
		if len(fl) == 0 {
			continue
		}
		if ifc, ok := match(fl); ok {
			return ifc
		}
	}
	return ""
}

// globalIPv6 returns a global address of iface from /proc/net/if_inet6,
// preferring stable addresses over temporary (privacy) and deprecated ones.
func globalIPv6(iface string) string {
	b, err := os.ReadFile(filepath.Join(procRoot, "net/if_inet6"))
	if err != nil {
		return ""
	}
	const temporary, deprecated = 0x01, 0x20
	best, bestScore := "", -1
	for _, line := range strings.Split(string(b), "\n") {
		// address ifindex prefixlen scope flags name
		f := strings.Fields(line)
		if len(f) < 6 || f[5] != iface || f[3] != "00" || len(f[0]) != 32 {
			continue
		}
		flags, err := strconv.ParseUint(f[4], 16, 32)
		if err != nil {
			continue
		}
		raw, err := hex.DecodeString(f[0])
		if err != nil {
			continue
		}
		score := 2
		if flags&temporary != 0 {
			score--
		}
		if flags&deprecated != 0 {
			score -= 2
		}
		if score > bestScore {
			best, bestScore = net.IP(raw).String(), score
		}
	}
	return best
}

func (c *Collector) iface() string {
	if c.cfg.Network.Interface != "" {
		return c.cfg.Network.Interface
	}
	return defaultInterface()
}

func isWireless(iface string) bool {
	if iface == "" {
		return false
	}
	_, err := os.Stat(filepath.Join(sysRoot, "class/net", iface, "wireless"))
	return err == nil
}

func localIPv4(iface string) string {
	ifc, err := net.InterfaceByName(iface)
	if err != nil {
		return ""
	}
	addrs, _ := ifc.Addrs()
	for _, a := range addrs {
		if ipn, ok := a.(*net.IPNet); ok && ipn.IP.To4() != nil {
			return ipn.IP.String()
		}
	}
	return ""
}

func (c *Collector) sampleNet(dt float64, first bool) Net {
	n := Net{Interface: c.iface()}
	n.Wireless = isWireless(n.Interface)
	n.LocalIP = localIPv4(n.Interface)
	n.LocalIPv6 = globalIPv6(n.Interface)
	if n.LocalIP == "" && n.LocalIPv6 == "" {
		n.LocalIP = "n/a"
	}
	stat := filepath.Join(sysRoot, "class/net", n.Interface, "statistics")
	rx, okR := readInt(filepath.Join(stat, "rx_bytes"))
	tx, okT := readInt(filepath.Join(stat, "tx_bytes"))
	if n.Interface != "" && okR && okT {
		cur := netBytes{uint64(rx), uint64(tx)}
		if !first && dt > 0 && cur.rx >= c.netPrev.rx && cur.tx >= c.netPrev.tx {
			n.RxRate = float64(cur.rx-c.netPrev.rx) / dt
			n.TxRate = float64(cur.tx-c.netPrev.tx) / dt
		}
		c.netPrev = cur
	}
	return n
}

func run(ctx context.Context, name string, args ...string) (string, error) {
	ctx, cancel := context.WithTimeout(ctx, 3*time.Second)
	defer cancel()
	out, err := exec.CommandContext(ctx, name, args...).Output()
	return strings.TrimSpace(string(out)), err
}

func have(name string) bool {
	_, err := exec.LookPath(name)
	return err == nil
}

// refreshNetworkNames updates the SSID (iwd, then NetworkManager) and the
// Tailscale address.
func (c *Collector) refreshNetworkNames(ctx context.Context) {
	iface := c.iface()
	ssid := ""
	if isWireless(iface) && (have("iwctl") || have("nmcli")) {
		if have("iwctl") {
			if out, err := run(ctx, "iwctl", "station", iface, "show"); err == nil {
				for _, l := range strings.Split(out, "\n") {
					if _, v, ok := strings.Cut(l, "Connected network"); ok {
						ssid = strings.TrimSpace(v)
						break
					}
				}
			}
		}
		if ssid == "" && have("nmcli") {
			if out, err := run(ctx, "nmcli", "-t", "-f", "active,ssid", "dev", "wifi"); err == nil {
				for _, l := range strings.Split(out, "\n") {
					if v, ok := strings.CutPrefix(l, "yes:"); ok {
						ssid = strings.ReplaceAll(v, `\:`, ":")
						break
					}
				}
			}
		}
		if ssid == "" {
			ssid = "(disconnected)"
		}
	}

	ts := ""
	if have("tailscale") {
		ts = "offline"
		if out, err := run(ctx, "tailscale", "ip", "-4"); err == nil && out != "" {
			ts = strings.SplitN(out, "\n", 2)[0]
		}
	}

	c.mu.Lock()
	c.ssid, c.tailscale = ssid, ts
	c.mu.Unlock()
}

// refreshPublicIP asks an external service for the public address. On
// failure the last known address stays.
func (c *Collector) refreshPublicIP(ctx context.Context) {
	ctx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, c.cfg.PublicIP.URL, nil)
	if err != nil {
		return
	}
	req.Header.Set("User-Agent", "swaystat")
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		c.publicIPFailed()
		return
	}
	defer resp.Body.Close()
	b, err := io.ReadAll(io.LimitReader(resp.Body, 256))
	ip := net.ParseIP(strings.TrimSpace(string(b)))
	if err != nil || resp.StatusCode != http.StatusOK || ip == nil {
		c.publicIPFailed()
		return
	}
	c.mu.Lock()
	c.publicIP = ip.String()
	c.mu.Unlock()
}

func (c *Collector) publicIPFailed() {
	c.mu.Lock()
	if c.publicIP == "…" {
		c.publicIP = "n/a"
	}
	c.mu.Unlock()
}
