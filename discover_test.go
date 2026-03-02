// discover_test.go
package main

import (
	"net"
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
				"Online": true,
				"AllowedIPs": ["100.64.0.2/32", "fd7a:115c:a1e0::1/128"]
			},
			"def456": {
				"TailscaleIPs": ["100.64.0.3"],
				"HostName": "pve-node2",
				"Online": false,
				"AllowedIPs": ["100.64.0.3/32", "fd7a:115c:a1e0::2/128", "10.1.160.0/24"]
			}
		}
	}`)

	hosts, routedSubnets := parseTailscaleStatus(jsonData)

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

	// Should extract the routed subnet (10.1.160.0/24) but skip CGNAT and IPv6
	if len(routedSubnets) != 1 {
		t.Fatalf("expected 1 routed subnet, got %d: %v", len(routedSubnets), routedSubnets)
	}
	if routedSubnets[0] != "10.1.160.0/24" {
		t.Errorf("expected routed subnet 10.1.160.0/24, got %q", routedSubnets[0])
	}
}

func TestParseTailscaleStatus_InvalidJSON(t *testing.T) {
	hosts, subnets := parseTailscaleStatus([]byte(`{invalid`))
	if hosts != nil {
		t.Errorf("expected nil hosts for invalid JSON, got %v", hosts)
	}
	if subnets != nil {
		t.Errorf("expected nil subnets for invalid JSON, got %v", subnets)
	}
}

func TestParseTailscaleStatus_EmptyPeers(t *testing.T) {
	data := []byte(`{"Self":{"TailscaleIPs":["100.64.0.1"],"HostName":"me"},"Peer":{}}`)
	hosts, subnets := parseTailscaleStatus(data)
	if len(hosts) != 1 {
		t.Fatalf("expected 1 host (self only), got %d", len(hosts))
	}
	if len(subnets) != 0 {
		t.Errorf("expected 0 routed subnets, got %d", len(subnets))
	}
}

func TestEnumerateSubnet(t *testing.T) {
	hosts := enumerateSubnet("10.1.160.0/30")
	// /30 = 4 IPs: .0, .1, .2, .3
	if len(hosts) != 4 {
		t.Fatalf("expected 4 hosts for /30, got %d", len(hosts))
	}
	if hosts[0].IP != "10.1.160.0" {
		t.Errorf("expected first IP 10.1.160.0, got %s", hosts[0].IP)
	}
	if hosts[3].IP != "10.1.160.3" {
		t.Errorf("expected last IP 10.1.160.3, got %s", hosts[3].IP)
	}
}

func TestEnumerateSubnet_TooLarge(t *testing.T) {
	hosts := enumerateSubnet("10.0.0.0/8")
	if hosts != nil {
		t.Errorf("expected nil for subnet larger than /16, got %d hosts", len(hosts))
	}
}

func TestIncrementIP(t *testing.T) {
	ip := net.IPv4(192, 168, 1, 254).To4()
	incrementIP(ip)
	if ip.String() != "192.168.1.255" {
		t.Errorf("expected 192.168.1.255, got %s", ip.String())
	}
}

func TestFindTailscaleCLI(t *testing.T) {
	path := findTailscaleCLI()
	_ = path
}
