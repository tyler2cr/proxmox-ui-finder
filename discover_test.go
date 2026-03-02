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

func TestParseTailscaleStatus_InvalidJSON(t *testing.T) {
	hosts := parseTailscaleStatus([]byte(`{invalid`))
	if hosts != nil {
		t.Errorf("expected nil for invalid JSON, got %v", hosts)
	}
}

func TestParseTailscaleStatus_EmptyPeers(t *testing.T) {
	data := []byte(`{"Self":{"TailscaleIPs":["100.64.0.1"],"HostName":"me"},"Peer":{}}`)
	hosts := parseTailscaleStatus(data)
	if len(hosts) != 1 {
		t.Fatalf("expected 1 host (self only), got %d", len(hosts))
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
