package stats

import (
	"context"
	"encoding/json"
	"fmt"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"time"
)

// containerSocket picks the Docker-compatible API socket.
func (c *Collector) containerSocket() string {
	if s := c.cfg.Containers.Socket; s != "" {
		return strings.TrimPrefix(s, "unix://")
	}
	if h, ok := strings.CutPrefix(os.Getenv("DOCKER_HOST"), "unix://"); ok {
		return h
	}
	candidates := []string{"/var/run/docker.sock"}
	if rt := os.Getenv("XDG_RUNTIME_DIR"); rt != "" {
		candidates = append(candidates, filepath.Join(rt, "podman/podman.sock"), filepath.Join(rt, "docker.sock"))
	}
	for _, p := range candidates {
		if fi, err := os.Stat(p); err == nil && fi.Mode()&os.ModeSocket != 0 {
			return p
		}
	}
	return ""
}

func (c *Collector) refreshContainers(ctx context.Context) {
	engine := c.containerSocket() != ""
	list, state := c.listContainers(ctx)
	c.mu.Lock()
	c.containers, c.contState, c.contEngine = list, state, engine
	c.mu.Unlock()
}

func (c *Collector) listContainers(ctx context.Context) ([]Container, string) {
	sock := c.containerSocket()
	if sock == "" {
		return nil, "(no container engine)"
	}
	client := &http.Client{
		Timeout: 5 * time.Second,
		Transport: &http.Transport{
			DialContext: func(ctx context.Context, _, _ string) (net.Conn, error) {
				var d net.Dialer
				return d.DialContext(ctx, "unix", sock)
			},
		},
	}
	defer client.CloseIdleConnections()
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, "http://engine/containers/json", nil)
	if err != nil {
		return nil, "(container engine unavailable)"
	}
	resp, err := client.Do(req)
	if err != nil {
		return nil, "(container engine unavailable)"
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Sprintf("(container engine: HTTP %d)", resp.StatusCode)
	}
	var raw []struct {
		Names  []string
		Status string
	}
	if err := json.NewDecoder(resp.Body).Decode(&raw); err != nil {
		return nil, "(container engine: bad reply)"
	}
	if len(raw) == 0 {
		return nil, "(no containers running)"
	}
	out := make([]Container, 0, len(raw))
	for _, r := range raw {
		name := "?"
		if len(r.Names) > 0 {
			name = strings.TrimPrefix(r.Names[0], "/")
		}
		out = append(out, Container{Name: name, Uptime: ShortStatus(r.Status)})
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Name < out[j].Name })
	return out, ""
}

var (
	healthSuffix = regexp.MustCompile(`\s*\((healthy|unhealthy|health: starting|Paused)\)$`)
	aboutPrefix  = regexp.MustCompile(`^(About an?|Less than an?) `)
	units        = []struct {
		re    *regexp.Regexp
		short string
	}{
		{regexp.MustCompile(` seconds?$`), " s"},
		{regexp.MustCompile(` minutes?$`), " min"},
		{regexp.MustCompile(` hours?$`), " h"},
		{regexp.MustCompile(` days?$`), " d"},
		{regexp.MustCompile(` weeks?$`), " w"},
		{regexp.MustCompile(` months?$`), " mo"},
		{regexp.MustCompile(` years?$`), " y"},
	}
)

// ShortStatus turns Docker's "Up 4 hours (healthy)" into "4 h". Other
// states (e.g. "Restarting (1) 3 seconds ago") are returned unchanged.
func ShortStatus(s string) string {
	rest, ok := strings.CutPrefix(s, "Up ")
	if !ok {
		return s
	}
	rest = healthSuffix.ReplaceAllString(rest, "")
	rest = aboutPrefix.ReplaceAllString(rest, "1 ")
	for _, u := range units {
		if u.re.MatchString(rest) {
			return u.re.ReplaceAllString(rest, u.short)
		}
	}
	return rest
}
