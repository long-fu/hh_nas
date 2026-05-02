package ai

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strings"
	"time"

	aimodel "hh_nas/internal/ai/model"
	"hh_nas/internal/config"
	"hh_nas/internal/model"
)

// VisionProvider handles image and video frame analysis via OpenAI Vision API.
// If no API key is configured, it returns a "not configured" result.
type VisionProvider struct {
	apiKey  string
	baseURL string
	client  *http.Client
}

func NewVisionProvider(cfg *config.Config) *VisionProvider {
	return &VisionProvider{
		apiKey:  cfg.OpenAIAPIKey,
		baseURL: cfg.OpenAIAPIBase,
		client: &http.Client{
			Timeout: 60 * time.Second,
		},
	}
}

func (p *VisionProvider) Type() AnalysisType {
	return AnalysisTypeImage
}

func (p *VisionProvider) Supports(mimeType string) bool {
	return strings.HasPrefix(mimeType, "image/") || strings.HasPrefix(mimeType, "video/")
}

// openAIVisionResponse represents the OpenAI chat completions response
type openAIVisionResponse struct {
	ID      string `json:"id"`
	Choices []struct {
		Message struct {
			Role    string `json:"role"`
			Content string `json:"content"`
		} `json:"message"`
	} `json:"choices"`
	Usage struct {
		PromptTokens     int `json:"prompt_tokens"`
		CompletionTokens int `json:"completion_tokens"`
		TotalTokens      int `json:"total_tokens"`
	} `json:"usage"`
}

func (p *VisionProvider) Analyze(ctx context.Context, file *model.FileObject, reader io.Reader) (*aimodel.AIAnalysisResult, error) {
	// If no API key, return a placeholder result
	if p.apiKey == "" {
		return p.unconfiguredResult()
	}

	// Read file content (limit to 10MB for Vision API)
	limitReader := io.LimitReader(reader, 10*1024*1024)
	data, err := io.ReadAll(limitReader)
	if err != nil {
		return nil, fmt.Errorf("read file content: %w", err)
	}

	// Detect if it's a video file
	if strings.HasPrefix(file.MimeType, "video/") {
		return p.analyzeVideoFile(ctx, file, data)
	}

	// Analyze image
	return p.analyzeImage(ctx, file, data)
}

// unconfiguredResult returns a placeholder result when no API key is set
func (p *VisionProvider) unconfiguredResult() (*aimodel.AIAnalysisResult, error) {
	return &aimodel.AIAnalysisResult{
		Tags: aimodel.JSONBTagList{
			{Key: "status", Value: "not_configured", Confidence: 1.0},
		},
		Summary: "Vision analysis not configured: no OpenAI API key provided",
		Metadata: aimodel.JSONBMap{
			"provider": "vision",
			"error":   "set OPENAI_API_KEY to enable vision analysis",
		},
	}, nil
}

// analyzeImage sends a single image to OpenAI Vision API
func (p *VisionProvider) analyzeImage(ctx context.Context, file *model.FileObject, imageData []byte) (*aimodel.AIAnalysisResult, error) {
	// Build base64 data URL
	mimeType := file.MimeType
	if mimeType == "" {
		mimeType = "image/jpeg"
	}
	dataURL := fmt.Sprintf("data:%s;base64,%s", mimeType, base64.StdEncoding.EncodeToString(imageData))

	prompt := `Analyze this image and respond with ONLY a valid JSON object (no markdown, no explanation):
{
  "tags": [
    {"key": "primary_object", "value": "...", "confidence": 0.9},
    {"key": "scene", "value": "...", "confidence": 0.8},
    {"key": "has_text", "value": "true_or_false", "confidence": 0.95},
    {"key": "has_faces", "value": "true_or_false", "confidence": 0.9},
    {"key": "quality", "value": "high_or_medium_or_low", "confidence": 0.7}
  ],
  "summary": "Brief 1-2 sentence description of what's in the image",
  "extracted_text": "Any visible text in the image, or empty string",
  "metadata": {
    "aspect_ratio": "W:H ratio as string",
    "size_category": "thumbnail_or_small_or_medium_or_large"
  }
}`

	reqBody := map[string]interface{}{
		"model": "gpt-4o-mini",
		"messages": []map[string]interface{}{
			{
				"role": "user",
				"content": []map[string]interface{}{
					{
						"type": "text",
						"text": prompt,
					},
					{
						"type": "image_url",
						"image_url": map[string]string{
							"url":    dataURL,
							"detail": "low",
						},
					},
				},
			},
		},
		"temperature": 0.3,
	}

	jsonData, err := json.Marshal(reqBody)
	if err != nil {
		return nil, fmt.Errorf("marshal request: %w", err)
	}

	req, err := http.NewRequestWithContext(ctx, "POST", p.baseURL+"/chat/completions", bytes.NewReader(jsonData))
	if err != nil {
		return nil, fmt.Errorf("create request: %w", err)
	}
	req.Header.Set("Authorization", "Bearer "+p.apiKey)
	req.Header.Set("Content-Type", "application/json")

	resp, err := p.client.Do(req)
	if err != nil {
		return nil, fmt.Errorf("vision API call: %w", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		body, _ := io.ReadAll(io.LimitReader(resp.Body, 1024))
		return nil, fmt.Errorf("vision API error %d: %s", resp.StatusCode, string(body))
	}

	var aiResp openAIVisionResponse
	if err := json.NewDecoder(resp.Body).Decode(&aiResp); err != nil {
		return nil, fmt.Errorf("decode response: %w", err)
	}

	if len(aiResp.Choices) == 0 {
		return nil, fmt.Errorf("vision API returned no choices")
	}

	// Parse the JSON content from the model response
	var visionResult struct {
		Tags          []aimodel.Tag  `json:"tags"`
		Summary       string        `json:"summary"`
		ExtractedText string        `json:"extracted_text"`
		Metadata      map[string]interface{} `json:"metadata"`
	}

	content := aiResp.Choices[0].Message.Content
	// Strip markdown code blocks if present
	content = strings.TrimSpace(content)
	content = strings.TrimPrefix(content, "```json")
	content = strings.TrimPrefix(content, "```")
	content = strings.TrimSuffix(content, "```")
	content = strings.TrimSpace(content)

	if err := json.Unmarshal([]byte(content), &visionResult); err != nil {
		// Fallback: treat entire response as summary
		return &aimodel.AIAnalysisResult{
			Tags:    aimodel.JSONBTagList{{Key: "status", Value: "parse_failed", Confidence: 0.5}},
			Summary: content,
			Metadata: aimodel.JSONBMap{
				"provider":    "vision",
				"parse_error": err.Error(),
			},
		}, nil
	}

	if visionResult.Metadata == nil {
		visionResult.Metadata = make(map[string]interface{})
	}
	visionResult.Metadata["provider"] = "vision"
	visionResult.Metadata["model"] = "gpt-4o-mini"

	// Ensure all tags have confidence set
	for i := range visionResult.Tags {
		if visionResult.Tags[i].Confidence == 0 {
			visionResult.Tags[i].Confidence = 0.8
		}
	}

	return &aimodel.AIAnalysisResult{
		Tags:          aimodel.JSONBTagList(visionResult.Tags),
		ExtractedText: visionResult.ExtractedText,
		Summary:       visionResult.Summary,
		Metadata:      aimodel.JSONBMap(visionResult.Metadata),
	}, nil
}

// analyzeVideoFile handles video files
func (p *VisionProvider) analyzeVideoFile(ctx context.Context, file *model.FileObject, videoData []byte) (*aimodel.AIAnalysisResult, error) {
	// For video files, return a placeholder indicating video was detected.
	// A full implementation would use ffmpeg to extract a keyframe.
	tags := aimodel.JSONBTagList{
		{Key: "media_type", Value: "video", Confidence: 0.99},
		{Key: "format", Value: extractVideoFormat(file.MimeType), Confidence: 0.95},
		{Key: "analysis_note", Value: "video_requires_frame_extraction", Confidence: 0.5},
	}

	return &aimodel.AIAnalysisResult{
		Tags:    tags,
		Summary: fmt.Sprintf("Video file '%s' detected (%s, %d bytes). Configure video frame extraction for full vision analysis.", file.OriginalName, extractVideoFormat(file.MimeType), len(videoData)),
		Metadata: aimodel.JSONBMap{
			"provider":    "vision",
			"media_type": "video",
			"file_size":  len(videoData),
		},
	}, nil
}

func extractVideoFormat(mimeType string) string {
	switch mimeType {
	case "video/mp4":
		return "mp4"
	case "video/x-msvideo":
		return "avi"
	case "video/x-matroska":
		return "mkv"
	case "video/quicktime":
		return "mov"
	case "video/x-ms-wmv":
		return "wmv"
	case "video/webm":
		return "webm"
	default:
		return "unknown"
	}
}
