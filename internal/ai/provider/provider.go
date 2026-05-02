package ai

import (
	"context"
	"io"

	ai "hh_nas/internal/ai/model"
	"hh_nas/internal/model"
)

// AnalysisType represents the type of AI analysis
type AnalysisType = string

const (
	AnalysisTypeImage          = "image"
	AnalysisTypeOCR           = "ocr"
	AnalysisTypeTranscription  = "transcription"
	AnalysisTypeClassification = "classification"
)

// AIProvider is the interface all AI analysis providers must implement
type AIProvider interface {
	// Type returns the analysis type this provider handles
	Type() AnalysisType

	// Supports returns true if this provider can analyze the given MIME type
	Supports(mimeType string) bool

	// Analyze performs the AI analysis on the given file
	// It reads file content from reader (caller controls the reader lifecycle)
	// Returns analysis result or error
	Analyze(ctx context.Context, file *model.FileObject, reader io.Reader) (*ai.AIAnalysisResult, error)
}

// ProviderRegistry is a registry of all AI providers
type ProviderRegistry struct {
	providers map[AnalysisType]AIProvider
}

func NewProviderRegistry() *ProviderRegistry {
	return &ProviderRegistry{
		providers: make(map[AnalysisType]AIProvider),
	}
}

// Register adds a provider to the registry
func (r *ProviderRegistry) Register(p AIProvider) {
	r.providers[p.Type()] = p
}

// Get returns the provider for a given analysis type
func (r *ProviderRegistry) Get(t AnalysisType) AIProvider {
	return r.providers[t]
}

// SupportedTypes returns all registered analysis types
func (r *ProviderRegistry) SupportedTypes() []AnalysisType {
	types := make([]AnalysisType, 0, len(r.providers))
	for t := range r.providers {
		types = append(types, t)
	}
	return types
}
