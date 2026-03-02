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
	ts := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		fmt.Fprint(w, `<html><title>Proxmox Virtual Environment</title><body>PVE</body></html>`)
	}))
	defer ts.Close()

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
	handler := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		fmt.Fprint(w, `<title>Proxmox Virtual Environment</title>`)
	})
	ts1 := httptest.NewTLSServer(handler)
	defer ts1.Close()
	ts2 := httptest.NewTLSServer(handler)
	defer ts2.Close()

	ts3 := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		fmt.Fprint(w, `not proxmox`)
	}))
	defer ts3.Close()

	hosts := []Host{
		{IP: strings.TrimPrefix(ts1.URL, "https://"), Hostname: "pve1"},
		{IP: strings.TrimPrefix(ts2.URL, "https://"), Hostname: "pve2"},
		{IP: strings.TrimPrefix(ts3.URL, "https://"), Hostname: "other"},
	}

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
