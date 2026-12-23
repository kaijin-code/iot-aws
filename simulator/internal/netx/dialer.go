package netx

import (
	"context"
	"encoding/json"
	"fmt"
	"net"
	"net/http"
	"net/url"
	"strings"
	"sync"
	"time"
)

const dohURL = "https://dns.alidns.com/resolve"

type cacheEntry struct {
	ip        string
	expiresAt time.Time
}

type Dialer struct {
	base      *net.Dialer
	dohClient *http.Client
	mu        sync.Mutex
	cache     map[string]cacheEntry
}

func NewDialer() *Dialer {
	return &Dialer{
		base:      &net.Dialer{Timeout: 10 * time.Second, KeepAlive: 30 * time.Second},
		dohClient: &http.Client{Timeout: 5 * time.Second},
		cache:     map[string]cacheEntry{},
	}
}

func NewHTTPClient() *http.Client {
	return &http.Client{
		Transport: &http.Transport{
			DialContext:         NewDialer().DialContext,
			TLSHandshakeTimeout: 10 * time.Second,
			IdleConnTimeout:     30 * time.Second,
			MaxIdleConns:        10,
		},
		Timeout: 30 * time.Second,
	}
}

// Local DNS has been observed to return non-AWS IPs for *.amazonaws.com;
// resolve those hosts via DoH first and fall back to the system resolver on failure.
func shouldResolve(host string) bool {
	host = strings.ToLower(host)
	return strings.HasSuffix(host, ".amazonaws.com") || strings.HasSuffix(host, ".api.aws")
}

func (d *Dialer) DialContext(ctx context.Context, network, addr string) (net.Conn, error) {
	host, port, err := net.SplitHostPort(addr)
	if err != nil || !shouldResolve(host) {
		return d.base.DialContext(ctx, network, addr)
	}
	ip, err := d.resolve(ctx, host)
	if err != nil {
		return d.base.DialContext(ctx, network, addr)
	}
	return d.base.DialContext(ctx, network, net.JoinHostPort(ip, port))
}

func (d *Dialer) Dial(network, address string) (net.Conn, error) {
	return d.DialContext(context.Background(), network, address)
}

func (d *Dialer) Resolve(ctx context.Context, host string) (string, error) {
	return d.resolve(ctx, host)
}

func (d *Dialer) resolve(ctx context.Context, host string) (string, error) {
	d.mu.Lock()
	if entry, ok := d.cache[host]; ok && time.Now().Before(entry.expiresAt) {
		d.mu.Unlock()
		return entry.ip, nil
	}
	d.mu.Unlock()

	reqURL := dohURL + "?name=" + url.QueryEscape(host) + "&type=A"
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, reqURL, nil)
	if err != nil {
		return "", err
	}
	req.Header.Set("Accept", "application/dns-json")
	resp, err := d.dohClient.Do(req)
	if err != nil {
		return "", err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return "", fmt.Errorf("doh status %d", resp.StatusCode)
	}

	var payload struct {
		Answer []struct {
			Type int    `json:"type"`
			Data string `json:"data"`
		} `json:"Answer"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&payload); err != nil {
		return "", err
	}
	for _, ans := range payload.Answer {
		if ans.Type == 1 && net.ParseIP(ans.Data) != nil {
			d.mu.Lock()
			d.cache[host] = cacheEntry{ip: ans.Data, expiresAt: time.Now().Add(2 * time.Minute)}
			d.mu.Unlock()
			return ans.Data, nil
		}
	}
	return "", fmt.Errorf("no A record for %s", host)
}
