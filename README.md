# swaystat

[![Platform](https://img.shields.io/badge/platform-Linux-0078D4?logo=linux&logoColor=white)](https://www.linux.org/)
[![Language](https://img.shields.io/badge/language-Go-00ADD8?logo=go&logoColor=white)](https://go.dev/)
[![license](https://img.shields.io/badge/license-MIT-yellow)](https://opensource.org/licenses/MIT)
[![GitHub Stars](https://img.shields.io/github/stars/Icenux/swaystat?style=social)](https://github.com/Icenux/swaystat)

A conky-like system panel for Sway and other wlroots compositors. It sits on the
desktop layer, under your windows, in the top-right corner of every monitor: a
rounded, translucent box with CPU, memory, disk, battery, network, containers and
the busiest processes.

It draws everything itself (GTK4 + gtk4-layer-shell for the surface, cairo/Pango
for the content), so it is not affected by GTK3 themes or a global `gtk.css`.

## Sections

| Section | Shows | Source |
|---|---|---|
| CPU | usage bar, package temperature, fan | `/proc/stat`, hwmon (`coretemp`, `k10temp`, `applesmc`, …) |
| RAM / Swap / Disk | used / total with a bar | `/proc/meminfo`, `statfs` |
| System | uptime, battery and time left (all batteries combined) | `/proc/uptime`, `/sys/class/power_supply` |
| Network | SSID, IPv4 and IPv6 address, public IP ("VPS"), Tailscale IP, up/down rate | `/proc/net`, `/sys/class/net`, `iwctl`/`nmcli`, `tailscale`, an HTTP lookup |
| Containers | running containers and their uptime | Docker-compatible API socket (Docker or Podman) |
| Top processes | the three busiest processes | `/proc/<pid>/stat` |

Bars turn orange at 60 % and red at 85 %. Rows whose source is missing are hidden:
no battery, no fan sensor, no `tailscale`, no Docker/Podman, no `iwctl`/`nmcli` for the SSID.
Long values (IPv6 addresses, container and process names) are shortened or wrapped
so they never make the panel wider.

The text uses your desktop UI font (GTK's `gtk-font-name`, e.g. set with
`gsettings set org.gnome.desktop.interface font-name 'Kanit 11'`); `style.font`
overrides it.

> The public IP lookup contacts `https://icanhazip.com` every five minutes. Turn
> it off with `[public_ip] enabled = false`.

## Requirements

- A compositor with `wlr-layer-shell` (Sway, Hyprland, river, labwc, KDE, …; not GNOME)
- GTK 4 and `gtk4-layer-shell`
- Optional: `iwctl` or `nmcli` (SSID), `tailscale`, Docker or Podman. For Docker the
  user needs access to `/var/run/docker.sock` (the `docker` group); rootless Podman
  needs `systemctl --user enable --now podman.socket`.

On Arch Linux: `pacman -S gtk4 gtk4-layer-shell`.

## Usage

Start it from your Sway config:

```
exec swaystat
```

Options:

```
swaystat -config PATH   # default: ~/.config/swaystat/config.toml
swaystat -layer overlay # show above windows, handy while tuning the look
swaystat -version
```

## Configuration

Copy [`config.example.toml`](config.example.toml) to `~/.config/swaystat/config.toml`
and change what you need; every key is optional. Unknown keys are reported as errors.
Restart swaystat to apply changes.

## Development

Needs Go 1.24+ and the GTK4 / gtk4-layer-shell development files
(`libgtk-4-dev libgtk4-layer-shell-dev` on Debian/Ubuntu).

```bash
go build -o swaystat ./cmd/swaystat
go test ./...
./swaystat -layer overlay
```

Layout: `internal/ui` is a thin cgo layer (GTK4 window per monitor, layer-shell,
cairo/Pango drawing helpers), `internal/stats` collects the numbers,
`internal/panel` turns them into rows and paints them, `internal/config` loads TOML.

## License

[MIT](LICENSE)
