package tts

import "context"

// Provider is the capability every text-to-speech backend exposes to the app.
type Provider interface {
	Name() string
	Synthesize(ctx context.Context, req SynthRequest) ([]byte, error)
	ListVoices(ctx context.Context, langCode string) ([]Voice, error)
	// CheckCredentials verifies the stored credentials with a real
	// authenticated API call. ListVoices is not a substitute: it may be a
	// static table (alibaba) that succeeds for any credentials.
	CheckCredentials(ctx context.Context) error
}

// AudioEncodingMP3 is the only output encoding ttscli requests from providers.
const AudioEncodingMP3 = "MP3"

// Voice describes one synthesizer voice as reported by a provider.
type Voice struct {
	LanguageCodes []string `json:"languageCodes"`
	Name          string   `json:"name"`
	SsmlGender    string   `json:"ssmlGender"`
}

// SynthRequest is the text and voice selection to synthesize. Every provider
// returns MP3 audio; there is no encoding to choose.
type SynthRequest struct {
	Text         string
	LanguageCode string
	VoiceName    string
}
