# Changelog

All notable changes to swaystat are listed here.
The format follows [Keep a Changelog](https://keepachangelog.com/en/1.1.0/).

## [Unreleased]

### Changed

- Dependabot runs on Mondays at 06:00 (Europe/Prague).

## [0.0.1] - 2026-12-03

First release.

### Added

- Desktop system panel for Sway and other wlroots compositors: a rounded, translucent
  box on the bottom layer in the top-right corner of every monitor (GTK4 + gtk4-layer-shell).
- Sections: CPU (temperature, fan), memory, swap, disk, uptime, battery (all batteries summed),
  network (SSID, IPv4/IPv6, public IP, Tailscale, speed), Docker/Podman containers
  and the busiest processes.
- TOML configuration (`config.example.toml`), system font.
- Sample mode (`-demo`) with fixed values for screenshots.
- Packages: `.deb` (Debian 13 / Ubuntu 25.04 and newer) and Arch Linux, built by the release workflow.

[Unreleased]: https://github.com/Icenux/swaystat/compare/0.0.1...HEAD
[0.0.1]: https://github.com/Icenux/swaystat/releases/tag/0.0.1
