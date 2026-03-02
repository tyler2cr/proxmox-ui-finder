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
		// Shallow copy to avoid mutating the caller's client (race-safe)
		c := *client
		c.Timeout = timeout
		client = &c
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
	if client == nil {
		client = &http.Client{
			Transport: &http.Transport{
				TLSClientConfig: &tls.Config{InsecureSkipVerify: true},
			},
		}
	}

	var (
		mu    sync.Mutex
		found []Host
		wg    sync.WaitGroup
		sem   = make(chan struct{}, 256)
	)

	fmt.Printf("Probing %d hosts on port 8006...\n", len(hosts))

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
	return found
}
