package tts

// Shared HTTP plumbing for every provider: default client construction, URL
// building, request execution with a response size cap, and the small helpers
// used to classify and quote responses. On top of these, each provider keeps
// only its auth headers/signing and its error-body parsing.

import (
	"fmt"
	"io"
	"mime"
	"net/http"
	"net/url"
	"strings"
	"time"
)

const (
	// defaultHTTPTimeout applies when a constructor is given a nil client.
	defaultHTTPTimeout = 30 * time.Second

	// errorBodyPreviewLen caps how many runes of an unexpected response body
	// are echoed back in an error message.
	errorBodyPreviewLen = 200
)

// maxResponseBytes caps how much of a response body doRequest reads, so a
// runaway or hostile server cannot exhaust memory. It is a variable so tests
// can lower it; production code never changes it.
var maxResponseBytes int64 = 32 << 20 // 32 MiB

// defaultClient returns c, or a client with defaultHTTPTimeout when c is nil.
// The default client never follows redirects: none of the provider APIs needs
// them, and following one could forward credential headers (X-Goog-Api-Key,
// Ocp-Apim-Subscription-Key, X-NLS-Token) to another host.
func defaultClient(c *http.Client) *http.Client {
	if c != nil {
		return c
	}
	return &http.Client{
		Timeout: defaultHTTPTimeout,
		CheckRedirect: func(_ *http.Request, _ []*http.Request) error {
			return http.ErrUseLastResponse
		},
	}
}

// joinURL resolves path and rawQuery against base. Providers whose service
// URL carries its own path (IBM instance URLs) concatenate instead and keep
// their own builder.
func joinURL(base, path, rawQuery string) (string, error) {
	u, err := url.Parse(base)
	if err != nil {
		return "", err
	}
	ref := &url.URL{Path: path, RawQuery: rawQuery}
	return u.ResolveReference(ref).String(), nil
}

// doRequest sends req and reads the whole response body, capped at
// maxResponseBytes. It returns the body, the response headers and the status
// code; err is non-nil only for transport, read and size-cap failures. Status
// classification and error-body parsing are left to the provider, which needs
// the body (and sometimes a header) to build its own API error.
func doRequest(client *http.Client, req *http.Request) ([]byte, http.Header, int, error) {
	resp, err := client.Do(req)
	if err != nil {
		return nil, nil, 0, fmt.Errorf("http call: %w", err)
	}
	defer resp.Body.Close()

	body, err := io.ReadAll(io.LimitReader(resp.Body, maxResponseBytes+1))
	if err != nil {
		return nil, nil, resp.StatusCode, fmt.Errorf("read response: %w", err)
	}
	if int64(len(body)) > maxResponseBytes {
		return nil, nil, resp.StatusCode, fmt.Errorf("read response: body exceeds %d bytes", maxResponseBytes)
	}
	return body, resp.Header, resp.StatusCode, nil
}

// previewBody quotes at most errorBodyPreviewLen runes of body for an error
// message, appending "..." when truncated. Rune-based truncation never cuts a
// UTF-8 character in half.
func previewBody(body []byte) string {
	runes := []rune(strings.TrimSpace(string(body)))
	if len(runes) > errorBodyPreviewLen {
		return string(runes[:errorBodyPreviewLen]) + "..."
	}
	return string(runes)
}

// isAudioContentType accepts audio/* and application/octet-stream, and an
// absent header. Anything else (JSON, HTML, text) is treated as a non-audio
// response so the caller does not save garbage as an MP3.
func isAudioContentType(contentType string) bool {
	if strings.TrimSpace(contentType) == "" {
		return true
	}
	mediaType, _, err := mime.ParseMediaType(contentType)
	if err != nil {
		mediaType = strings.ToLower(strings.TrimSpace(strings.Split(contentType, ";")[0]))
	}
	return strings.HasPrefix(mediaType, "audio/") || mediaType == "application/octet-stream"
}

// voiceSpeaks reports whether any of the voice's language codes equals
// langCode, ignoring case. Services without a server-side language filter use
// it to apply the filter client side.
func voiceSpeaks(v Voice, langCode string) bool {
	for _, code := range v.LanguageCodes {
		if strings.EqualFold(code, langCode) {
			return true
		}
	}
	return false
}
