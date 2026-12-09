package httpsecurity

import (
	"io"
	"net/http"
	"strings"
	"testing"
)

func TestValidateEndpointRejectsUnsafeOrMalformedValues(t *testing.T) {
	for _, endpoint := range []string{
		"//example.com", "ftp://example.com", "http:///missing-host", "http://user:pass@example.com",
		"http://example.com/?token=secret", "http://example.com/#fragment", "http://example.com\\@evil.example",
	} {
		t.Run(endpoint, func(t *testing.T) {
			if _, err := ValidateEndpoint(endpoint); err == nil {
				t.Fatalf("ValidateEndpoint(%q) accepted unsafe endpoint", endpoint)
			}
		})
	}
}

func TestValidateEndpointAcceptsCleanHTTPAndHTTPS(t *testing.T) {
	for _, endpoint := range []string{"http://localhost:9090/prom", "https://prom.example/base"} {
		if _, err := ValidateEndpoint(endpoint); err != nil {
			t.Errorf("ValidateEndpoint(%q): %v", endpoint, err)
		}
	}
}

func TestClientDoesNotFollowRedirects(t *testing.T) {
	requests := 0
	client := Client(0)
	client.Transport = roundTripFunc(func(req *http.Request) (*http.Response, error) {
		requests++
		return &http.Response{StatusCode: http.StatusFound, Header: http.Header{"Location": []string{"http://redirect.invalid/"}}, Body: io.NopCloser(strings.NewReader("")), Request: req}, nil
	})
	resp, err := client.Get("http://source.invalid/")
	if err != nil {
		t.Fatal(err)
	}
	resp.Body.Close()
	if resp.StatusCode != http.StatusFound || requests != 1 {
		t.Fatalf("redirect response = %d, requests = %d", resp.StatusCode, requests)
	}
}

type roundTripFunc func(*http.Request) (*http.Response, error)

func (f roundTripFunc) RoundTrip(req *http.Request) (*http.Response, error) { return f(req) }
