package httpsecurity

import (
	"fmt"
	"net"
	"net/http"
	"net/url"
	"strings"
	"time"
)

// Client creates a bounded client that never follows redirects. Callers treat
// 3xx responses as failures, preventing credentials and queries crossing hosts.
func Client(timeout time.Duration) *http.Client {
	if timeout <= 0 {
		timeout = 5 * time.Second
	}
	return &http.Client{
		Timeout: timeout,
		CheckRedirect: func(*http.Request, []*http.Request) error {
			return http.ErrUseLastResponse
		},
	}
}

// ValidateEndpoint accepts clean absolute HTTP(S) service URLs. Query strings,
// userinfo, and fragments are rejected so they cannot carry hidden secrets.
func ValidateEndpoint(raw string) (*url.URL, error) {
	parsed, err := url.Parse(strings.TrimSpace(raw))
	if err != nil || parsed == nil || (parsed.Scheme != "http" && parsed.Scheme != "https") || parsed.Hostname() == "" || parsed.Opaque != "" || parsed.User != nil || parsed.RawQuery != "" || parsed.ForceQuery || parsed.Fragment != "" || strings.Contains(raw, "#") {
		return nil, fmt.Errorf("endpoint must be an absolute HTTP(S) URL without credentials, query, or fragment")
	}
	return parsed, nil
}

// IsLoopback reports whether a validated endpoint targets a local process.
func IsLoopback(endpoint *url.URL) bool {
	if endpoint == nil {
		return false
	}
	host := strings.TrimSuffix(strings.ToLower(endpoint.Hostname()), ".")
	if host == "localhost" {
		return true
	}
	ip := net.ParseIP(host)
	return ip != nil && ip.IsLoopback()
}
