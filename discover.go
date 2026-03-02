// discover.go
package main

import (
	"encoding/json"
	"fmt"
	"net"
	"os"
	"os/exec"
	"strings"
)

// Host represents a discovered network host.
type Host struct {
	IP       string
	Hostname string
}

// tailscaleStatus mirrors the JSON from "tailscale status --json".
type tailscaleStatus struct {
	Self struct {
		TailscaleIPs []string `json:"TailscaleIPs"`
		HostName     string   `json:"HostName"`
	} `json:"Self"`
	Peer map[string]struct {
		TailscaleIPs []string `json:"TailscaleIPs"`
		HostName     string   `json:"HostName"`
		Online       bool     `json:"Online"`
		AllowedIPs   []string `json:"AllowedIPs"`
	} `json:"Peer"`
}

// parseTailscaleStatus unmarshals tailscale status JSON and returns discovered peer hosts
// and any routed subnets advertised by subnet routers.
func parseTailscaleStatus(data []byte) ([]Host, []string) {
	var status tailscaleStatus
	if err := json.Unmarshal(data, &status); err != nil {
		return nil, nil
	}

	var hosts []Host
	var routedSubnets []string

	if len(status.Self.TailscaleIPs) > 0 {
		hosts = append(hosts, Host{
			IP:       status.Self.TailscaleIPs[0],
			Hostname: status.Self.HostName,
		})
	}

	for _, peer := range status.Peer {
		if len(peer.TailscaleIPs) > 0 {
			hosts = append(hosts, Host{
				IP:       peer.TailscaleIPs[0],
				Hostname: peer.HostName,
			})
		}

		// Collect routed subnets from AllowedIPs (skip Tailscale CGNAT and IPv6)
		for _, cidr := range peer.AllowedIPs {
			if strings.Contains(cidr, ":") {
				continue // skip IPv6
			}
			ip, _, err := net.ParseCIDR(cidr)
			if err != nil {
				continue
			}
			ipv4 := ip.To4()
			if ipv4 == nil {
				continue
			}
			// Skip Tailscale CGNAT range (100.64.0.0/10)
			if ipv4[0] == 100 && ipv4[1] >= 64 && ipv4[1] <= 127 {
				continue
			}
			routedSubnets = append(routedSubnets, cidr)
		}
	}

	return hosts, routedSubnets
}

// enumerateSubnet returns all host IPs in a CIDR range.
func enumerateSubnet(cidr string) []Host {
	_, ipNet, err := net.ParseCIDR(cidr)
	if err != nil {
		return nil
	}

	ones, bits := ipNet.Mask.Size()
	if ones == 0 || bits == 0 {
		return nil
	}

	// Skip subnets larger than /16
	if ones < 16 {
		return nil
	}

	var hosts []Host
	for ip := cloneIP(ipNet.IP.Mask(ipNet.Mask)); ipNet.Contains(ip); incrementIP(ip) {
		hosts = append(hosts, Host{IP: ip.String()})
	}
	return hosts
}

// findTailscaleCLI locates the tailscale CLI binary on the system.
func findTailscaleCLI() string {
	appPath := "/Applications/Tailscale.app/Contents/MacOS/Tailscale"
	if _, err := os.Stat(appPath); err == nil {
		return appPath
	}

	if path, err := exec.LookPath("tailscale"); err == nil {
		return path
	}

	return ""
}

// discoverTailscalePeers queries the Tailscale daemon and returns all known peers
// plus hosts enumerated from routed subnets advertised by subnet routers.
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

	peerHosts, routedSubnets := parseTailscaleStatus(output)
	fmt.Printf("Scanning Tailscale peers... found %d peers\n", len(peerHosts))

	var allHosts []Host
	allHosts = append(allHosts, peerHosts...)

	if len(routedSubnets) > 0 {
		fmt.Printf("Scanning Tailscale routed subnets... found %d subnets (%s)\n",
			len(routedSubnets), strings.Join(routedSubnets, ", "))
		for _, cidr := range routedSubnets {
			allHosts = append(allHosts, enumerateSubnet(cidr)...)
		}
	}

	return allHosts
}

// discoverLocalSubnets enumerates local network interfaces and returns hosts for each subnet.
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
				continue
			}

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

			if ones < 16 {
				continue
			}

			subnetNames = append(subnetNames, cidr)

			for ip := cloneIP(ipNet.IP.Mask(ipNet.Mask)); ipNet.Contains(ip); incrementIP(ip) {
				hosts = append(hosts, Host{IP: ip.String()})
			}
		}
	}

	fmt.Printf("Scanning local subnets... found %d subnets (%s)\n", len(subnetNames), strings.Join(subnetNames, ", "))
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
