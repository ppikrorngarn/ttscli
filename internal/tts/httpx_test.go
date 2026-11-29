package tts

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"unicode/utf8"
)

func TestDefaultClient(t *testing.T) {
	got := defaultClient(nil)
	if got == nil || got.Timeout != defaultHTTPTimeout {
		t.Fatalf("nil client should yield the default client with timeout %v, got %#v", defaultHTTPTimeout, got)
	}

	custom := &http.Client{}
	if got := defaultClient(custom); got != custom {
		t.Fatalf("defaultClient must pass a non-nil client through, got %#v", got)
	}
}

func TestJoinURL(t *testing.T) {
	cases := []struct {
		name     string
		base     string
		path     string
		rawQuery string
		want     string
		wantErr  bool
	}{
		{"path only", "https://example.com", "/v1/voices", "", "https://example.com/v1/voices", false},
		{"encoded query", "https://example.com", "/v1/voices", "languageCode=en+US%2FTH", "https://example.com/v1/voices?languageCode=en+US%2FTH", false},
		{"raw query passthrough", "https://example.com", "/", "Action=CreateToken&Signature=abc%3D", "https://example.com/?Action=CreateToken&Signature=abc%3D", false},
		{"invalid base", "://invalid-base-url", "/v1/voices", "", "", true},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got, err := joinURL(tc.base, tc.path, tc.rawQuery)
			if tc.wantErr {
				if err == nil {
					t.Fatalf("expected error for base %q", tc.base)
				}
				return
			}
			if err != nil {
				t.Fatalf("joinURL returned error: %v", err)
			}
			if got != tc.want {
				t.Fatalf("joinURL = %q, want %q", got, tc.want)
			}
		})
	}
}

func TestDoRequestSuccess(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "audio/mpeg")
		w.Header().Set("X-Custom", "kept")
		w.WriteHeader(http.StatusCreated)
		fmt.Fprint(w, "mp3-bytes")
	}))
	defer srv.Close()

	req, err := http.NewRequestWithContext(context.Background(), http.MethodGet, srv.URL, nil)
	if err != nil {
		t.Fatalf("create request: %v", err)
	}
	body, header, status, err := doRequest(srv.Client(), req)
	if err != nil {
		t.Fatalf("doRequest returned error: %v", err)
	}
	if string(body) != "mp3-bytes" {
		t.Fatalf("unexpected body: %q", body)
	}
	if status != http.StatusCreated {
		t.Fatalf("unexpected status: %d", status)
	}
	if header.Get("Content-Type") != "audio/mpeg" || header.Get("X-Custom") != "kept" {
		t.Fatalf("response headers not returned: %#v", header)
	}
}

// Non-2xx is not an error from doRequest itself: providers need the body (and
// sometimes a header) to build their own API error.
func TestDoRequestNon2xxReturnsBodyAndStatus(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("x-amzn-ErrorType", "EngineNotSupportedException")
		w.WriteHeader(http.StatusBadRequest)
		fmt.Fprint(w, `{"message":"no neural"}`)
	}))
	defer srv.Close()

	req, err := http.NewRequestWithContext(context.Background(), http.MethodGet, srv.URL, nil)
	if err != nil {
		t.Fatalf("create request: %v", err)
	}
	body, header, status, err := doRequest(srv.Client(), req)
	if err != nil {
		t.Fatalf("doRequest should leave status errors to the provider, got: %v", err)
	}
	if status != http.StatusBadRequest || string(body) != `{"message":"no neural"}` {
		t.Fatalf("unexpected status/body: %d %q", status, body)
	}
	if header.Get("x-amzn-ErrorType") != "EngineNotSupportedException" {
		t.Fatalf("error type header not returned: %#v", header)
	}
}

func TestDoRequestTransportError(t *testing.T) {
	client := &http.Client{
		Transport: roundTripFunc(func(req *http.Request) (*http.Response, error) {
			return nil, errors.New("network down")
		}),
	}
	req, err := http.NewRequestWithContext(context.Background(), http.MethodGet, "https://example.com", nil)
	if err != nil {
		t.Fatalf("create request: %v", err)
	}
	_, _, _, err = doRequest(client, req)
	if err == nil || !strings.Contains(err.Error(), "http call") {
		t.Fatalf("expected http call error, got: %v", err)
	}
}

func TestDoRequestReadError(t *testing.T) {
	client := &http.Client{
		Transport: roundTripFunc(func(req *http.Request) (*http.Response, error) {
			return &http.Response{
				StatusCode: http.StatusOK,
				Body:       io.NopCloser(errReader{}),
				Header:     make(http.Header),
			}, nil
		}),
	}
	req, err := http.NewRequestWithContext(context.Background(), http.MethodGet, "https://example.com", nil)
	if err != nil {
		t.Fatalf("create request: %v", err)
	}
	_, _, _, err = doRequest(client, req)
	if err == nil || !strings.Contains(err.Error(), "read response") {
		t.Fatalf("expected read response error, got: %v", err)
	}
}

func TestDoRequestLimitsResponseBody(t *testing.T) {
	saved := maxResponseBytes
	maxResponseBytes = 16
	defer func() { maxResponseBytes = saved }()

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		fmt.Fprint(w, strings.Repeat("x", int(maxResponseBytes)+1))
	}))
	defer srv.Close()

	req, err := http.NewRequestWithContext(context.Background(), http.MethodGet, srv.URL, nil)
	if err != nil {
		t.Fatalf("create request: %v", err)
	}
	_, _, _, err = doRequest(srv.Client(), req)
	if err == nil || !strings.Contains(err.Error(), "exceeds") {
		t.Fatalf("expected size cap error, got: %v", err)
	}
}

func TestDoRequestAcceptsBodyAtLimit(t *testing.T) {
	saved := maxResponseBytes
	maxResponseBytes = 16
	defer func() { maxResponseBytes = saved }()

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		fmt.Fprint(w, strings.Repeat("x", int(maxResponseBytes)))
	}))
	defer srv.Close()

	req, err := http.NewRequestWithContext(context.Background(), http.MethodGet, srv.URL, nil)
	if err != nil {
		t.Fatalf("create request: %v", err)
	}
	body, _, _, err := doRequest(srv.Client(), req)
	if err != nil {
		t.Fatalf("body at the cap must be accepted, got: %v", err)
	}
	if len(body) != int(maxResponseBytes) {
		t.Fatalf("unexpected body length: %d", len(body))
	}
}

// The cap must apply through the providers' shared plumbing, not just when
// doRequest is called directly.
func TestProviderRequestHonorsResponseLimit(t *testing.T) {
	saved := maxResponseBytes
	maxResponseBytes = 16
	defer func() { maxResponseBytes = saved }()

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		fmt.Fprint(w, `{"voices":[`+strings.Repeat("x", 100)+`]}`)
	}))
	defer srv.Close()

	c := NewGCPClient("k", srv.Client())
	c.baseURL = srv.URL
	_, err := c.ListVoices(context.Background(), "")
	if err == nil || !strings.Contains(err.Error(), "exceeds") {
		t.Fatalf("expected size cap error from provider, got: %v", err)
	}
}

func TestPreviewBody(t *testing.T) {
	cases := []struct {
		name string
		body string
		want string
	}{
		{"empty", "", ""},
		{"trims whitespace", "  hello\n", "hello"},
		{"short body", "bad gateway", "bad gateway"},
		{"exactly at cap", strings.Repeat("x", errorBodyPreviewLen), strings.Repeat("x", errorBodyPreviewLen)},
		{"over cap", strings.Repeat("x", errorBodyPreviewLen+1), strings.Repeat("x", errorBodyPreviewLen) + "..."},
		// Rune-safe truncation: 250 three-byte runes must cut at 200 whole
		// runes, never mid-character.
		{"multibyte over cap", strings.Repeat("ก", errorBodyPreviewLen+50), strings.Repeat("ก", errorBodyPreviewLen) + "..."},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got := previewBody([]byte(tc.body))
			if got != tc.want {
				t.Fatalf("previewBody = %q, want %q", got, tc.want)
			}
			if !utf8.ValidString(got) {
				t.Fatalf("previewBody cut a UTF-8 character: %q", got)
			}
		})
	}
}

func TestIsAudioContentType(t *testing.T) {
	cases := map[string]bool{
		"":                                true,
		"audio/mp3":                       true,
		"audio/mpeg":                      true,
		"Audio/MPEG; charset=x":           true,
		"audio/ogg;codecs=opus":           true,
		"application/octet-stream":        true,
		"application/json":                false,
		"application/json; charset=utf-8": false,
		"text/plain; charset=utf-8":       false,
		"text/html":                       false,
		// Malformed parameters fall back to the part before the semicolon.
		"audio/mpeg; charset": true,
		"garbage":             false,
	}
	for ct, want := range cases {
		if got := isAudioContentType(ct); got != want {
			t.Fatalf("isAudioContentType(%q) = %v, want %v", ct, got, want)
		}
	}
}

func TestVoiceSpeaks(t *testing.T) {
	v := Voice{Name: "Aditi", LanguageCodes: []string{"hi-IN", "en-IN"}}
	cases := []struct {
		langCode string
		want     bool
	}{
		{"hi-IN", true},
		{"EN-in", true},
		{"en-US", false},
		{"", false},
	}
	for _, tc := range cases {
		if got := voiceSpeaks(v, tc.langCode); got != tc.want {
			t.Fatalf("voiceSpeaks(%q) = %v, want %v", tc.langCode, got, tc.want)
		}
	}
	if voiceSpeaks(Voice{Name: "NoCodes"}, "en-US") {
		t.Fatal("voice without language codes must not match")
	}
}
