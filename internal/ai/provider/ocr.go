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

// OCRProvider handles text extraction from images and documents via OpenAI Vision API.
// It treats image-based documents (scans, screenshots) specially for text extraction.
type OCRProvider struct {
	apiKey  string
	baseURL string
	client  *http.Client
}

func NewOCRProvider(cfg *config.Config) *OCRProvider {
	return &OCRProvider{
		apiKey:  cfg.OpenAIAPIKey,
		baseURL: cfg.OpenAIAPIBase,
		client: &http.Client{
			Timeout: 120 * time.Second,
		},
	}
}

func (p *OCRProvider) Type() AnalysisType {
	return AnalysisTypeOCR
}

func (p *OCRProvider) Supports(mimeType string) bool {
	// OCR: PDFs, images that may contain text
	supported := map[string]bool{
		"application/pdf": true,
	}
	if strings.HasPrefix(mimeType, "image/") {
		return true
	}
	return supported[mimeType]
}

type ocrResult struct {
	Tags          []aimodel.Tag              `json:"tags"`
	Summary       string                     `json:"summary"`
	ExtractedText string                     `json:"extracted_text"`
	Metadata      map[string]interface{}     `json:"metadata"`
}

func (p *OCRProvider) Analyze(ctx context.Context, file *model.FileObject, reader io.Reader) (*aimodel.AIAnalysisResult, error) {
	// If no API key, return a placeholder result
	if p.apiKey == "" {
		return p.unconfiguredResult()
	}

	// Read file content (limit to 20MB)
	limitReader := io.LimitReader(reader, 20*1024*1024)
	data, err := io.ReadAll(limitReader)
	if err != nil {
		return nil, fmt.Errorf("read file content: %w", err)
	}

	// Handle PDF vs image differently
	if file.MimeType == "application/pdf" {
		return p.extractFromPDF(ctx, file, data)
	}

	return p.extractFromImage(ctx, file, data)
}

// unconfiguredResult returns a placeholder result when no API key is set
func (p *OCRProvider) unconfiguredResult() (*aimodel.AIAnalysisResult, error) {
	return &aimodel.AIAnalysisResult{
		Tags: aimodel.JSONBTagList{
			{Key: "status", Value: "not_configured", Confidence: 1.0},
		},
		Summary: "OCR analysis not configured: no OpenAI API key provided",
		Metadata: aimodel.JSONBMap{
			"provider": "ocr",
			"error":   "set OPENAI_API_KEY to enable OCR analysis",
		},
	}, nil
}

// extractFromImage sends an image to OpenAI for text extraction
func (p *OCRProvider) extractFromImage(ctx context.Context, file *model.FileObject, imageData []byte) (*aimodel.AIAnalysisResult, error) {
	mimeType := file.MimeType
	if mimeType == "" || !strings.HasPrefix(mimeType, "image/") {
		mimeType = "image/jpeg"
	}
	dataURL := fmt.Sprintf("data:%s;base64,%s", mimeType, encodeToBase64(imageData))

	// Use Vision API with a prompt specifically for text extraction
	prompt := `This image may contain text. Your task is to extract ALL visible text content.

Respond with ONLY valid JSON (no markdown, no explanation):
{
  "tags": [
    {"key": "has_text", "value": "true_or_false", "confidence": 0.99},
    {"key": "language", "value": "detected_language_code", "confidence": 0.9},
    {"key": "text_length", "value": "number_of_characters", "confidence": 0.95},
    {"key": "document_type", "value": "screenshot_or_scan_or_photo_or_screenshot_of_document", "confidence": 0.8}
  ],
  "summary": "Brief description of the text content and what kind of document/image it appears in",
  "extracted_text": "ALL the text visible in the image, preserving line breaks where appropriate. If no text, return empty string.",
  "metadata": {
    "word_count": approximate_word_count,
    "has_handwriting": "true_or_false",
    "is_printed": "true_or_false"
  }
}`

	reqBody := map[string]interface{}{
		"model": "gpt-4o-mini",
		"messages": []map[string]interface{}{
			{
				"role": "user",
				"content": []map[string]interface{}{
					{"type": "text", "text": prompt},
					{"type": "image_url", "image_url": map[string]string{
						"url":    dataURL,
						"detail": "high",
					}},
				},
			},
		},
		"temperature": 0.1,
	}

	return p.doOCRRequest(ctx, reqBody)
}

// extractFromPDF handles PDF text extraction
// Note: GPT-4o Vision doesn't natively process PDFs, so for scanned PDFs
// this falls back to returning a "needs_processing" status.
// For text-based PDFs, the raw content could be extracted.
func (p *OCRProvider) extractFromPDF(ctx context.Context, file *model.FileObject, pdfData []byte) (*aimodel.AIAnalysisResult, error) {
	// Check if PDF is text-based or image-based (scanned)
	// Simple heuristic: if PDF header contains image streams, it's likely scanned
	isScanned := bytes.Contains(pdfData[:min(10000, len(pdfData))], []byte("/Type /Page"))

	tags := aimodel.JSONBTagList{
		{Key: "format", Value: "pdf", Confidence: 0.99},
		{Key: "is_scanned", Value: boolToString(!isScanned), Confidence: 0.7},
		{Key: "status", Value: "needs_processing", Confidence: 0.9},
	}

	summary := "PDF detected"
	if !isScanned {
		summary = "PDF appears to contain text streams. Consider using a dedicated PDF text extraction library for best results."
		tags = append(tags, aimodel.Tag{Key: "has_embedded_text", Value: "possible", Confidence: 0.7})
	} else {
		summary = "PDF appears to be a scanned document. Use Vision API with PDF page images for text extraction."
		tags = append(tags, aimodel.Tag{Key: "has_embedded_text", Value: "unlikely", Confidence: 0.8})
	}

	return &aimodel.AIAnalysisResult{
		Tags:    tags,
		Summary: summary,
		Metadata: aimodel.JSONBMap{
			"provider":   "ocr",
			"file_size": len(pdfData),
			"note":      "For scanned PDFs, convert pages to images and use Vision API",
		},
	}, nil
}

func (p *OCRProvider) doOCRRequest(ctx context.Context, reqBody map[string]interface{}) (*aimodel.AIAnalysisResult, error) {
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
		return nil, fmt.Errorf("OCR API call: %w", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		body, _ := io.ReadAll(io.LimitReader(resp.Body, 1024))
		return nil, fmt.Errorf("OCR API error %d: %s", resp.StatusCode, string(body))
	}

	var aiResp struct {
		Choices []struct {
			Message struct {
				Content string `json:"content"`
			} `json:"message"`
		} `json:"choices"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&aiResp); err != nil {
		return nil, fmt.Errorf("decode response: %w", err)
	}

	if len(aiResp.Choices) == 0 {
		return nil, fmt.Errorf("OCR API returned no choices")
	}

	content := strings.TrimSpace(aiResp.Choices[0].Message.Content)
	content = strings.TrimPrefix(content, "```json")
	content = strings.TrimPrefix(content, "```")
	content = strings.TrimSuffix(content, "```")
	content = strings.TrimSpace(content)

	var result ocrResult
	if err := json.Unmarshal([]byte(content), &result); err != nil {
		return &aimodel.AIAnalysisResult{
			Tags:    aimodel.JSONBTagList{{Key: "status", Value: "parse_failed", Confidence: 0.5}},
			Summary: content,
			Metadata: aimodel.JSONBMap{
				"provider":    "ocr",
				"parse_error": err.Error(),
			},
		}, nil
	}

	if result.Metadata == nil {
		result.Metadata = make(map[string]interface{})
	}
	result.Metadata["provider"] = "ocr"
	result.Metadata["model"] = "gpt-4o-mini"

	// Ensure tags have confidence
	for i := range result.Tags {
		if result.Tags[i].Confidence == 0 {
			result.Tags[i].Confidence = 0.8
		}
	}

	return &aimodel.AIAnalysisResult{
		Tags:          aimodel.JSONBTagList(result.Tags),
		ExtractedText: result.ExtractedText,
		Summary:       result.Summary,
		Metadata:      aimodel.JSONBMap(result.Metadata),
	}, nil
}

func boolToString(b bool) string {
	if b {
		return "true"
	}
	return "false"
}

func min(a, b int) int {
	if a < b {
		return a
	}
	return b
}

// encodeToBase64 encodes bytes to base64 using stdlib
func encodeToBase64(data []byte) string {
	return base64.StdEncoding.EncodeToString(data)
}
