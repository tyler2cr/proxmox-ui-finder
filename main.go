// main.go
package main

import (
	"flag"
	"fmt"
	"net"
	"os"
	"os/exec"
	"sort"
	"time"
)

func main() {
	noOpen := flag.Bool("no-open", false, "list discovered URLs without opening in browser")
	timeout := flag.Int("timeout", 3, "probe timeout in seconds")
	flag.Parse()

	if *timeout <= 0 {
		fmt.Fprintln(os.Stderr, "Error: --timeout must be a positive integer")
		os.Exit(1)
	}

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

	// Sort results by IP for consistent output
	sort.Slice(found, func(i, j int) bool {
		ipI := net.ParseIP(found[i].IP)
		ipJ := net.ParseIP(found[j].IP)
		if ipI == nil || ipJ == nil {
			return found[i].IP < found[j].IP
		}
		return string(ipI) < string(ipJ)
	})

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
		if err := exec.Command("open", url).Start(); err != nil {
			fmt.Fprintf(os.Stderr, "Warning: failed to open %s: %v\n", url, err)
		}
	}
}
