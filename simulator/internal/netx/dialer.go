package netx

import (
	"context"
	"encoding/json"
	"fmt"
	"math/rand/v2"
	"net"
	"net/http"
	"net/url"
	"strings"
	"sync"
	"time"
)

const dohURL = "https://dns.alidns.com/resolve"

type cacheEntry struct {
	ips       []string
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
	ips, err := d.resolve(ctx, host)
	if err == nil {
		shuffled := make([]string, len(ips))
		copy(shuffled, ips)
		rand.Shuffle(len(shuffled), func(i, j int) { shuffled[i], shuffled[j] = shuffled[j], shuffled[i] })
		for _, ip := range shuffled {
			attemptCtx, cancel := context.WithTimeout(ctx, 5*time.Second)
			conn, dialErr := d.base.DialContext(attemptCtx, network, net.JoinHostPort(ip, port))
			cancel()
			if dialErr == nil {
				return conn, nil
			}
		}
		d.invalidate(host)
	}
	return d.base.DialContext(ctx, network, addr)
}

func (d *Dialer) Dial(network, address string) (net.Conn, error) {
	return d.DialContext(context.Background(), network, address)
}

func (d *Dialer) Resolve(ctx context.Context, host, port string) (string, error) {
	var lastErr error
	for cycle := 0; cycle < 5; cycle++ {
		if ctx.Err() != nil {
			return "", ctx.Err()
		}
		ips, err := d.resolve(ctx, host)
		if err != nil {
			lastErr = err
			continue
		}
		shuffled := make([]string, len(ips))
		copy(shuffled, ips)
		rand.Shuffle(len(shuffled), func(i, j int) { shuffled[i], shuffled[j] = shuffled[j], shuffled[i] })
		for _, ip := range shuffled {
			conn, dialErr := net.DialTimeout("tcp", net.JoinHostPort(ip, port), 1500*time.Millisecond)
			if dialErr == nil {
				_ = conn.Close()
				return ip, nil
			}
		}
		d.invalidate(host)
	}
	if lastErr == nil {
		lastErr = fmt.Errorf("no reachable IP for %s on port %s", host, port)
	}
	return "", lastErr
}

func (d *Dialer) invalidate(host string) {
	d.mu.Lock()
	delete(d.cache, host)
	d.mu.Unlock()
}

func (d *Dialer) resolve(ctx context.Context, host string) ([]string, error) {
	d.mu.Lock()
	if entry, ok := d.cache[host]; ok && time.Now().Before(entry.expiresAt) {
		d.mu.Unlock()
		return entry.ips, nil
	}
	d.mu.Unlock()

	reqURL := dohURL + "?name=" + url.QueryEscape(host) + "&type=A"
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, reqURL, nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("Accept", "application/dns-json")
	resp, err := d.dohClient.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("doh status %d", resp.StatusCode)
	}

	var payload struct {
		Answer []struct {
			Type int    `json:"type"`
			Data string `json:"data"`
		} `json:"Answer"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&payload); err != nil {
		return nil, err
	}
	ips := make([]string, 0, len(payload.Answer))
	for _, ans := range payload.Answer {
		if ans.Type == 1 && net.ParseIP(ans.Data) != nil {
			ips = append(ips, ans.Data)
		}
	}
	if len(ips) == 0 {
		return nil, fmt.Errorf("no A record for %s", host)
	}
	d.mu.Lock()
	d.cache[host] = cacheEntry{ips: ips, expiresAt: time.Now().Add(30 * time.Second)}
	d.mu.Unlock()
	return ips, nil
}
