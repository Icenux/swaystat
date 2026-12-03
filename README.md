# swaystat

[![Platform](https://img.shields.io/badge/platform-Linux-0078D4?logo=linux&logoColor=white)](https://www.linux.org/)
[![Language](https://img.shields.io/badge/language-Go-00ADD8?logo=go&logoColor=white)](https://go.dev/)
[![license](https://img.shields.io/badge/license-MIT-yellow)](https://opensource.org/licenses/MIT)
[![GitHub Stars](https://img.shields.io/github/stars/Icenux/swaystat?style=social)](https://github.com/Icenux/swaystat)

A conky-like system panel for Sway and other wlroots compositors. It sits on the
desktop, under your windows, in the top-right corner of every monitor: a rounded,
translucent box with CPU, memory, disk, battery, network, containers and the
busiest processes.

<p align="center"><img src="docs/screenshot.png" alt="swaystat panel with sample values" width="320"></p>

## Installation

From the Icenux package repository (Debian 13 / Ubuntu 25.04 and newer, amd64):

```bash
sudo curl -fsSL https://icenux.github.io/icenux/icenux.asc -o /usr/share/keyrings/icenux.asc
echo 'deb [signed-by=/usr/share/keyrings/icenux.asc] https://icenux.github.io/icenux/apt ./' \
  | sudo tee /etc/apt/sources.list.d/icenux.list
sudo apt update && sudo apt install swaystat
```

On Arch Linux, add the [Icenux pacman repository](https://github.com/Icenux/icenux#how-to-use-it)
and run `sudo pacman -Sy swaystat`, or install the package from the
[latest release](https://github.com/Icenux/swaystat/releases/latest):

```bash
sudo pacman -U swaystat-X.Y.Z-1-x86_64.pkg.tar.zst
```

## Requirements

- A compositor with `wlr-layer-shell` (Sway, Hyprland, river, labwc, KDE, …; not GNOME)
- GTK 4.12+ and `gtk4-layer-shell`
- Optional: `iwctl` or `nmcli` (SSID), `tailscale`, Docker (the `docker` group) or
  rootless Podman (`systemctl --user enable --now podman.socket`)

## What it shows

| Section | Shows |
|---|---|
| CPU | usage, package temperature, fan |
| RAM / Swap / Disk | used / total with a bar |
| System | uptime, battery and time left (all batteries combined) |
| Network | SSID, IPv4 and IPv6 address, public IP, Tailscale IP, up/down rate |
| Containers | running containers and their uptime |
| Top processes | the three busiest processes |

Rows whose source is missing are hidden. The text uses the desktop UI font.
The public IP comes from `https://icanhazip.com` every five minutes; turn it off with
`[public_ip] enabled = false`.

## Usage

Add to your Sway config:

```
exec swaystat
```

```
swaystat -config PATH   # default: ~/.config/swaystat/config.toml
swaystat -layer overlay # show above windows
swaystat -demo          # sample values instead of real ones
swaystat -version
```

## Configuration

Copy [`config.example.toml`](config.example.toml) to `~/.config/swaystat/config.toml`
and change what you need; every key is optional. Restart swaystat to apply changes.

## Development

Needs Go 1.24+ and `libgtk-4-dev libgtk4-layer-shell-dev` (Debian/Ubuntu).

```bash
go build -o swaystat ./cmd/swaystat
go test ./...
```

## License

[MIT](LICENSE)
