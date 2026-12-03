// Package panel turns a stats.Snapshot into rows and paints them.
package panel

import (
	"fmt"
	"math"
	"strings"
	"time"

	"github.com/Icenux/swaystat/internal/config"
	"github.com/Icenux/swaystat/internal/stats"
	"github.com/Icenux/swaystat/internal/ui"
)

type rowKind int

const (
	rowText rowKind = iota
	rowBar
	rowRule
	rowGap
)

type seg struct {
	text  string
	color ui.Color
}

type row struct {
	kind rowKind
	segs []seg
	pct  float64
	// flex rows (containers, processes) never widen the panel; they are
	// wrapped or shortened to the width the other rows need.
	flex bool
}

type palette struct {
	bg, text, label, dim, ok, warn, crit ui.Color
}

// Panel implements ui.Handler.
type Panel struct {
	cfg  config.Config
	col  *stats.Collector
	font *ui.Font
	pal  palette
	snap stats.Snapshot
	rows []row

	lineH     float64
	contentW  float64 // sticky: grows, never shrinks while running
	cellW     float64 // bar segment pitch
	ellipsisW float64
}

func New(cfg config.Config, col *stats.Collector) *Panel {
	st := cfg.Style
	p := &Panel{
		cfg:  cfg,
		col:  col,
		font: ui.NewFont(st.Font),
		pal: palette{
			bg: ui.Hex(st.Background), text: ui.Hex(st.Text), label: ui.Hex(st.Label),
			dim: ui.Hex(st.Dim), ok: ui.Hex(st.OK), warn: ui.Hex(st.Warn), crit: ui.Hex(st.Crit),
		},
	}
	p.lineH = math.Round(p.font.Size() * st.LineHeight)
	p.cellW = math.Max(4, math.Round(p.font.Size()*0.55))
	p.ellipsisW, _ = p.font.Measure("…")
	p.Tick()
	return p
}

// Tick samples the collector and rebuilds the rows.
func (p *Panel) Tick() {
	p.snap = p.col.Sample()
	p.rows = p.build(p.snap)
	var w float64
	for _, r := range p.rows {
		if r.kind == rowText && !r.flex {
			w = math.Max(w, p.textWidth(r.segs))
		}
	}
	min := float64(p.cfg.MinWidth - 2*p.cfg.Style.PaddingX)
	p.contentW = math.Ceil(math.Max(p.contentW, math.Max(w, min)))
	p.rows = p.fitFlex(p.rows)
}

func (p *Panel) Size(int) (int, int) {
	st := p.cfg.Style
	h := 0.0
	for _, r := range p.rows {
		h += p.rowHeight(r)
	}
	return int(p.contentW) + 2*st.PaddingX, int(math.Ceil(h)) + 2*st.PaddingY
}

func (p *Panel) rowHeight(r row) float64 {
	switch r.kind {
	case rowBar:
		return math.Round(p.lineH * 0.7)
	case rowRule:
		return math.Round(p.lineH * 0.8)
	case rowGap:
		return math.Round(p.lineH * p.cfg.Style.SectionGap)
	}
	return p.lineH
}

func (p *Panel) Draw(c *ui.Canvas, _ int, w, h int) {
	st := p.cfg.Style
	c.RoundedRect(0, 0, float64(w), float64(h), float64(st.Radius), p.pal.bg)
	x0 := float64(st.PaddingX)
	y := float64(st.PaddingY)
	for _, r := range p.rows {
		rh := p.rowHeight(r)
		switch r.kind {
		case rowText:
			x := x0
			base := y + math.Round(rh*0.72)
			for _, s := range r.segs {
				c.Text(p.font, x, base, s.text, s.color)
				sw, _ := p.font.Measure(s.text)
				x += sw
			}
		case rowBar:
			p.drawBar(c, x0, y, rh, r.pct)
		case rowRule:
			c.Rect(x0, math.Round(y+rh/2), p.contentW, 1, p.pal.dim)
		}
		y += rh
	}
}

// drawBar paints a segmented bar like the "▄▄▄" bars of the original panel.
func (p *Panel) drawBar(c *ui.Canvas, x, y, rh, pct float64) {
	const gap = 1.0
	n := math.Max(1, math.Floor((p.contentW+gap)/p.cellW))
	segW := (p.contentW - (n-1)*gap) / n
	filled := math.Floor(math.Max(0, math.Min(100, pct)) * n / 100)
	barH := math.Round(rh * 0.55)
	by := y + rh - barH
	col := p.levelColor(pct)
	for i := 0.0; i < n; i++ {
		cc := p.pal.dim
		if i < filled {
			cc = col
		}
		c.Rect(x+i*(segW+gap), by, segW, barH, cc)
	}
}

func (p *Panel) levelColor(pct float64) ui.Color {
	t := p.cfg.Thresholds
	switch {
	case pct < float64(t.Warn):
		return p.pal.ok
	case pct < float64(t.Crit):
		return p.pal.warn
	}
	return p.pal.crit
}

func (p *Panel) textWidth(segs []seg) float64 {
	var w float64
	for _, s := range segs {
		sw, _ := p.font.Measure(s.text)
		w += sw
	}
	return w
}

func (p *Panel) kv(label, value string, valueColor ui.Color) row {
	return row{kind: rowText, segs: []seg{{label + " ", p.pal.label}, {value, valueColor}}}
}

func (p *Panel) flexKV(label, value string) row {
	r := p.kv(label, value, p.pal.text)
	r.flex = true
	return r
}

func (p *Panel) build(s stats.Snapshot) []row {
	type section struct {
		rows  []row
		major bool // preceded by a rule instead of just a gap
	}
	var secs []section
	sec := p.cfg.Sections

	if sec.CPU {
		r := []row{p.kv("CPU:", fmt.Sprintf("%.0f%%", s.CPU), p.pal.text), {kind: rowBar, pct: s.CPU}}
		if s.HasTemp {
			tc := p.pal.ok
			if s.Temp >= p.cfg.Thresholds.TempCrit {
				tc = p.pal.crit
			} else if s.Temp >= p.cfg.Thresholds.TempWarn {
				tc = p.pal.warn
			}
			r = append(r, p.kv("CPU Temp:", fmt.Sprintf("%d°C", s.Temp), tc))
		}
		if s.HasFan {
			r = append(r, p.kv("Fan:", fmt.Sprintf("%d RPM", s.Fan), p.pal.text))
		}
		secs = append(secs, section{rows: r})
	}
	if sec.Memory && s.MemTotal > 0 {
		pct := 100 * float64(s.MemUsed) / float64(s.MemTotal)
		secs = append(secs, section{rows: []row{
			p.kv("RAM:", fmt.Sprintf("%s / %s GiB (%.0f%%)", gib(s.MemUsed, 2), gib(s.MemTotal, 2), math.Floor(pct)), p.pal.text),
			{kind: rowBar, pct: pct},
		}})
	}
	if sec.Swap && s.SwapTotal > 0 {
		pct := 100 * float64(s.SwapUsed) / float64(s.SwapTotal)
		secs = append(secs, section{rows: []row{
			p.kv("Swap:", fmt.Sprintf("%s / %s GiB (%.0f%%)", gib(s.SwapUsed, 2), gib(s.SwapTotal, 2), math.Floor(pct)), p.pal.text),
			{kind: rowBar, pct: pct},
		}})
	}
	if sec.Disk && s.HasDisk {
		pct := 100 * float64(s.DiskUsed) / float64(s.DiskTotal)
		secs = append(secs, section{rows: []row{
			p.kv(fmt.Sprintf("Disk (%s):", p.cfg.Disk.Path), fmt.Sprintf("%s / %s GiB (%.0f%%)", gib(s.DiskUsed, 0), gib(s.DiskTotal, 0), math.Floor(pct)), p.pal.text),
			{kind: rowBar, pct: pct},
		}})
	}
	if sec.System {
		r := []row{p.kv("Uptime:", formatUptime(s.Uptime), p.pal.text)}
		if b := s.Battery; b != nil {
			r = append(r, p.kv("Battery:", formatBattery(b), p.pal.text))
		}
		secs = append(secs, section{rows: r})
	}
	if sec.Network {
		n := s.Net
		var r []row
		if n.Wireless && n.SSID != "" {
			r = append(r, p.kv("SSID:", n.SSID, p.pal.text))
		}
		if n.LocalIP != "" {
			r = append(r, p.kv("IP:", n.LocalIP, p.pal.text))
		}
		// IPv6 addresses are long: flex rows, so they never widen the panel.
		if n.LocalIPv6 != "" {
			r = append(r, p.flexKV("IPv6:", n.LocalIPv6))
		}
		if p.cfg.PublicIP.Enabled {
			r = append(r, p.flexKV("VPS:", n.PublicIP))
		}
		if n.Tailscale != "" {
			r = append(r, p.kv("Tailscale:", n.Tailscale, p.pal.text))
		}
		r = append(r, row{kind: rowText, segs: []seg{
			{"Up: ", p.pal.label}, {fmt.Sprintf("%.0f KB/s", n.TxRate/1024), p.pal.text},
			{"   Down: ", p.pal.label}, {fmt.Sprintf("%.0f KB/s", n.RxRate/1024), p.pal.text},
		}})
		secs = append(secs, section{rows: r, major: true})
	}
	if sec.Containers && s.ContainersEngine {
		var r []row
		if s.ContainersState != "" {
			r = append(r, row{kind: rowText, flex: true, segs: []seg{{s.ContainersState, p.pal.dim}}})
		}
		for _, ct := range s.Containers {
			r = append(r, row{kind: rowText, flex: true, segs: []seg{{ct.Name, p.pal.ok}, {" (" + ct.Uptime + ")", p.pal.ok}}})
		}
		secs = append(secs, section{rows: r, major: true})
	}
	if sec.Processes && len(s.Procs) > 0 {
		r := []row{{kind: rowText, segs: []seg{{"Top Processes:", p.pal.label}}}}
		for _, pr := range s.Procs {
			r = append(r, row{kind: rowText, flex: true, segs: []seg{{pr.Name, p.pal.ok}, {fmt.Sprintf(": %.1f%%", pr.CPU), p.pal.ok}}})
		}
		secs = append(secs, section{rows: r, major: true})
	}

	var out []row
	for i, sc := range secs {
		if i > 0 {
			out = append(out, row{kind: rowGap})
			if sc.major {
				out = append(out, row{kind: rowRule})
			}
		}
		out = append(out, sc.rows...)
	}
	return out
}

// fitFlex wraps or shortens flex rows so they fit contentW. A two-part
// row (name + suffix) that is too wide becomes the name, then the suffix
// indented on the next line.
func (p *Panel) fitFlex(in []row) []row {
	out := make([]row, 0, len(in))
	for _, r := range in {
		if !r.flex || p.textWidth(r.segs) <= p.contentW {
			out = append(out, r)
			continue
		}
		if len(r.segs) == 2 && strings.HasPrefix(r.segs[1].text, " (") {
			name := seg{p.shorten(r.segs[0].text, p.contentW), r.segs[0].color}
			suffix := seg{"   " + strings.TrimPrefix(r.segs[1].text, " "), r.segs[1].color}
			out = append(out, row{kind: rowText, flex: true, segs: []seg{name}})
			out = append(out, row{kind: rowText, flex: true, segs: []seg{suffix}})
			continue
		}
		if r.segs[0].color == p.pal.label && len(r.segs) == 2 {
			// label + long value (IPv6): keep both ends of the value
			v := p.shortenMiddle(r.segs[1].text, p.contentW-p.textWidth(r.segs[:1]))
			out = append(out, row{kind: rowText, flex: true, segs: []seg{r.segs[0], {v, r.segs[1].color}}})
			continue
		}
		// shorten the first segment, keep the rest (e.g. ": 12.3%")
		rest := p.textWidth(r.segs[1:])
		segs := append([]seg{{p.shorten(r.segs[0].text, p.contentW-rest), r.segs[0].color}}, r.segs[1:]...)
		out = append(out, row{kind: rowText, flex: true, segs: segs})
	}
	return out
}

func (p *Panel) shorten(s string, maxW float64) string {
	if w, _ := p.font.Measure(s); w <= maxW {
		return s
	}
	rs := []rune(s)
	for len(rs) > 1 {
		rs = rs[:len(rs)-1]
		if w, _ := p.font.Measure(string(rs)); w+p.ellipsisW <= maxW {
			break
		}
	}
	return string(rs) + "…"
}

// shortenMiddle keeps the start and end of s ("2a00:1028:…:5f1e").
func (p *Panel) shortenMiddle(s string, maxW float64) string {
	if w, _ := p.font.Measure(s); w <= maxW {
		return s
	}
	rs := []rune(s)
	for keep := len(rs) - 1; keep > 1; keep-- {
		head, tail := (keep+1)/2, keep/2
		cand := string(rs[:head]) + "…" + string(rs[len(rs)-tail:])
		if w, _ := p.font.Measure(cand); w <= maxW {
			return cand
		}
	}
	return "…"
}

func gib(b uint64, prec int) string {
	return fmt.Sprintf("%.*f", prec, float64(b)/(1<<30))
}

func formatUptime(d time.Duration) string {
	m := int(d.Minutes())
	days, h, min := m/1440, m%1440/60, m%60
	if days > 0 {
		return fmt.Sprintf("%dd %dh %dm", days, h, min)
	}
	return fmt.Sprintf("%dh %dm", h, min)
}

func formatBattery(b *stats.Battery) string {
	detail := strings.ToLower(b.Status)
	if b.Remaining > 0 {
		m := int(b.Remaining.Minutes())
		suffix := "left"
		if b.Status == "Charging" {
			suffix = "to full"
		}
		detail = fmt.Sprintf("%dh %dm %s", m/60, m%60, suffix)
	}
	return fmt.Sprintf("%d%% (%s)", b.Percent, detail)
}
