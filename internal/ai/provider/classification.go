package ai

import (
	"context"
	"io"
	"path/filepath"
	"strings"

	aimodel "hh_nas/internal/ai/model"
	"hh_nas/internal/model"
)

// ClassificationProvider performs rule-based file classification.
// It categorizes files by MIME type and extension into hierarchical tags.
// No external AI API is needed.
type ClassificationProvider struct{}

func NewClassificationProvider() *ClassificationProvider {
	return &ClassificationProvider{}
}

func (p *ClassificationProvider) Type() AnalysisType {
	return AnalysisTypeClassification
}

func (p *ClassificationProvider) Supports(mimeType string) bool {
	// Classification applies to all file types
	return true
}

// categoryRules maps MIME type prefixes to category tags
var categoryRules = map[string]struct {
	category string
	subType  string
}{
	"application/pdf":               {category: "document", subType: "pdf"},
	"application/msword":          {category: "document", subType: "word"},
	"application/vnd.openxmlformats": {category: "document", subType: "office"},
	"application/vnd.ms-":         {category: "document", subType: "office"},
	"text/plain":                  {category: "document", subType: "text"},
	"text/html":                   {category: "document", subType: "html"},
	"text/csv":                    {category: "document", subType: "csv"},
	"text/xml":                    {category: "document", subType: "xml"},
	"application/rtf":             {category: "document", subType: "rtf"},

	"image/":                      {category: "image", subType: "photo"},
	"video/":                      {category: "video", subType: "video"},
	"audio/":                      {category: "audio", subType: "audio"},

	"application/zip":             {category: "archive", subType: "zip"},
	"application/x-rar":           {category: "archive", subType: "rar"},
	"application/x-7z":            {category: "archive", subType: "7z"},
	"application/x-tar":          {category: "archive", subType: "tar"},
	"application/gzip":            {category: "archive", subType: "gzip"},

	"application/javascript":      {category: "code", subType: "javascript"},
	"text/x-python":              {category: "code", subType: "python"},
	"application/x-go":           {category: "code", subType: "go"},
	"text/x-java":                {category: "code", subType: "java"},
	"text/x-csrc":                {category: "code", subType: "c"},
	"text/x-c++src":              {category: "code", subType: "cpp"},
}

// extSubTypeMap overrides category based on file extension
var extSubTypeMap = map[string]string{
	".pdf":  "pdf",
	".doc":  "word",
	".docx": "word",
	".xls":  "excel",
	".xlsx": "excel",
	".ppt":  "powerpoint",
	".pptx": "powerpoint",
	".txt":  "text",
	".md":   "markdown",
	".csv":  "csv",
	".json": "json",
	".xml":  "xml",
	".yaml": "yaml",
	".yml":  "yaml",
	".toml": "toml",

	".jpg":  "photo",
	".jpeg": "photo",
	".png":  "photo",
	".gif":  "photo",
	".bmp":  "photo",
	".webp": "photo",
	".svg":  "vector",
	".ico":  "icon",

	".mp4":  "video",
	".mkv":  "video",
	".avi":  "video",
	".mov":  "video",
	".wmv":  "video",
	".flv":  "video",
	".webm": "video",

	".mp3":  "audio",
	".wav":  "audio",
	".flac": "audio",
	".aac":  "audio",
	".ogg":  "audio",
	".wma":  "audio",
	".m4a":  "audio",

	".zip":  "zip",
	".rar":  "rar",
	".7z":   "7z",
	".tar":  "tar",
	".gz":   "gzip",
	".tgz":  "gzip",

	".js":  "javascript",
	".jsx": "javascript",
	".ts":  "typescript",
	".tsx": "typescript",
	".py":  "python",
	".go":  "go",
	".java": "java",
	".c":   "c",
	".cpp": "cpp",
	".h":   "header",
	".hpp": "header",
	".cs":  "csharp",
	".rb":  "ruby",
	".php": "php",
	".swift": "swift",
	".kt":  "kotlin",
	".rs":  "rust",
	".sh":  "shell",
	".bash": "shell",
	".zsh": "shell",
	".ps1": "powershell",
	".sql": "sql",
	".r":   "r",
	".lua": "lua",
	".pl":  "perl",
	".scala": "scala",
	".groovy": "groovy",

	".html": "html",
	".htm": "html",
	".css": "css",
	".scss": "scss",
	".sass": "sass",
	".less": "less",

	".ttf":  "font",
	".otf":  "font",
	".woff": "font",
	".woff2": "font",

	".exe":  "executable",
	".dll":  "executable",
	".so":   "executable",
	".dylib": "executable",
}

func (p *ClassificationProvider) Analyze(ctx context.Context, file *model.FileObject, reader io.Reader) (*aimodel.AIAnalysisResult, error) {
	mimeType := strings.ToLower(file.MimeType)
	ext := strings.ToLower(filepath.Ext(file.OriginalName))

	tags := make([]aimodel.Tag, 0, 4)

	// 1. Determine category and sub-type from MIME type
	var category, subType string
	for prefix, rule := range categoryRules {
		if strings.HasPrefix(mimeType, prefix) || mimeType == prefix {
			category = rule.category
			subType = rule.subType
			break
		}
	}

	// 2. Fallback: infer category from extension
	if category == "" {
		category = inferCategoryFromExt(ext)
		subType = extSubTypeMap[ext]
		if subType == "" {
			subType = "unknown"
		}
	}

	// 3. Override sub-type from extension map if available
	if subTypeOverride := extSubTypeMap[ext]; subTypeOverride != "" {
		subType = subTypeOverride
	}

	// 4. Build tags
	tags = append(tags, aimodel.Tag{Key: "category", Value: category})
	tags = append(tags, aimodel.Tag{Key: "type", Value: subType})

	// 5. Add format tag from extension
	if ext != "" {
		tags = append(tags, aimodel.Tag{Key: "format", Value: strings.TrimPrefix(ext, ".")})
	}

	// 6. Determine if it's a text-based file (for potential OCR/text extraction hints)
	if isTextBased(mimeType, ext) {
		tags = append(tags, aimodel.Tag{Key: "textable", Value: "true"})
	}

	// 7. Extract summary
	summary := buildClassificationSummary(file.OriginalName, category, subType, ext)

	return &aimodel.AIAnalysisResult{
		Tags:    aimodel.JSONBTagList(tags),
		Summary: summary,
		Metadata: aimodel.JSONBMap{
			"mime_type": mimeType,
			"extension": ext,
		},
	}, nil
}

// inferCategoryFromExt guesses file category from extension when MIME type is unknown
func inferCategoryFromExt(ext string) string {
	switch ext {
	case ".jpg", ".jpeg", ".png", ".gif", ".bmp", ".webp", ".svg", ".ico", ".raw", ".tiff", ".psd":
		return "image"
	case ".mp4", ".mkv", ".avi", ".mov", ".wmv", ".flv", ".webm":
		return "video"
	case ".mp3", ".wav", ".flac", ".aac", ".ogg", ".wma", ".m4a":
		return "audio"
	case ".zip", ".rar", ".7z", ".tar", ".gz", ".tgz":
		return "archive"
	case ".pdf", ".doc", ".docx", ".xls", ".xlsx", ".ppt", ".pptx", ".txt", ".md", ".csv", ".json", ".xml":
		return "document"
	case ".js", ".ts", ".jsx", ".tsx", ".py", ".go", ".java", ".c", ".cpp", ".h", ".cs", ".rb", ".php", ".swift", ".kt", ".rs", ".sh", ".sql":
		return "code"
	case ".html", ".htm", ".css", ".scss", ".sass", ".less":
		return "code"
	case ".ttf", ".otf", ".woff", ".woff2":
		return "font"
	default:
		return "unknown"
	}
}

// isTextBased returns true if the file is likely text-extractable
func isTextBased(mimeType, ext string) bool {
	textMimes := []string{
		"text/",
		"application/json",
		"application/xml",
		"application/javascript",
		"application/x-yaml",
	}
	for _, prefix := range textMimes {
		if strings.HasPrefix(mimeType, prefix) {
			return true
		}
	}
	textExts := map[string]bool{
		".txt": true, ".md": true, ".csv": true, ".json": true,
		".xml": true, ".yaml": true, ".yml": true, ".toml": true,
		".html": true, ".htm": true, ".css": true, ".js": true,
		".ts": true, ".jsx": true, ".tsx": true, ".py": true,
		".go": true, ".java": true, ".c": true, ".cpp": true,
		".h": true, ".cs": true, ".rb": true, ".php": true,
		".sql": true, ".sh": true, ".bash": true, ".zsh": true,
	}
	return textExts[ext]
}

// buildClassificationSummary generates a human-readable classification summary
func buildClassificationSummary(filename, category, subType, ext string) string {
	name := filename
	if len(name) > 40 {
		// Truncate long filenames for summary
		extPart := filepath.Ext(name)
		shortName := name[:36] + "..." + extPart
		name = shortName
	}
	return "File '" + name + "' is classified as " + category + " (" + subType + ")"
}
