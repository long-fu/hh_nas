package model

import (
	"database/sql/driver"
	"encoding/json"
	"errors"
	"time"
)

// AI 分析任务状态
const (
	AIStatusPending    = "pending"
	AIStatusProcessing = "processing"
	AIStatusCompleted  = "completed"
	AIStatusFailed     = "failed"
)

// AI 分析类型
const (
	AnalysisTypeImage         = "image"
	AnalysisTypeOCR          = "ocr"
	AnalysisTypeTranscription = "transcription"
	AnalysisTypeClassification = "classification"
)

// AI 分析任务（任务队列）
type AIAnalysisTask struct {
	ID           uint64     `gorm:"primaryKey"`
	FileID       uint64     `gorm:"not null;index;index:idx_ai_tasks_file"`
	AnalysisType string     `gorm:"not null;type:varchar(30);index:idx_ai_tasks_type"`
	Status       string     `gorm:"not null;type:varchar(20);default:pending;index:idx_ai_tasks_status"`
	Priority     int        `gorm:"not null;default:0"`
	ErrorMessage string     `gorm:"type:text"`
	RetryCount   int        `gorm:"not null;default:0"`
	MaxRetries   int        `gorm:"not null;default:3"`
	ScheduledAt  time.Time  `gorm:"not null;default:now();index:idx_ai_tasks_scheduled"`
	StartedAt    *time.Time
	CompletedAt  *time.Time
	CreatedAt    time.Time  `gorm:"not null;default:now()"`
	UpdatedAt    time.Time  `gorm:"not null;default:now()"`
}

func (AIAnalysisTask) TableName() string {
	return "ai_analysis_tasks"
}

// AI 分析结果
type AIAnalysisResult struct {
	ID            uint64    `gorm:"primaryKey"`
	TaskID        uint64    `gorm:"not null;uniqueIndex;index:idx_ai_results_task"`
	FileID        uint64    `gorm:"not null;index:idx_ai_results_file"`
	Tags          JSONBTagList `gorm:"type:jsonb;not null;default:'[]'"`
	ExtractedText string    `gorm:"type:text"`
	Summary       string    `gorm:"type:text"`
	Metadata      JSONBMap  `gorm:"type:jsonb;not null;default:'{}'"`
	CreatedAt     time.Time `gorm:"not null;default:now()"`
}

func (AIAnalysisResult) TableName() string {
	return "ai_analysis_results"
}

// Tag 标签（JSONB 存储）
type Tag struct {
	Key        string  `json:"key"`
	Value      string  `json:"value"`
	Confidence float64 `json:"confidence,omitempty"`
}

// JSONBTagList 是 Tag 列表的 JSONB 映射类型
type JSONBTagList []Tag

// JSONBMap 是 map[string]interface{} 的 JSONB 映射类型
type JSONBMap map[string]interface{}

// Value implements driver.Valuer for JSONBTagList
func (t JSONBTagList) Value() (driver.Value, error) {
	if t == nil {
		return "[]", nil
	}
	return json.Marshal(t)
}

// Scan implements sql.Scanner for JSONBTagList
func (t *JSONBTagList) Scan(value interface{}) error {
	if value == nil {
		*t = []Tag{}
		return nil
	}
	bytes, ok := value.([]byte)
	if !ok {
		return errors.New("type assertion to []byte failed")
	}
	return json.Unmarshal(bytes, t)
}

// Value implements driver.Valuer for JSONBMap
func (m JSONBMap) Value() (driver.Value, error) {
	if m == nil {
		return "{}", nil
	}
	return json.Marshal(m)
}

// Scan implements sql.Scanner for JSONBMap
func (m *JSONBMap) Scan(value interface{}) error {
	if value == nil {
		*m = map[string]interface{}{}
		return nil
	}
	bytes, ok := value.([]byte)
	if !ok {
		return errors.New("type assertion to []byte failed")
	}
	return json.Unmarshal(bytes, m)
}
