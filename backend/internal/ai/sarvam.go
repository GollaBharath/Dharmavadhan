package ai

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"log/slog"
	"mime/multipart"
	"net/http"
	"strings"
	"time"
)

const sarvamBaseURL = "https://api.sarvam.ai"

// SarvamClient wraps all Sarvam AI API endpoints.
type SarvamClient struct {
	apiKey     string
	httpClient *http.Client
}

// NewSarvamClient creates a Sarvam AI client.
func NewSarvamClient(apiKey string) *SarvamClient {
	return &SarvamClient{
		apiKey: apiKey,
		httpClient: &http.Client{
			Timeout: 60 * time.Second,
		},
	}
}

// sarvamPost is a generic helper for Sarvam API calls.
func (s *SarvamClient) sarvamPost(ctx context.Context, endpoint string, reqBody interface{}) ([]byte, error) {
	body, err := json.Marshal(reqBody)
	if err != nil {
		return nil, fmt.Errorf("sarvam %s: marshal: %w", endpoint, err)
	}

	req, err := http.NewRequestWithContext(ctx, http.MethodPost,
		sarvamBaseURL+endpoint, bytes.NewReader(body))
	if err != nil {
		return nil, fmt.Errorf("sarvam %s: create request: %w", endpoint, err)
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("api-subscription-key", s.apiKey)

	resp, err := s.httpClient.Do(req)
	if err != nil {
		return nil, fmt.Errorf("sarvam %s: http: %w", endpoint, err)
	}
	defer resp.Body.Close()

	respBytes, err := io.ReadAll(resp.Body)
	if err != nil {
		return nil, fmt.Errorf("sarvam %s: read response: %w", endpoint, err)
	}

	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("sarvam %s returned %d: %s", endpoint, resp.StatusCode, string(respBytes))
	}

	return respBytes, nil
}

// ---------------------------------------------------------------------------
// Translate
// ---------------------------------------------------------------------------

// TranslateRequest matches Sarvam /translate API.
type TranslateRequest struct {
	Input         string `json:"input"`
	SourceLang    string `json:"source_language_code"`
	TargetLang    string `json:"target_language_code"`
	Mode          string `json:"mode"`
	EnableCodeMix bool   `json:"enable_preprocessing"`
}

type TranslateResponse struct {
	TranslatedText string `json:"translated_text"`
}

// Translate converts text between languages using Sarvam Translate API.
// sourceLang and targetLang use BCP-47 codes: "en-IN", "hi-IN", "te-IN", etc.
func (s *SarvamClient) Translate(ctx context.Context, text, sourceLang, targetLang string) (string, error) {
	if s.apiKey == "" {
		slog.Warn("Sarvam API key not set — returning input text unchanged")
		return text, nil
	}
	// If same language, skip API call
	if sourceLang == targetLang {
		return text, nil
	}

	reqBody := TranslateRequest{
		Input:      text,
		SourceLang: sourceLang,
		TargetLang: targetLang,
		Mode:       "formal",
	}

	respBytes, err := s.sarvamPost(ctx, "/translate", reqBody)
	if err != nil {
		return text, fmt.Errorf("translate: %w", err)
	}

	var result TranslateResponse
	if err := json.Unmarshal(respBytes, &result); err != nil {
		return text, fmt.Errorf("translate: unmarshal: %w", err)
	}

	slog.Debug("Translated", "from", sourceLang, "to", targetLang, "len", len(result.TranslatedText))
	return result.TranslatedText, nil
}

// ---------------------------------------------------------------------------
// LLM Completion
// ---------------------------------------------------------------------------

type LLMMessage struct {
	Role    string `json:"role"` // "system", "user", "assistant"
	Content string `json:"content"`
}

type LLMRequest struct {
	Model       string       `json:"model"`
	Messages    []LLMMessage `json:"messages"`
	MaxTokens   int          `json:"max_tokens"`
	Temperature float64      `json:"temperature"`
}

type LLMResponse struct {
	Choices []struct {
		Message struct {
			Content string `json:"content"`
		} `json:"message"`
	} `json:"choices"`
}

// Complete sends a chat completion request to Sarvam chat completions API.
func (s *SarvamClient) Complete(ctx context.Context, messages []LLMMessage) (string, error) {
	if s.apiKey == "" {
		return "", fmt.Errorf("sarvam API key not configured")
	}

	reqBody := LLMRequest{
		Model:       "sarvam-m",
		Messages:    messages,
		MaxTokens:   512,
		Temperature: 0.7,
	}

	respBytes, err := s.sarvamPost(ctx, "/v1/chat/completions", reqBody)
	if err != nil {
		return "", fmt.Errorf("llm complete: %w", err)
	}

	var result LLMResponse
	if err := json.Unmarshal(respBytes, &result); err != nil {
		return "", fmt.Errorf("llm complete: unmarshal: %w", err)
	}

	if len(result.Choices) == 0 {
		return "", fmt.Errorf("llm complete: no choices in response")
	}

	return result.Choices[0].Message.Content, nil
}

// ---------------------------------------------------------------------------
// TTS — Bulbul v2
// ---------------------------------------------------------------------------

type TTSRequest struct {
	Inputs              []string `json:"inputs"`
	TargetLang          string   `json:"target_language_code"`
	Speaker             string   `json:"speaker"`
	Pitch               float64  `json:"pitch"`
	Pace                float64  `json:"pace"`
	Loudness            float64  `json:"loudness"`
	SpeechSampleRate    int      `json:"speech_sample_rate"`
	EnablePreprocessing bool     `json:"enable_preprocessing"`
	Model               string   `json:"model"`
}

type TTSResponse struct {
	Audios []string `json:"audios"` // base64-encoded WAV
}

// TTS converts text to speech using Sarvam Bulbul v2.
// Returns base64-encoded audio bytes.
func (s *SarvamClient) TTS(ctx context.Context, text, langCode string) (string, error) {
	if s.apiKey == "" {
		slog.Warn("Sarvam API key not set — TTS skipped")
		return "", nil
	}

	// Truncate to 500 chars (Sarvam TTS limit per segment)
	if len(text) > 500 {
		text = text[:500]
	}

	reqBody := TTSRequest{
		Inputs:              []string{text},
		TargetLang:          langCode,
		Speaker:             "anushka",
		Pitch:               0,
		Pace:                1.0,
		Loudness:            1.5,
		SpeechSampleRate:    22050,
		EnablePreprocessing: true,
		Model:               "bulbul:v2",
	}

	respBytes, err := s.sarvamPost(ctx, "/text-to-speech", reqBody)
	if err != nil {
		return "", fmt.Errorf("tts: %w", err)
	}

	var result TTSResponse
	if err := json.Unmarshal(respBytes, &result); err != nil {
		return "", fmt.Errorf("tts: unmarshal: %w", err)
	}

	if len(result.Audios) == 0 {
		return "", fmt.Errorf("tts: no audio in response")
	}

	return result.Audios[0], nil // base64 WAV
}

// ---------------------------------------------------------------------------
// Language Detection
// ---------------------------------------------------------------------------

type LangIDRequest struct {
	Input []string `json:"input"`
}

type LangIDResponse struct {
	LanguageCode string `json:"language_code"`
}

// DetectLanguage detects the language of input text.
// Returns BCP-47 language code e.g. "hi-IN", "te-IN", "en-IN".
func (s *SarvamClient) DetectLanguage(ctx context.Context, text string) (string, error) {
	if s.apiKey == "" {
		return "en-IN", nil // Default to English in dev
	}

	reqBody := LangIDRequest{Input: []string{text}}
	respBytes, err := s.sarvamPost(ctx, "/text-lid", reqBody)
	if err != nil {
		return "en-IN", fmt.Errorf("lang detect: %w", err)
	}

	var result LangIDResponse
	if err := json.Unmarshal(respBytes, &result); err != nil {
		return "en-IN", fmt.Errorf("lang detect: unmarshal: %w", err)
	}

	return result.LanguageCode, nil
}

// ---------------------------------------------------------------------------
// STT — Speech to Text (Saaras)
// ---------------------------------------------------------------------------

type STTResponse struct {
	Transcript string `json:"transcript"`
	Text       string `json:"text"`
	Utterance  string `json:"utterance"`
	Data       struct {
		Transcript string `json:"transcript"`
		Text       string `json:"text"`
	} `json:"data"`
	Results []struct {
		Transcript string `json:"transcript"`
		Text       string `json:"text"`
	} `json:"results"`
	LanguageCode string `json:"language_code"`
}

// STT transcribes an audio file (WAV, MP3, MP4/M4A usually work with Sarvam).
func (s *SarvamClient) STT(ctx context.Context, audioBytes []byte, filename, langCode string) (string, error) {
	if s.apiKey == "" {
		return "", fmt.Errorf("sarvam API key not configured")
	}

	body := &bytes.Buffer{}
	writer := multipart.NewWriter(body)

	// Add file field
	part, err := writer.CreateFormFile("file", filename)
	if err != nil {
		return "", fmt.Errorf("stt: create form file: %w", err)
	}
	if _, err := io.Copy(part, bytes.NewReader(audioBytes)); err != nil {
		return "", fmt.Errorf("stt: copy file data: %w", err)
	}

	// Add model field.
	_ = writer.WriteField("model", "saaras:v3")
	// "auto" language detection is supported by Saaras.
	_ = writer.WriteField("language_code", normalizeSTTLanguageCode(langCode))

	if err := writer.Close(); err != nil {
		return "", fmt.Errorf("stt: writer close: %w", err)
	}

	req, err := http.NewRequestWithContext(ctx, http.MethodPost,
		sarvamBaseURL+"/speech-to-text", body)
	if err != nil {
		return "", fmt.Errorf("stt: create request: %w", err)
	}

	req.Header.Set("Content-Type", writer.FormDataContentType())
	req.Header.Set("api-subscription-key", s.apiKey)

	resp, err := s.httpClient.Do(req)
	if err != nil {
		return "", fmt.Errorf("stt: http do: %w", err)
	}
	defer resp.Body.Close()

	respBytes, err := io.ReadAll(resp.Body)
	if err != nil {
		return "", fmt.Errorf("stt: read resp: %w", err)
	}

	if resp.StatusCode != http.StatusOK {
		return "", fmt.Errorf("stt returned %d: %s", resp.StatusCode, string(respBytes))
	}

	var result STTResponse
	if err := json.Unmarshal(respBytes, &result); err != nil {
		return "", fmt.Errorf("stt: unmarshal: %w", err)
	}

	transcript := firstNonEmpty(
		result.Transcript,
		result.Text,
		result.Utterance,
		result.Data.Transcript,
		result.Data.Text,
		firstResultText(result.Results),
	)
	if transcript == "" {
		preview := string(respBytes)
		if len(preview) > 320 {
			preview = preview[:320] + "..."
		}
		return "", fmt.Errorf("stt: empty transcript in response: %s", preview)
	}

	slog.Debug("STT complete", "transcript_len", len(transcript))
	return transcript, nil
}

func firstResultText(results []struct {
	Transcript string `json:"transcript"`
	Text       string `json:"text"`
}) string {
	if len(results) == 0 {
		return ""
	}
	for _, r := range results {
		value := firstNonEmpty(r.Transcript, r.Text)
		if value != "" {
			return value
		}
	}
	return ""
}

func firstNonEmpty(values ...string) string {
	for _, v := range values {
		trimmed := strings.TrimSpace(v)
		if trimmed != "" {
			return trimmed
		}
	}
	return ""
}

func normalizeSTTLanguageCode(langCode string) string {
	switch langCode {
	case "hi-IN", "te-IN", "ta-IN", "kn-IN", "ml-IN", "bn-IN", "mr-IN", "gu-IN", "pa-IN", "od-IN", "en-IN", "auto":
		return langCode
	case "hi":
		return "hi-IN"
	case "te":
		return "te-IN"
	case "ta":
		return "ta-IN"
	case "kn":
		return "kn-IN"
	case "ml":
		return "ml-IN"
	case "bn":
		return "bn-IN"
	case "mr":
		return "mr-IN"
	case "gu":
		return "gu-IN"
	case "pa":
		return "pa-IN"
	case "or", "od":
		return "od-IN"
	case "en":
		return "en-IN"
	default:
		return "auto"
	}
}
