# pxfind — Proxmox UI Finder

## Problem

User belongs to multiple Tailscale tailnets with access to different Proxmox clusters. Remembering the URLs for each Proxmox web UI is tedious.

## Solution

A Go CLI tool (`pxfind`) that discovers Proxmox VE web UIs across Tailscale peers and local subnets, lists them, and opens them all in the browser.

## Discovery Strategy

Two sources, run sequentially. IPs are deduplicated before probing.

### 1. Tailscale Peers

- Auto-detect CLI: try `/Applications/Tailscale.app/Contents/MacOS/Tailscale` first, then `tailscale` in PATH
- Run `tailscale status --json` to get all peer IPs and hostnames
- If CLI not found, print a warning and skip this step

### 2. Local Subnet Scan

- Enumerate non-loopback, non-Tailscale (non-100.64.0.0/10) network interfaces
- Scan all IPs in their CIDR ranges

## Probe Phase

For each unique IP:
- HTTPS GET to `https://<ip>:8006` with TLS verification disabled (Proxmox uses self-signed certs)
- 3-second connect timeout (configurable via `--timeout`)
- Verify response body contains `"PVE"` or `"Proxmox Virtual Environment"`
- Concurrent probing with a semaphore (limit ~50 goroutines)

## Output Phase

- Print each found instance as `https://<ip>:8006` with hostname if known from Tailscale
- Open all URLs in the default browser via `open` (macOS)

## CLI Interface

```
pxfind              # scan and open all found UIs
pxfind --no-open    # scan and list only, don't open browser
pxfind --timeout 5  # custom probe timeout in seconds (default 3)
```

## Output Example

```
Scanning Tailscale peers... found 12 peers
Scanning local subnets... found 2 subnets (192.168.1.0/24, 10.0.0.0/24)
Probing 268 hosts on port 8006...

Found 3 Proxmox instances:
  https://100.64.1.15:8006  (pve-node1)
  https://100.64.1.20:8006  (pve-cluster2)
  https://192.168.1.50:8006

Opening 3 URLs in browser...
```

## Project Structure

```
proxmox-ui-finder/
├── main.go           # CLI entry point, flag parsing, open browser
├── discover.go       # Tailscale peer discovery + subnet enumeration
├── probe.go          # Concurrent HTTPS probing + Proxmox verification
├── go.mod
```

No external dependencies — Go stdlib only.

## Error Handling

- Tailscale CLI missing: warn and continue with subnet scan only
- Individual probe failures: silently skip (expected for most IPs)
- No Proxmox found: print "No Proxmox instances found" and exit
- No network interfaces: error and exit
