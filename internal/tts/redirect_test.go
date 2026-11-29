package tts

import (
	"net/http"
	"net/http/httptest"
	"sync/atomic"
	"testing"
)

func TestDefaultClientNoRedirects(t *testing.T) {
	client := defaultClient(nil)
	if client.Timeout != defaultHTTPTimeout {
		t.Fatalf("expected %v timeout, got %v", defaultHTTPTimeout, client.Timeout)
	}
	if client.CheckRedirect == nil {
		t.Fatal("expected CheckRedirect to be set")
	}
	if err := client.CheckRedirect(nil, nil); err != http.ErrUseLastResponse {
		t.Fatalf("expected http.ErrUseLastResponse, got %v", err)
	}
}

func TestProviderNilHTTPClientNeverFollowsRedirects(t *testing.T) {
	clients := map[string]func() *http.Client{
		"gcp":     func() *http.Client { return NewGCPClient("k", nil).httpClient },
		"aws":     func() *http.Client { return NewAWSClient("id", "secret", "us-east-1", nil).httpClient },
		"azure":   func() *http.Client { return NewAzureClient("k", "eastus", nil).httpClient },
		"ibm":     func() *http.Client { return NewIBMClient("k", "https://example.com/instances/abc", nil).httpClient },
		"alibaba": func() *http.Client { return NewAlibabaClient("id", "secret", "app", "cn-shanghai", nil).httpClient },
	}
	for name, get := range clients {
		client := get()
		if client == nil || client.Timeout != defaultHTTPTimeout {
			t.Fatalf("%s: expected default client with %v timeout, got %#v", name, defaultHTTPTimeout, client)
		}
		if client.CheckRedirect == nil {
			t.Fatalf("%s: default client must not follow redirects", name)
		}
		if err := client.CheckRedirect(nil, nil); err != http.ErrUseLastResponse {
			t.Fatalf("%s: expected http.ErrUseLastResponse, got %v", name, err)
		}
	}
}

func TestDefaultHTTPClientDoesNotForwardCredentialHeadersOnRedirect(t *testing.T) {
	var targetHits atomic.Int32
	target := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		targetHits.Add(1)
		w.WriteHeader(http.StatusOK)
	}))
	defer target.Close()

	origin := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		http.Redirect(w, r, target.URL, http.StatusFound)
	}))
	defer origin.Close()

	req, err := http.NewRequest(http.MethodGet, origin.URL, nil)
	if err != nil {
		t.Fatalf("create request: %v", err)
	}
	req.Header.Set("X-Goog-Api-Key", "secret")
	resp, err := defaultClient(nil).Do(req)
	if err != nil {
		t.Fatalf("request returned error: %v", err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusFound {
		t.Fatalf("expected the redirect response itself (302), got %d", resp.StatusCode)
	}
	if got := targetHits.Load(); got != 0 {
		t.Fatalf("redirect target must not be requested, got %d hits", got)
	}
}
