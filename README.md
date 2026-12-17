# Control Room for LuCI

**See which exits your proxy groups use, how quickly websites respond, and when a route changes.** Control Room adds a native **Services → Control Room** view to OpenWrt. It works alongside an existing [Mihomo](https://github.com/MetaCubeX/mihomo) instance on the same router.

[Download the release candidate](https://github.com/unit117/luci-app-control-room/releases/tag/v2.0.0-rc1) · [Configuration](#configuration) · [Build and test](#build-and-test) · [MIT](LICENSE)

![Control Room dashboard with synthetic latency, transfer and incident data](docs/overview.png)

*Example data. The dashboard loads its scripts and styles locally.*

## What it does

- **Overview** plots exit latency and observed download rate. Filter by group, server, operator-supplied ISP label and time window. Select a web check to explore time to first byte separately from elapsed time.
- **Incidents & changes** shows controller errors, failed checks, recoveries and exit changes. The timeline records observations. A simultaneous outage and exit change alone cannot establish cause.
- **Routing** distinguishes a group's selected member from its underlying server. Open connections using earlier or different exits appear separately. Optional controls let an administrator change a selector or prepare device rules for review.
- **Setup** explains which settings to change on the router. The default configuration collects local data only. It never rewrites DNS, firewall or proxy rules, restarts Mihomo or tells it to close connections.

## Install

This release targets **opkg-based OpenWrt** with LuCI, rpcd, UCI, ca-bundle and a reachable local Mihomo controller. Check the actual package architecture and available storage before installing. Allow at least 10 MiB free for the binary and installation overhead.

```sh
opkg print-architecture
df -h /overlay
```

Download the matching IPK and SHA256SUMS from the same release. The available package architectures are `aarch64_cortex-a53`, `aarch64_generic` and `x86_64`. Verify the SHA-256 against the listed digest before installing. Do not force an architecture mismatch. For example, after copying just the chosen IPK to the router's /tmp directory, run

```sh
opkg install /tmp/luci-app-control-room_*.ipk
/etc/init.d/controlroom enable
/etc/init.d/controlroom start
ubus call controlroom status
```

Reopen LuCI after installation. The package asks rpcd to reload its plugins. If the menu is missing, sign out and back in. If the controlroom object is absent from `ubus list`, reload rpcd in a maintenance window.

**Scope of testing.** The generic ARM64 IPK was installed in an OpenWrt 24.10.5 root filesystem with Mihomo 1.19.35. A browser loaded the native LuCI view and displayed a live selector. The test container ran rpcd, ubus and uHTTPd manually with a simulated board identity. Full router boot and upgrades, physical devices, the SDK recipe and the other two hardware targets remain unverified. No Mihomo core, subscription, dashboard service or controller secret is bundled. No APK is provided.

## Configuration

Edit `/etc/config/controlroom` and run `/etc/init.d/controlroom restart` after saving. The named UCI section is `config main 'main'`. Start with local monitoring. For authenticated controllers, place the existing secret on a single line in `/etc/controlroom/secret`, owned by root with mode 0600. The containing directory should be root-owned with mode 0700. Keep Mihomo's API on loopback. The app reads this file locally and sends no controller secret to LuCI.

| Option | Default | Effect |
| --- | --- | --- |
| `port` | 9090 | HTTP controller at 127.0.0.1 |
| `interval` | 60 | Seconds between samples, 30–3600 |
| `isp` | empty | Optional label attached to each new sample |
| `probes` | 0 | Enable the external checks listed below |
| `timeout` | 6 | Check timeout in seconds, 2–12 |
| `proxy_port` | 0 | Local HTTP or mixed proxy port for the explicit check. Zero disables it |
| `allow_select` | 0 | Allow direct selector changes with LuCI write permission |
| `allow_rules` | 0 | Allow device rule exports with LuCI write permission |
| `autopilot` | empty | Exact name of one selector for optional failover. Requires both probes and allow_select |

### Measurements and privacy

Control Room uses a local procd sampler and an rpcd executable. It opens no listening socket. Users with read access can see group and server names, client IPs, DHCP names and check history. Grant the LuCI ACL only to trusted administrators. History is kept in RAM under /var/run/controlroom, bounded to 120 snapshots and 40 events. Large responses drop old samples first. Rebooting clears history.

**Only when probes are enabled**, the router looks up cp.cloudflare.com, connects to 1.1.1.1 on TCP 443, requests https://cp.cloudflare.com/generate_204 over its normal route and optionally through the local HTTP proxy, and requests up to 512 bytes from https://www.disneyplus.com/. These services receive the request and its egress IP. The checks use no account cookies and follow no redirects. A router-originated request can follow different rules from a LAN device. DNS success can mean a synthetic address. A TCP connection can be intercepted by transparent routing. Disney+ reachability does not verify region, account access, DRM or playback.

Rates come from byte-counter changes on connections visible at the sample boundary. Short connections can be missed. These rates describe observed use, not line capacity. Delays come from the server's own Mihomo history. Missing and stale checks leave gaps.

### Optional controls

A manual selector change uses Mihomo's controller. Existing sockets may stay on their previous exit. Device edits save a **rules fragment** in `/etc/controlroom/rules.yaml`. Review the individual entries and merge them into the existing rules list in the desired order. The app never applies the fragment. Use stable DHCP assignments. Removal from the fragment does not change any previously merged configuration.

Automatic failover is opt-in. Use a dedicated browsing selector with named, directly addressable leaf proxies. Avoid account-sensitive services, groups managed by other software, nested groups and subscription-only nodes without individual controller endpoints. The pilot checks the current node against the HTTPS 204 URL at most once per minute. After two timeouts or three checks of 700 ms or more it tries one alternative per check cycle. For latency changes the candidate must be below 700 ms and at least twice as fast. Manual selections through the app hold automation for 30 minutes. Automatic moves start a 10-minute cooldown. Disable automation by clearing the autopilot option and restarting the monitor. This does not undo a prior selection.

## Build and test

Use Go 1.23+, Python 3.9+ and Node.js 22+ for the tests. The standalone builder uses only standard libraries. From this directory run

```sh
go test -race ./...
go vet ./...
node --test ui/*.test.mjs
python3 -B -m unittest discover -s packaging
python3 packaging/build.py --arch aarch64_generic --arch aarch64_cortex-a53 --arch x86_64
(cd dist && sha256sum -c SHA256SUMS)
```

Use the same toolchain versions and SOURCE_DATE_EPOCH for reproducibility. The root Makefile is an alternative OpenWrt SDK recipe for ARM64 and x86-64. Place this directory under package/luci-app-control-room in a matching SDK and run `make package/luci-app-control-room/compile V=s` with Go on PATH.

## Uninstall

```sh
/etc/init.d/controlroom stop
/etc/init.d/controlroom disable
opkg remove luci-app-control-room
```

Review retained files in /etc/controlroom and any manually integrated rules. Removing the app leaves Mihomo running.
