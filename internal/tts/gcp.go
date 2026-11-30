package tts

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"net/http"
	"net/url"
	"strings"
)

const (
	googleTTSBaseURL  = "https://texttospeech.googleapis.com"
	apiPathSynthesize = "/v1/text:synthesize"
	apiPathVoices     = "/v1/voices"
)

var gcpSpec = Spec{
	Name:        "gcp",
	DisplayName: "Google Cloud Text-to-Speech",
	Credentials: []CredentialField{
		{
			Key:    "apiKey",
			Label:  "API Key",
			Prompt: "Enter your Google Cloud API key: ",
			Help:   "Create one in Google Cloud Console under APIs & Services > Credentials and restrict it to the Cloud Text-to-Speech API",
			Secret: true,
		},
	},
	DefaultLang:  "en-US",
	DefaultVoice: "en-US-Neural2-F",
	Default:      true,
	New: func(creds map[string]string, httpClient *http.Client) (Provider, error) {
		return NewGCPClient(creds["apiKey"], httpClient), nil
	},
}

// GCPClient talks to the Google Cloud Text-to-Speech REST API with an API key
// (X-Goog-Api-Key header).
type GCPClient struct {
	baseURL    string
	apiKey     string
	httpClient *http.Client
}

type gcpSynthesizeRequest struct {
	Input struct {
		Text string `json:"text"`
	} `json:"input"`
	Voice struct {
		LanguageCode string `json:"languageCode"`
		Name         string `json:"name,omitempty"`
		SsmlGender   string `json:"ssmlGender,omitempty"`
	} `json:"voice"`
	AudioConfig struct {
		AudioEncoding string  `json:"audioEncoding"`
		SpeakingRate  float64 `json:"speakingRate,omitempty"`
		Pitch         float64 `json:"pitch,omitempty"`
	} `json:"audioConfig"`
}

type gcpSynthesizeResponse struct {
	AudioContent string `json:"audioContent"`
}

// gcpVoice is one entry of the voices response, in the service's own JSON
// shape. Only the fields the app needs are decoded; the service returns more.
type gcpVoice struct {
	LanguageCodes []string `json:"languageCodes"`
	Name          string   `json:"name"`
	SsmlGender    string   `json:"ssmlGender"`
}

type gcpListVoicesResponse struct {
	Voices []gcpVoice `json:"voices"`
}

// NewGCPClient returns a Google Cloud Text-to-Speech provider authenticated with an API key.
// A nil httpClient selects a default client with a 30 second timeout.
func NewGCPClient(apiKey string, httpClient *http.Client) *GCPClient {
	return &GCPClient{
		baseURL:    googleTTSBaseURL,
		apiKey:     apiKey,
		httpClient: defaultClient(httpClient),
	}
}

// Name returns the provider's registry name.
func (c *GCPClient) Name() string {
	return "gcp"
}

// Synthesize implements Provider and returns MP3 audio for req.
func (c *GCPClient) Synthesize(ctx context.Context, req SynthRequest) ([]byte, error) {
	var reqBody gcpSynthesizeRequest
	reqBody.Input.Text = req.Text
	reqBody.Voice.LanguageCode = req.LanguageCode
	reqBody.Voice.Name = req.VoiceName
	reqBody.AudioConfig.AudioEncoding = AudioEncodingMP3

	payload, err := json.Marshal(reqBody)
	if err != nil {
		return nil, fmt.Errorf("marshal request: %w", err)
	}

	reqURL, err := c.buildRequestURL(apiPathSynthesize, url.Values{})
	if err != nil {
		return nil, fmt.Errorf("build request url: %w", err)
	}

	httpReq, err := http.NewRequestWithContext(ctx, http.MethodPost, reqURL, bytes.NewReader(payload))
	if err != nil {
		return nil, fmt.Errorf("create request: %w", err)
	}
	httpReq.Header.Set("Content-Type", "application/json")

	body, err := c.do(httpReq)
	if err != nil {
		return nil, err
	}

	var parsed gcpSynthesizeResponse
	if err := json.Unmarshal(body, &parsed); err != nil {
		return nil, fmt.Errorf("unmarshal response: %w", err)
	}
	if parsed.AudioContent == "" {
		return nil, fmt.Errorf("empty audioContent in response")
	}

	audioBytes, err := base64.StdEncoding.DecodeString(parsed.AudioContent)
	if err != nil {
		return nil, fmt.Errorf("decode audioContent: %w", err)
	}
	return audioBytes, nil
}

// ListVoices implements Provider and returns the voices for langCode, or every
// voice when langCode is empty.
func (c *GCPClient) ListVoices(ctx context.Context, langCode string) ([]Voice, error) {
	extraParams := url.Values{}
	if langCode != "" {
		extraParams.Set("languageCode", langCode)
	}

	reqURL, err := c.buildRequestURL(apiPathVoices, extraParams)
	if err != nil {
		return nil, fmt.Errorf("build request url: %w", err)
	}

	req, err := http.NewRequestWithContext(ctx, http.MethodGet, reqURL, nil)
	if err != nil {
		return nil, fmt.Errorf("create request: %w", err)
	}

	body, err := c.do(req)
	if err != nil {
		return nil, err
	}

	var parsed gcpListVoicesResponse
	if err := json.Unmarshal(body, &parsed); err != nil {
		return nil, fmt.Errorf("unmarshal response: %w", err)
	}

	voices := make([]Voice, 0, len(parsed.Voices))
	for _, v := range parsed.Voices {
		voices = append(voices, mapGCPVoice(v))
	}
	return voices, nil
}

// mapGCPVoice converts one wire voice into the shared Voice type, normalizing
// the gender to upper case like the other providers do.
func mapGCPVoice(v gcpVoice) Voice {
	return Voice{
		Name:          v.Name,
		LanguageCodes: v.LanguageCodes,
		SsmlGender:    strings.ToUpper(strings.TrimSpace(v.SsmlGender)),
	}
}

// CheckCredentials verifies the API key with a real voices request.
func (c *GCPClient) CheckCredentials(ctx context.Context) error {
	_, err := c.ListVoices(ctx, "")
	return err
}

func (c *GCPClient) buildRequestURL(path string, extraParams url.Values) (string, error) {
	return joinURL(c.baseURL, path, extraParams.Encode())
}

func (c *GCPClient) do(req *http.Request) ([]byte, error) {
	req.Header.Set("X-Goog-Api-Key", c.apiKey)
	body, _, status, err := doRequest(c.httpClient, req)
	if err != nil {
		return nil, err
	}
	if status < 200 || status > 299 {
		return nil, formatAPIError(status, body)
	}
	return body, nil
}

func formatAPIError(statusCode int, body []byte) error {
	message := extractAPIErrorMessage(body)
	if message == "" {
		return fmt.Errorf("tts request failed with status %d", statusCode)
	}
	return fmt.Errorf("tts request failed with status %d: %s", statusCode, message)
}

func extractAPIErrorMessage(body []byte) string {
	var parsed struct {
		Error   json.RawMessage `json:"error"`
		Message string          `json:"message"`
	}
	if err := json.Unmarshal(body, &parsed); err != nil {
		return ""
	}

	if message := extractNestedErrorMessage(parsed.Error); message != "" {
		return message
	}
	for _, candidate := range []string{
		parsed.Message,
		stringValue(parsed.Error),
	} {
		if message := strings.TrimSpace(candidate); message != "" {
			return message
		}
	}
	return ""
}

func extractNestedErrorMessage(raw json.RawMessage) string {
	var nested struct {
		Message string `json:"message"`
	}
	if err := json.Unmarshal(raw, &nested); err != nil {
		return ""
	}
	return strings.TrimSpace(nested.Message)
}

func stringValue(raw json.RawMessage) string {
	var value string
	if err := json.Unmarshal(raw, &value); err != nil {
		return ""
	}
	return strings.TrimSpace(value)
}
