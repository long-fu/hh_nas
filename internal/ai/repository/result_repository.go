package repository

import (
	"context"

	"hh_nas/internal/ai/model"

	"gorm.io/gorm"
)

// AIResultRepository handles AI analysis result CRUD
type AIResultRepository struct {
	db *gorm.DB
}

func NewAIResultRepository(db *gorm.DB) *AIResultRepository {
	return &AIResultRepository{db: db}
}

// Create creates a new AI analysis result
func (r *AIResultRepository) Create(ctx context.Context, result *model.AIAnalysisResult) error {
	return r.db.WithContext(ctx).Create(result).Error
}

// FindByFileID finds all results for a given file
func (r *AIResultRepository) FindByFileID(ctx context.Context, fileID uint64) ([]*model.AIAnalysisResult, error) {
	var results []*model.AIAnalysisResult
	err := r.db.WithContext(ctx).
		Where("file_id = ?", fileID).
		Find(&results).Error
	if err != nil {
		return nil, err
	}
	return results, nil
}

// FindByTaskID finds the result for a given task
func (r *AIResultRepository) FindByTaskID(ctx context.Context, taskID uint64) (*model.AIAnalysisResult, error) {
	var result model.AIAnalysisResult
	err := r.db.WithContext(ctx).
		Where("task_id = ?", taskID).
		First(&result).Error
	if err != nil {
		if err == gorm.ErrRecordNotFound {
			return nil, nil
		}
		return nil, err
	}
	return &result, nil
}

// DeleteByFileID deletes all results for a given file
func (r *AIResultRepository) DeleteByFileID(ctx context.Context, fileID uint64) error {
	return r.db.WithContext(ctx).
		Where("file_id = ?", fileID).
		Delete(&model.AIAnalysisResult{}).Error
}
