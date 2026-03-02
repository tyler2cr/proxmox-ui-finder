# pxfind Implementation Plan

> **For Claude:** REQUIRED SUB-SKILL: Use superpowers:executing-plans to implement this plan task-by-task.

**Goal:** Build a Go CLI tool that discovers Proxmox VE web UIs across Tailscale peers and local subnets, then opens them all in the browser.

**Architecture:** Three-phase pipeline — discover candidate IPs (Tailscale peers + local subnet enumeration), probe each on port 8006 to verify Proxmox, then print results and open in browser. All stdlib, no external deps.

**Tech Stack:** Go stdlib only (net, net/http, crypto/tls, encoding/json, os/exec, flag, sync)

---

### Task 0: Install Go and initialize the module

**Prerequisites:** Homebrew is available at `/opt/homebrew/bin/brew`.

**Step 1: Install Go**

Run: `brew install go`
Expected: Go installed successfully

**Step 2: Verify Go**

Run: `go version`
Expected: `go version go1.2x.x darwin/arm64` (or similar)

**Step 3: Initialize the Go module**

Run:
```bash
cd /Users/enfuse/code/proxmox-ui-finder
go mod init github.com/enfuse/proxmox-ui-finder
```
Expected: `go.mod` created

**Step 4: Commit**

```bash
git add go.mod
git commit -m "chore: initialize Go module"
```

---

### Task 1: Tailscale peer discovery

**Files:**
- Create: `discover.go`
- Create: `discover_test.go`

**Step 1: Write the failing test**

```go
// discover_test.go
package main

import (
	"testing"
)

func TestParseTailscaleStatus(t *testing.T) {
	jsonData := []byte(`{
		"Self": {
			"TailscaleIPs": ["100.64.0.1"],
			"HostName": "my-laptop"
		},
		"Peer": {
			"abc123": {
				"TailscaleIPs": ["100.64.0.2"],
				"HostName": "pve-node1",
				"Online": true
			},
			"def456": {
				"TailscaleIPs": ["100.64.0.3"],
				"HostName": "pve-node2",
				"Online": false
			}
		}
	}`)

	hosts := parseTailscaleStatus(jsonData)

	if len(hosts) != 3 {
		t.Fatalf("expected 3 hosts (self + 2 peers), got %d", len(hosts))
	}

	found := map[string]string{}
	for _, h := range hosts {
		found[h.IP] = h.Hostname
	}

	if found["100.64.0.1"] != "my-laptop" {
		t.Errorf("expected self node my-laptop, got %q", found["100.64.0.1"])
	}
	if found["100.64.0.2"] != "pve-node1" {
		t.Errorf("expected peer pve-node1, got %q", found["100.64.0.2"])
	}
	if found["100.64.0.3"] != "pve-node2" {
		t.Errorf("expected peer pve-node2, got %q", found["100.64.0.3"])
	}
}

func TestFindTailscaleCLI(t *testing.T) {
	// This test verifies the function returns a path or empty string without error
	path := findTailscaleCLI()
	// We can't assert which path — just that it doesn't panic
	_ = path
}
```

**Step 2: Run test to verify it fails**

Run: `go test -run TestParseTailscaleStatus -v`
Expected: FAIL — `parseTailscaleStatus` not defined

**Step 3: Write minimal implementation**

```go
// discover.go
package main

import (
	"encoding/json"
	"fmt"
	"net"
	"os"
	"os/exec"
)

// Host represents a discovered network host.
type Host struct {
	IP       string
	Hostname string
}

// tailscaleStatus mirrors the JSON from `tailscale status --json`.
type tailscaleStatus struct {
	Self struct {
		TailscaleIPs []string `json:"TailscaleIPs"`
		HostName     string   `json:"HostName"`
	} `json:"Self"`
	Peer map[string]struct {
		TailscaleIPs []string `json:"TailscaleIPs"`
		HostName     string   `json:"HostName"`
		Online       bool     `json:"Online"`
	} `json:"Peer"`
}

func parseTailscaleStatus(data []byte) []Host {
	var status tailscaleStatus
	if err := json.Unmarshal(data, &status); err != nil {
		return nil
	}

	var hosts []Host

	// Include self node
	if len(status.Self.TailscaleIPs) > 0 {
		hosts = append(hosts, Host{
			IP:       status.Self.TailscaleIPs[0],
			Hostname: status.Self.HostName,
		})
	}

	// Include all peers (online or not — they may come online)
	for _, peer := range status.Peer {
		if len(peer.TailscaleIPs) > 0 {
			hosts = append(hosts, Host{
				IP:       peer.TailscaleIPs[0],
				Hostname: peer.HostName,
			})
		}
	}

	return hosts
}

func findTailscaleCLI() string {
	// Try macOS app bundle path first
	appPath := "/Applications/Tailscale.app/Contents/MacOS/Tailscale"
	if _, err := os.Stat(appPath); err == nil {
		return appPath
	}

	// Try PATH
	if path, err := exec.LookPath("tailscale"); err == nil {
		return path
	}

	return ""
}

func discoverTailscalePeers() []Host {
	cli := findTailscaleCLI()
	if cli == "" {
		fmt.Fprintln(os.Stderr, "Warning: Tailscale CLI not found, skipping Tailscale peer discovery")
		return nil
	}

	cmd := exec.Command(cli, "status", "--json")
	output, err := cmd.Output()
	if err != nil {
		fmt.Fprintf(os.Stderr, "Warning: failed to run tailscale status: %v\n", err)
		return nil
	}

	hosts := parseTailscaleStatus(output)
	fmt.Printf("Scanning Tailscale peers... found %d peers\n", len(hosts))
	return hosts
}

func discoverLocalSubnets() ([]Host, []string) {
	ifaces, err := net.Interfaces()
	if err != nil {
		fmt.Fprintf(os.Stderr, "Error: failed to list network interfaces: %v\n", err)
		os.Exit(1)
	}

	seen := map[string]bool{}
	var hosts []Host
	var subnetNames []string

	for _, iface := range ifaces {
		// Skip loopback and down interfaces
		if iface.Flags&net.FlagLoopback != 0 || iface.Flags&net.FlagUp == 0 {
			continue
		}

		addrs, err := iface.Addrs()
		if err != nil {
			continue
		}

		for _, addr := range addrs {
			ipNet, ok := addr.(*net.IPNet)
			if !ok {
				continue
			}

			ip := ipNet.IP.To4()
			if ip == nil {
				continue // skip IPv6
			}

			// Skip Tailscale CGNAT range (100.64.0.0/10)
			if ip[0] == 100 && ip[1] >= 64 && ip[1] <= 127 {
				continue
			}

			cidr := ipNet.String()
			if seen[cidr] {
				continue
			}
			seen[cidr] = true

			ones, bits := ipNet.Mask.Size()
			if ones == 0 || bits == 0 {
				continue
			}

			// Skip subnets larger than /16 (too many hosts)
			if ones < 16 {
				continue
			}

			subnetNames = append(subnetNames, cidr)

			// Enumerate all IPs in the subnet
			for ip := cloneIP(ipNet.IP.Mask(ipNet.Mask)); ipNet.Contains(ip); incrementIP(ip) {
				hosts = append(hosts, Host{IP: ip.String()})
			}
		}
	}

	fmt.Printf("Scanning local subnets... found %d subnets (%s)\n", len(subnetNames), joinStrings(subnetNames))
	return hosts, subnetNames
}

func cloneIP(ip net.IP) net.IP {
	dup := make(net.IP, len(ip))
	copy(dup, ip)
	return dup
}

func incrementIP(ip net.IP) {
	for j := len(ip) - 1; j >= 0; j-- {
		ip[j]++
		if ip[j] > 0 {
			break
		}
	}
}

func joinStrings(ss []string) string {
	result := ""
	for i, s := range ss {
		if i > 0 {
			result += ", "
		}
		result += s
	}
	return result
}
```

**Step 4: Run tests to verify they pass**

Run: `go test -run "TestParseTailscaleStatus|TestFindTailscaleCLI" -v`
Expected: PASS

**Step 5: Commit**

```bash
git add discover.go discover_test.go
git commit -m "feat: add Tailscale peer discovery and local subnet enumeration"
```

---

### Task 2: Proxmox HTTPS probing

**Files:**
- Create: `probe.go`
- Create: `probe_test.go`

**Step 1: Write the failing test**

```go
// probe_test.go
package main

import (
	"crypto/tls"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

func TestProbeHost_Proxmox(t *testing.T) {
	// Simulate a Proxmox server
	ts := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		fmt.Fprint(w, `<html><title>Proxmox Virtual Environment</title><body>PVE</body></html>`)
	}))
	defer ts.Close()

	// Extract host:port from test server URL
	addr := strings.TrimPrefix(ts.URL, "https://")

	result := probeHost(addr, 3*time.Second, ts.Client())
	if !result {
		t.Error("expected probeHost to return true for Proxmox response")
	}
}

func TestProbeHost_NotProxmox(t *testing.T) {
	ts := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		fmt.Fprint(w, `<html><title>Some Other App</title></html>`)
	}))
	defer ts.Close()

	addr := strings.TrimPrefix(ts.URL, "https://")

	result := probeHost(addr, 3*time.Second, ts.Client())
	if result {
		t.Error("expected probeHost to return false for non-Proxmox response")
	}
}

func TestProbeHost_Timeout(t *testing.T) {
	// Server that never responds
	ts := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		time.Sleep(5 * time.Second)
	}))
	defer ts.Close()

	addr := strings.TrimPrefix(ts.URL, "https://")

	result := probeHost(addr, 500*time.Millisecond, ts.Client())
	if result {
		t.Error("expected probeHost to return false on timeout")
	}
}

func TestProbeHosts_Concurrent(t *testing.T) {
	// Two Proxmox servers
	handler := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		fmt.Fprint(w, `<title>Proxmox Virtual Environment</title>`)
	})
	ts1 := httptest.NewTLSServer(handler)
	defer ts1.Close()
	ts2 := httptest.NewTLSServer(handler)
	defer ts2.Close()

	// One non-Proxmox server
	ts3 := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		fmt.Fprint(w, `not proxmox`)
	}))
	defer ts3.Close()

	hosts := []Host{
		{IP: strings.TrimPrefix(ts1.URL, "https://"), Hostname: "pve1"},
		{IP: strings.TrimPrefix(ts2.URL, "https://"), Hostname: "pve2"},
		{IP: strings.TrimPrefix(ts3.URL, "https://"), Hostname: "other"},
	}

	// Use a custom client that trusts test server certs
	client := &http.Client{
		Transport: &http.Transport{
			TLSClientConfig: &tls.Config{InsecureSkipVerify: true},
		},
	}

	found := probeHosts(hosts, 3*time.Second, client)

	if len(found) != 2 {
		t.Fatalf("expected 2 Proxmox hosts, got %d", len(found))
	}
}
```

**Step 2: Run test to verify it fails**

Run: `go test -run "TestProbe" -v`
Expected: FAIL — `probeHost` not defined

**Step 3: Write minimal implementation**

```go
// probe.go
package main

import (
	"crypto/tls"
	"fmt"
	"io"
	"net/http"
	"strings"
	"sync"
	"time"
)

// probeHost checks if addr (host:port) is running Proxmox VE.
// If client is nil, a default insecure client is used.
func probeHost(addr string, timeout time.Duration, client *http.Client) bool {
	if client == nil {
		client = &http.Client{
			Timeout: timeout,
			Transport: &http.Transport{
				TLSClientConfig: &tls.Config{InsecureSkipVerify: true},
			},
		}
	} else {
		client.Timeout = timeout
	}

	resp, err := client.Get("https://" + addr)
	if err != nil {
		return false
	}
	defer resp.Body.Close()

	body, err := io.ReadAll(io.LimitReader(resp.Body, 64*1024))
	if err != nil {
		return false
	}

	content := string(body)
	return strings.Contains(content, "PVE") || strings.Contains(content, "Proxmox Virtual Environment")
}

// probeHosts probes all hosts concurrently and returns those running Proxmox.
func probeHosts(hosts []Host, timeout time.Duration, client *http.Client) []Host {
	var (
		mu    sync.Mutex
		found []Host
		wg    sync.WaitGroup
		sem   = make(chan struct{}, 50)
	)

	for _, h := range hosts {
		wg.Add(1)
		go func(host Host) {
			defer wg.Done()
			sem <- struct{}{}
			defer func() { <-sem }()

			addr := host.IP
			if !strings.Contains(addr, ":") {
				addr = addr + ":8006"
			}

			if probeHost(addr, timeout, client) {
				mu.Lock()
				found = append(found, host)
				mu.Unlock()
			}
		}(h)
	}

	wg.Wait()
	fmt.Printf("Probing %d hosts on port 8006...\n", len(hosts))
	return found
}
```

**Step 4: Run tests to verify they pass**

Run: `go test -run "TestProbe" -v`
Expected: PASS

**Step 5: Commit**

```bash
git add probe.go probe_test.go
git commit -m "feat: add concurrent Proxmox HTTPS probing"
```

---

### Task 3: CLI entry point and browser opening

**Files:**
- Create: `main.go`

**Step 1: Write main.go**

```go
// main.go
package main

import (
	"flag"
	"fmt"
	"os"
	"os/exec"
	"time"
)

func main() {
	noOpen := flag.Bool("no-open", false, "list discovered URLs without opening in browser")
	timeout := flag.Int("timeout", 3, "probe timeout in seconds")
	flag.Parse()

	probeDuration := time.Duration(*timeout) * time.Second

	// Phase 1: Discover candidate IPs
	var allHosts []Host
	hostnameMap := map[string]string{} // IP -> hostname

	// Tailscale peers
	tsHosts := discoverTailscalePeers()
	for _, h := range tsHosts {
		hostnameMap[h.IP] = h.Hostname
	}
	allHosts = append(allHosts, tsHosts...)

	// Local subnets
	localHosts, _ := discoverLocalSubnets()
	allHosts = append(allHosts, localHosts...)

	// Deduplicate by IP
	seen := map[string]bool{}
	var unique []Host
	for _, h := range allHosts {
		if !seen[h.IP] {
			seen[h.IP] = true
			if h.Hostname == "" {
				h.Hostname = hostnameMap[h.IP]
			}
			unique = append(unique, h)
		}
	}

	if len(unique) == 0 {
		fmt.Println("No hosts to scan.")
		os.Exit(0)
	}

	// Phase 2: Probe
	found := probeHosts(unique, probeDuration, nil)

	if len(found) == 0 {
		fmt.Println("\nNo Proxmox instances found.")
		os.Exit(0)
	}

	// Phase 3: Output
	fmt.Printf("\nFound %d Proxmox instance(s):\n", len(found))
	var urls []string
	for _, h := range found {
		url := fmt.Sprintf("https://%s:8006", h.IP)
		if h.Hostname != "" {
			fmt.Printf("  %s  (%s)\n", url, h.Hostname)
		} else {
			fmt.Printf("  %s\n", url)
		}
		urls = append(urls, url)
	}

	if *noOpen {
		return
	}

	fmt.Printf("\nOpening %d URL(s) in browser...\n", len(urls))
	for _, url := range urls {
		exec.Command("open", url).Start()
	}
}
```

**Step 2: Build and verify it compiles**

Run: `go build -o pxfind .`
Expected: Binary `pxfind` created with no errors

**Step 3: Run all tests**

Run: `go test -v ./...`
Expected: All tests PASS

**Step 4: Quick smoke test**

Run: `./pxfind --no-open`
Expected: Outputs scan progress, lists any found Proxmox instances (or "No Proxmox instances found")

**Step 5: Commit**

```bash
git add main.go
git commit -m "feat: add CLI entry point with browser opening"
```

---

### Task 4: Final integration and cleanup

**Step 1: Run full test suite**

Run: `go test -v -race ./...`
Expected: All tests PASS, no race conditions

**Step 2: Build final binary**

Run: `go build -o pxfind .`
Expected: Clean build

**Step 3: Test with --help flag**

Run: `./pxfind --help`
Expected: Shows usage with `--no-open` and `--timeout` flags

**Step 4: Commit any final changes**

```bash
git add -A
git commit -m "chore: final cleanup"
```
