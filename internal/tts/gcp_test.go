package tts

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
)

func TestTTSClientSynthesizeSuccess(t *testing.T) {
	audio := []byte("hello-audio")
	audioB64 := base64.StdEncoding.EncodeToString(audio)

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != apiPathSynthesize {
			t.Fatalf("unexpected path: %s", r.URL.Path)
		}
		assertAPIKeyHeader(t, r)
		w.Header().Set("Content-Type", "application/json")
		fmt.Fprintf(w, `{"audioContent":"%s"}`, audioB64)
	}))
	defer srv.Close()

	c := NewGCPClient("k", srv.Client())
	c.baseURL = srv.URL

	got, err := c.Synthesize(context.Background(), SynthRequest{Text: "hello", LanguageCode: "en-US", VoiceName: "en-US-Neural2-F"})
	if err != nil {
		t.Fatalf("Synthesize returned error: %v", err)
	}
	if string(got) != string(audio) {
		t.Fatalf("unexpected audio payload: %q", string(got))
	}
}

func TestTTSClientSynthesizeRequestPayload(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		assertAPIKeyHeader(t, r)
		var req gcpSynthesizeRequest
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
			t.Fatalf("failed to decode request payload: %v", err)
		}
		if req.Input.Text != "hello world" {
			t.Fatalf("unexpected input text: %q", req.Input.Text)
		}
		if req.Voice.LanguageCode != "en-GB" {
			t.Fatalf("unexpected language code: %q", req.Voice.LanguageCode)
		}
		if req.Voice.Name != "en-GB-Neural2-B" {
			t.Fatalf("unexpected voice name: %q", req.Voice.Name)
		}
		if req.AudioConfig.AudioEncoding != AudioEncodingMP3 {
			t.Fatalf("unexpected audio encoding: %q", req.AudioConfig.AudioEncoding)
		}
		fmt.Fprint(w, `{"audioContent":"aGVsbG8="}`)
	}))
	defer srv.Close()

	c := NewGCPClient("k", srv.Client())
	c.baseURL = srv.URL

	_, err := c.Synthesize(context.Background(), SynthRequest{Text: "hello world", LanguageCode: "en-GB", VoiceName: "en-GB-Neural2-B"})
	if err != nil {
		t.Fatalf("Synthesize returned error: %v", err)
	}
}

func TestTTSClientSynthesizeErrorStatus(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		assertAPIKeyHeader(t, r)
		http.Error(w, "bad request", http.StatusBadRequest)
	}))
	defer srv.Close()

	c := NewGCPClient("k", srv.Client())
	c.baseURL = srv.URL

	_, err := c.Synthesize(context.Background(), SynthRequest{Text: "hello", LanguageCode: "en-US", VoiceName: "en-US-Neural2-F"})
	want := "tts request failed with status 400"
	if err == nil || err.Error() != want {
		t.Fatalf("expected %q, got: %v", want, err)
	}
}

func TestTTSClientSynthesizeErrorStatusStructuredMessage(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		assertAPIKeyHeader(t, r)
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusBadRequest)
		fmt.Fprint(w, `{"error":{"message":"API key not valid"}}`)
	}))
	defer srv.Close()

	c := NewGCPClient("k", srv.Client())
	c.baseURL = srv.URL

	_, err := c.Synthesize(context.Background(), SynthRequest{Text: "hello", LanguageCode: "en-US", VoiceName: "en-US-Neural2-F"})
	want := "tts request failed with status 400: API key not valid"
	if err == nil || err.Error() != want {
		t.Fatalf("expected %q, got: %v", want, err)
	}
}

func TestTTSClientSynthesizeInvalidBase64(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		assertAPIKeyHeader(t, r)
		w.Header().Set("Content-Type", "application/json")
		fmt.Fprint(w, `{"audioContent":"$$$"}`)
	}))
	defer srv.Close()

	c := NewGCPClient("k", srv.Client())
	c.baseURL = srv.URL

	_, err := c.Synthesize(context.Background(), SynthRequest{Text: "hello", LanguageCode: "en-US", VoiceName: "en-US-Neural2-F"})
	if err == nil || !strings.Contains(err.Error(), "decode audioContent") {
		t.Fatalf("expected decode error, got: %v", err)
	}
}

func TestTTSClientSynthesizeInvalidJSON(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		assertAPIKeyHeader(t, r)
		w.Header().Set("Content-Type", "application/json")
		fmt.Fprint(w, `{invalid-json`)
	}))
	defer srv.Close()

	c := NewGCPClient("k", srv.Client())
	c.baseURL = srv.URL

	_, err := c.Synthesize(context.Background(), SynthRequest{Text: "hello", LanguageCode: "en-US", VoiceName: "en-US-Neural2-F"})
	if err == nil || !strings.Contains(err.Error(), "unmarshal response") {
		t.Fatalf("expected unmarshal error, got: %v", err)
	}
}

func TestTTSClientSynthesizeEmptyAudioContent(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		assertAPIKeyHeader(t, r)
		w.Header().Set("Content-Type", "application/json")
		fmt.Fprint(w, `{"audioContent":""}`)
	}))
	defer srv.Close()

	c := NewGCPClient("k", srv.Client())
	c.baseURL = srv.URL

	_, err := c.Synthesize(context.Background(), SynthRequest{Text: "hello", LanguageCode: "en-US", VoiceName: "en-US-Neural2-F"})
	if err == nil || !strings.Contains(err.Error(), "empty audioContent") {
		t.Fatalf("expected empty audioContent error, got: %v", err)
	}
}

func TestTTSClientListVoicesSuccess(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != apiPathVoices {
			t.Fatalf("unexpected path: %s", r.URL.Path)
		}
		assertAPIKeyHeader(t, r)
		if got := r.URL.Query().Get("languageCode"); got != "en-GB" {
			t.Fatalf("unexpected languageCode query: %q", got)
		}
		fmt.Fprint(w, `{"voices":[{"languageCodes":["en-GB"],"name":"en-GB-Neural2-B","ssmlGender":"MALE"}]}`)
	}))
	defer srv.Close()

	c := NewGCPClient("k", srv.Client())
	c.baseURL = srv.URL

	voices, err := c.ListVoices(context.Background(), "en-GB")
	if err != nil {
		t.Fatalf("ListVoices returned error: %v", err)
	}
	if len(voices) != 1 || voices[0].Name != "en-GB-Neural2-B" {
		t.Fatalf("unexpected voices: %#v", voices)
	}
	if voices[0].SsmlGender != "MALE" {
		t.Fatalf("unexpected gender: %q", voices[0].SsmlGender)
	}
	if len(voices[0].LanguageCodes) != 1 || voices[0].LanguageCodes[0] != "en-GB" {
		t.Fatalf("unexpected language codes: %#v", voices[0].LanguageCodes)
	}
}

func TestTTSClientListVoicesMapsWireVoice(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		assertAPIKeyHeader(t, r)
		w.Header().Set("Content-Type", "application/json")
		// The service's own JSON shape (lower-case gender, extra fields) must
		// be decoded into gcpVoice and mapped onto the shared Voice type.
		fmt.Fprint(w, `{"voices":[{"languageCodes":["en-US","en-GB"],"name":"en-US-Neural2-F","ssmlGender":" female ","pitch":0}]}`)
	}))
	defer srv.Close()

	c := NewGCPClient("k", srv.Client())
	c.baseURL = srv.URL

	voices, err := c.ListVoices(context.Background(), "")
	if err != nil {
		t.Fatalf("ListVoices returned error: %v", err)
	}
	if len(voices) != 1 {
		t.Fatalf("expected 1 voice, got %#v", voices)
	}
	if voices[0].Name != "en-US-Neural2-F" || voices[0].SsmlGender != "FEMALE" {
		t.Fatalf("unexpected mapped voice: %#v", voices[0])
	}
	if len(voices[0].LanguageCodes) != 2 || voices[0].LanguageCodes[0] != "en-US" || voices[0].LanguageCodes[1] != "en-GB" {
		t.Fatalf("unexpected language codes: %#v", voices[0].LanguageCodes)
	}
}

func TestTTSClientListVoicesOmitsLanguageCodeWhenEmpty(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		assertAPIKeyHeader(t, r)
		if got := r.URL.Query().Get("languageCode"); got != "" {
			t.Fatalf("expected no languageCode query, got %q", got)
		}
		fmt.Fprint(w, `{"voices":[]}`)
	}))
	defer srv.Close()

	c := NewGCPClient("k", srv.Client())
	c.baseURL = srv.URL

	_, err := c.ListVoices(context.Background(), "")
	if err != nil {
		t.Fatalf("ListVoices returned error: %v", err)
	}
}

func TestTTSClientListVoicesInvalidJSON(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		assertAPIKeyHeader(t, r)
		w.Header().Set("Content-Type", "application/json")
		fmt.Fprint(w, `{invalid-json`)
	}))
	defer srv.Close()

	c := NewGCPClient("k", srv.Client())
	c.baseURL = srv.URL

	_, err := c.ListVoices(context.Background(), "en-US")
	if err == nil || !strings.Contains(err.Error(), "unmarshal response") {
		t.Fatalf("expected unmarshal error, got: %v", err)
	}
}

func TestTTSClientCheckCredentialsSuccess(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != apiPathVoices {
			t.Fatalf("unexpected path: %s", r.URL.Path)
		}
		assertAPIKeyHeader(t, r)
		// An empty voice list still proves the key was accepted.
		fmt.Fprint(w, `{"voices":[]}`)
	}))
	defer srv.Close()

	c := NewGCPClient("k", srv.Client())
	c.baseURL = srv.URL

	if err := c.CheckCredentials(context.Background()); err != nil {
		t.Fatalf("CheckCredentials returned error: %v", err)
	}
}

func TestTTSClientCheckCredentialsErrorStatus(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		assertAPIKeyHeader(t, r)
		http.Error(w, "unauthorized", http.StatusUnauthorized)
	}))
	defer srv.Close()

	c := NewGCPClient("k", srv.Client())
	c.baseURL = srv.URL

	err := c.CheckCredentials(context.Background())
	want := "tts request failed with status 401"
	if err == nil || err.Error() != want {
		t.Fatalf("expected %q, got: %v", want, err)
	}
}

func TestTTSClientBuildRequestURLInvalidBaseURL(t *testing.T) {
	c := NewGCPClient("k", nil)
	c.baseURL = "://invalid-base-url"

	_, err := c.buildRequestURL(apiPathVoices, nil)
	if err == nil {
		t.Fatal("expected invalid base URL error")
	}
}

func TestTTSClientBuildRequestURLEncodesQueryParams(t *testing.T) {
	c := NewGCPClient("k", nil)
	c.baseURL = "https://example.com"

	extra := url.Values{}
	extra.Set("languageCode", "en US/TH")

	rawURL, err := c.buildRequestURL(apiPathVoices, extra)
	if err != nil {
		t.Fatalf("buildRequestURL returned error: %v", err)
	}
	if strings.Contains(rawURL, " ") {
		t.Fatalf("URL must not contain raw spaces: %q", rawURL)
	}

	parsed, err := url.Parse(rawURL)
	if err != nil {
		t.Fatalf("failed to parse URL: %v", err)
	}
	if got := parsed.Query().Get("languageCode"); got != "en US/TH" {
		t.Fatalf("unexpected languageCode param: %q", got)
	}
}

func TestTTSClientSynthesizeHTTPCallError(t *testing.T) {
	const apiKey = "tts-sentinel-api-key-12345"
	c := NewGCPClient(apiKey, &http.Client{
		Transport: roundTripFunc(func(req *http.Request) (*http.Response, error) {
			if got := req.Header.Get("X-Goog-Api-Key"); got != apiKey {
				t.Fatalf("unexpected api key header: %q", got)
			}
			return nil, errors.New("network down")
		}),
	})
	c.baseURL = "https://example.com"

	_, err := c.Synthesize(context.Background(), SynthRequest{Text: "hello", LanguageCode: "en-US", VoiceName: "en-US-Neural2-F"})
	if err == nil || !strings.Contains(err.Error(), "http call") {
		t.Fatalf("expected http call error, got: %v", err)
	}
	if strings.Contains(err.Error(), apiKey) {
		t.Fatalf("api key leaked into transport error: %v", err)
	}
}

func TestTTSClientSynthesizeReadResponseError(t *testing.T) {
	c := NewGCPClient("k", &http.Client{
		Transport: roundTripFunc(func(req *http.Request) (*http.Response, error) {
			assertAPIKeyHeader(t, req)
			return &http.Response{
				StatusCode: http.StatusOK,
				Body:       io.NopCloser(errReader{}),
				Header:     make(http.Header),
			}, nil
		}),
	})
	c.baseURL = "https://example.com"

	_, err := c.Synthesize(context.Background(), SynthRequest{Text: "hello", LanguageCode: "en-US", VoiceName: "en-US-Neural2-F"})
	if err == nil || !strings.Contains(err.Error(), "read response") {
		t.Fatalf("expected read response error, got: %v", err)
	}
}

func TestTTSClientListVoicesErrorStatus(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		assertAPIKeyHeader(t, r)
		http.Error(w, "unauthorized", http.StatusUnauthorized)
	}))
	defer srv.Close()

	c := NewGCPClient("k", srv.Client())
	c.baseURL = srv.URL

	_, err := c.ListVoices(context.Background(), "en-US")
	want := "tts request failed with status 401"
	if err == nil || err.Error() != want {
		t.Fatalf("expected %q, got: %v", want, err)
	}
}

func TestTTSClientListVoicesErrorStatusTopLevelMessage(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		assertAPIKeyHeader(t, r)
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusTooManyRequests)
		fmt.Fprint(w, `{"message":"quota exceeded"}`)
	}))
	defer srv.Close()

	c := NewGCPClient("k", srv.Client())
	c.baseURL = srv.URL

	_, err := c.ListVoices(context.Background(), "en-US")
	want := "tts request failed with status 429: quota exceeded"
	if err == nil || err.Error() != want {
		t.Fatalf("expected %q, got: %v", want, err)
	}
}

func TestTTSClientListVoicesErrorStatusStringError(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		assertAPIKeyHeader(t, r)
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusUnauthorized)
		fmt.Fprint(w, `{"error":"unauthorized"}`)
	}))
	defer srv.Close()

	c := NewGCPClient("k", srv.Client())
	c.baseURL = srv.URL

	_, err := c.ListVoices(context.Background(), "en-US")
	want := "tts request failed with status 401: unauthorized"
	if err == nil || err.Error() != want {
		t.Fatalf("expected %q, got: %v", want, err)
	}
}

func TestTTSClientSynthesizeErrorStatusDoesNotLeakResponseBody(t *testing.T) {
	const secret = "tts-sentinel-secret-98765"

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		assertAPIKeyHeader(t, r)
		w.WriteHeader(http.StatusForbidden)
		fmt.Fprint(w, secret)
	}))
	defer srv.Close()

	c := NewGCPClient("k", srv.Client())
	c.baseURL = srv.URL

	_, err := c.Synthesize(context.Background(), SynthRequest{Text: "hello", LanguageCode: "en-US", VoiceName: "en-US-Neural2-F"})
	if err == nil {
		t.Fatal("expected status error")
	}
	if strings.Contains(err.Error(), secret) {
		t.Fatalf("response body leaked into error: %v", err)
	}
	if err.Error() != "tts request failed with status 403" {
		t.Fatalf("expected status-only fallback, got: %v", err)
	}
}

func assertAPIKeyHeader(t *testing.T, r *http.Request) {
	t.Helper()
	if got := r.Header.Get("X-Goog-Api-Key"); got != "k" {
		t.Fatalf("unexpected api key header: %q", got)
	}
}

type roundTripFunc func(*http.Request) (*http.Response, error)

func (f roundTripFunc) RoundTrip(req *http.Request) (*http.Response, error) {
	return f(req)
}

type errReader struct{}

func (errReader) Read(p []byte) (int, error) {
	return 0, errors.New("read failed")
}
