package ai

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"mime/multipart"
	"net/http"
	"path/filepath"
	"strings"
	"time"

	aimodel "hh_nas/internal/ai/model"
	"hh_nas/internal/config"
	"hh_nas/internal/model"
)

// TranscriptionProvider handles audio/video transcription via OpenAI Whisper API.
// If no API key is configured, it returns a "not configured" result.
type TranscriptionProvider struct {
	apiKey   string
	baseURL  string
	model    string
	client   *http.Client
}

func NewTranscriptionProvider(cfg *config.Config) *TranscriptionProvider {
	model := cfg.WhisperModel
	if model == "" {
		model = "whisper-1"
	}
	baseURL := cfg.OpenAIAPIBase
	if baseURL == "" {
		baseURL = "https://api.openai.com/v1"
	}
	return &TranscriptionProvider{
		apiKey:   cfg.OpenAIAPIKey,
		baseURL:  baseURL,
		model:    model,
		client: &http.Client{
			Timeout: 300 * time.Second, // Whisper can be slow for long audio
		},
	}
}

func (p *TranscriptionProvider) Type() AnalysisType {
	return AnalysisTypeTranscription
}

func (p *TranscriptionProvider) Supports(mimeType string) bool {
	return strings.HasPrefix(mimeType, "audio/") || strings.HasPrefix(mimeType, "video/")
}

type transcriptionResponse struct {
	ID         string `json:"id"`
	Text       string `json:"text"`
	Language   string `json:"language"`
	Duration   float64 `json:"duration"`
	Words      []struct {
		Word       string  `json:"word"`
		Start      float64 `json:"start"`
		End        float64 `json:"end"`
	} `json:"words,omitempty"`
}

func (p *TranscriptionProvider) Analyze(ctx context.Context, file *model.FileObject, reader io.Reader) (*aimodel.AIAnalysisResult, error) {
	if p.apiKey == "" {
		return p.unconfiguredResult()
	}

	// Read file content (limit to 50MB for Whisper)
	limitReader := io.LimitReader(reader, 50*1024*1024)
	data, err := io.ReadAll(limitReader)
	if err != nil {
		return nil, fmt.Errorf("read file content: %w", err)
	}

	return p.transcribe(ctx, file, data)
}

// unconfiguredResult returns a placeholder result when no API key is set
func (p *TranscriptionProvider) unconfiguredResult() (*aimodel.AIAnalysisResult, error) {
	return &aimodel.AIAnalysisResult{
		Tags: aimodel.JSONBTagList{
			{Key: "status", Value: "not_configured", Confidence: 1.0},
		},
		Summary: "Transcription not configured: no OpenAI API key provided",
		Metadata: aimodel.JSONBMap{
			"provider": "transcription",
			"error":   "set OPENAI_API_KEY to enable transcription",
		},
	}, nil
}

// transcribe sends audio to OpenAI Whisper API
func (p *TranscriptionProvider) transcribe(ctx context.Context, file *model.FileObject, audioData []byte) (*aimodel.AIAnalysisResult, error) {
	// Determine the MIME type for the multipart form
	ext := strings.ToLower(filepath.Ext(file.ObjectName))
	mimeType := file.MimeType
	if mimeType == "" {
		mimeType = mimeByExt(ext)
	}

	// Build multipart form: file + parameters
	body := &bytes.Buffer{}
	writer := multipart.NewWriter(body)

	// Write the file field
	part, err := writer.CreateFormFile("file", file.OriginalName)
	if err != nil {
		return nil, fmt.Errorf("create form file: %w", err)
	}
	if _, err := part.Write(audioData); err != nil {
		return nil, fmt.Errorf("write audio data: %w", err)
	}

	// Add model parameter
	_ = writer.WriteField("model", p.model)

	// Add response format
	_ = writer.WriteField("response_format", "verbose_json")

	// Add timestamp_granularity
	_ = writer.WriteField("timestamp_granularities[]", "word")

	if err := writer.Close(); err != nil {
		return nil, fmt.Errorf("close writer: %w", err)
	}

	url := p.baseURL + "/audio/transcriptions"
	req, err := http.NewRequestWithContext(ctx, "POST", url, body)
	if err != nil {
		return nil, fmt.Errorf("create request: %w", err)
	}
	req.Header.Set("Authorization", "Bearer "+p.apiKey)
	req.Header.Set("Content-Type", writer.FormDataContentType())

	resp, err := p.client.Do(req)
	if err != nil {
		return nil, fmt.Errorf("whisper API call: %w", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		respBody, _ := io.ReadAll(io.LimitReader(resp.Body, 1024))
		return nil, fmt.Errorf("whisper API error %d: %s", resp.StatusCode, string(respBody))
	}

	var tr transcriptionResponse
	if err := json.NewDecoder(resp.Body).Decode(&tr); err != nil {
		return nil, fmt.Errorf("decode response: %w", err)
	}

	// Build tags from transcription result
	tags := make([]aimodel.Tag, 0, 5)
	tags = append(tags, aimodel.Tag{Key: "language", Value: tr.Language, Confidence: 0.95})
	tags = append(tags, aimodel.Tag{Key: "has_transcript", Value: boolToString(len(tr.Text) > 0), Confidence: 0.99})
	tags = append(tags, aimodel.Tag{Key: "word_count", Value: fmt.Sprintf("%d", len(strings.Fields(tr.Text))), Confidence: 0.9})
	if tr.Duration > 0 {
		tags = append(tags, aimodel.Tag{Key: "duration_seconds", Value: fmt.Sprintf("%.1f", tr.Duration), Confidence: 0.95})
		tags = append(tags, aimodel.Tag{Key: "has_timestamps", Value: "true", Confidence: 0.95})
	}
	tags = append(tags, aimodel.Tag{Key: "format", Value: mediaFormat(file.MimeType), Confidence: 0.95})

	// Build summary
	summary := buildTranscriptSummary(tr.Text, tr.Language, tr.Duration)

	return &aimodel.AIAnalysisResult{
		Tags:          aimodel.JSONBTagList(tags),
		ExtractedText: tr.Text,
		Summary:       summary,
		Metadata: aimodel.JSONBMap{
			"provider":    "transcription",
			"model":      p.model,
			"language":   tr.Language,
			"duration":   tr.Duration,
			"word_count": len(strings.Fields(tr.Text)),
			"file_size":  len(audioData),
		},
	}, nil
}

func buildTranscriptSummary(text, language string, duration float64) string {
	words := strings.Fields(text)
	wordCount := len(words)
	preview := text
	if len(preview) > 100 {
		preview = preview[:100] + "..."
	}
	return fmt.Sprintf("[%s] %d words, %.1fs: %s", language, wordCount, duration, preview)
}

func mediaFormat(mimeType string) string {
	switch mimeType {
	case "audio/mpeg", "audio/mp3":
		return "mp3"
	case "audio/wav", "audio/wave":
		return "wav"
	case "audio/flac":
		return "flac"
	case "audio/aac":
		return "aac"
	case "audio/ogg":
		return "ogg"
	case "audio/m4a":
		return "m4a"
	case "video/mp4":
		return "mp4"
	case "video/x-msvideo":
		return "avi"
	case "video/webm":
		return "webm"
	default:
		return "unknown"
	}
}

func mimeByExt(ext string) string {
	switch ext {
	case ".mp3":
		return "audio/mpeg"
	case ".wav":
		return "audio/wav"
	case ".flac":
		return "audio/flac"
	case ".aac":
		return "audio/aac"
	case ".ogg":
		return "audio/ogg"
	case ".m4a":
		return "audio/m4a"
	case ".mp4":
		return "video/mp4"
	case ".avi":
		return "video/x-msvideo"
	case ".mkv":
		return "video/x-matroska"
	case ".mov":
		return "video/quicktime"
	case ".webm":
		return "video/webm"
	default:
		return "application/octet-stream"
	}
}
