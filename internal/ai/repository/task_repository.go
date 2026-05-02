package repository

import (
	"context"
	"time"

	ai "hh_nas/internal/ai/model"
	"hh_nas/internal/model"

	"gorm.io/gorm"
)

// AITaskRepository handles AI analysis task CRUD
type AITaskRepository struct {
	db *gorm.DB
}

func NewAITaskRepository(db *gorm.DB) *AITaskRepository {
	return &AITaskRepository{db: db}
}

func (r *AITaskRepository) WithTx(tx *gorm.DB) *gorm.DB {
	if tx != nil {
		return tx
	}
	return r.db
}

// Create creates a new AI analysis task
func (r *AITaskRepository) Create(ctx context.Context, tx *gorm.DB, task *ai.AIAnalysisTask) error {
	return r.WithTx(tx).WithContext(ctx).Create(task).Error
}

// CreateMany creates multiple AI analysis tasks in batch
func (r *AITaskRepository) CreateMany(ctx context.Context, tx *gorm.DB, tasks []*ai.AIAnalysisTask) error {
	if len(tasks) == 0 {
		return nil
	}
	return r.WithTx(tx).WithContext(ctx).Create(tasks).Error
}

// FindByID finds a task by ID
func (r *AITaskRepository) FindByID(ctx context.Context, id uint64) (*ai.AIAnalysisTask, error) {
	var task ai.AIAnalysisTask
	err := r.db.WithContext(ctx).First(&task, id).Error
	if err != nil {
		if err == gorm.ErrRecordNotFound {
			return nil, nil
		}
		return nil, err
	}
	return &task, nil
}

// FindPendingTasks finds pending tasks up to limit, ordered by priority and scheduled_at
func (r *AITaskRepository) FindPendingTasks(ctx context.Context, limit int) ([]*ai.AIAnalysisTask, error) {
	var tasks []*ai.AIAnalysisTask
	now := time.Now()
	err := r.db.WithContext(ctx).
		Where("status = ? AND scheduled_at <= ? AND retry_count < max_retries",
			ai.AIStatusPending, now).
		Order("priority DESC, scheduled_at ASC").
		Limit(limit).
		Find(&tasks).Error
	if err != nil {
		return nil, err
	}
	return tasks, nil
}

// FindByFileID finds all tasks for a given file
func (r *AITaskRepository) FindByFileID(ctx context.Context, fileID uint64) ([]*ai.AIAnalysisTask, error) {
	var tasks []*ai.AIAnalysisTask
	err := r.db.WithContext(ctx).
		Where("file_id = ?", fileID).
		Order("created_at ASC").
		Find(&tasks).Error
	if err != nil {
		return nil, err
	}
	return tasks, nil
}

// UpdateStatus updates a task's status and timestamps
func (r *AITaskRepository) UpdateStatus(ctx context.Context, id uint64, status string, errorMsg string) error {
	updates := map[string]interface{}{
		"status":     status,
		"error_message": errorMsg,
	}
	now := time.Now()
	switch status {
	case ai.AIStatusProcessing:
		updates["started_at"] = now
	case ai.AIStatusCompleted, ai.AIStatusFailed:
		updates["completed_at"] = now
	}
	return r.db.WithContext(ctx).Model(&ai.AIAnalysisTask{}).Where("id = ?", id).Updates(updates).Error
}

// IncrementRetry increments retry count for a task
func (r *AITaskRepository) IncrementRetry(ctx context.Context, id uint64, errorMsg string) error {
	return r.db.WithContext(ctx).Model(&ai.AIAnalysisTask{}).Where("id = ?", id).Updates(map[string]interface{}{
		"retry_count":    gorm.Expr("retry_count + 1"),
		"error_message":  errorMsg,
		"status":         ai.AIStatusPending,
		"scheduled_at":   time.Now().Add(5 * time.Second), // backoff 5s
	}).Error
}

// UpdateFileAIStatus updates the AI status on the associated file record
func (r *AITaskRepository) UpdateFileAIStatus(ctx context.Context, fileID uint64) error {
	var tasks []*ai.AIAnalysisTask
	if err := r.db.WithContext(ctx).
		Where("file_id = ?", fileID).
		Order("created_at DESC").
		Find(&tasks).Error; err != nil {
		return err
	}

	if len(tasks) == 0 {
		return nil
	}

	// Determine file's overall AI status:
	// If any task is processing → analyzing
	// If any task is failed (and others completed) → completed (partial)
	// If all completed → completed
	// If all pending → pending
	allPending := true
	hasProcessing := false
	hasFailed := false
	_ = hasFailed // reserved for future use
	for _, t := range tasks {
		switch t.Status {
		case ai.AIStatusProcessing:
			hasProcessing = true
			allPending = false
		case ai.AIStatusCompleted:
			allPending = false
		case ai.AIStatusFailed:
			hasFailed = true
		}
	}

	var fileStatus string
	if hasProcessing {
		fileStatus = "analyzing"
	} else if allPending {
		fileStatus = "pending"
	} else {
		fileStatus = "completed"
	}

	return r.db.WithContext(ctx).Model(&model.FileObject{}).Where("id = ?", fileID).Update("ai_status", fileStatus).Error
}

// ClaimTask atomically claims a pending task by setting its status to "processing".
// Returns the claimed task or nil if no task available.
func (r *AITaskRepository) ClaimTask(ctx context.Context) (*ai.AIAnalysisTask, error) {
	var task ai.AIAnalysisTask
	now := time.Now()
	err := r.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		// Find a pending task
		if err := tx.
			Where("status = ? AND scheduled_at <= ? AND retry_count < max_retries",
				ai.AIStatusPending, now).
			Order("priority DESC, scheduled_at ASC").
			Limit(1).
			First(&task).Error; err != nil {
			if err == gorm.ErrRecordNotFound {
				return nil // no task found, not an error
			}
			return err
		}

		// Atomically update status to processing (optimistic lock)
		result := tx.Model(&ai.AIAnalysisTask{}).
			Where("id = ? AND status = ?", task.ID, ai.AIStatusPending).
			Updates(map[string]interface{}{
				"status":     ai.AIStatusProcessing,
				"started_at": now,
			})
		if result.Error != nil {
			return result.Error
		}
		if result.RowsAffected == 0 {
			return gorm.ErrRecordNotFound // another worker claimed it
		}
		return nil
	})

	if err != nil {
		if err == gorm.ErrRecordNotFound {
			return nil, nil // no task to claim
		}
		return nil, err
	}
	return &task, nil
}

// UpdateResult updates task status and optionally sets completed_at
func (r *AITaskRepository) UpdateResult(ctx context.Context, id uint64, status string, errorMsg string, completedAt *time.Time) error {
	updates := map[string]interface{}{
		"status":       status,
		"error_message": errorMsg,
	}
	if completedAt != nil {
		updates["completed_at"] = *completedAt
	}
	return r.db.WithContext(ctx).Model(&ai.AIAnalysisTask{}).Where("id = ?", id).Updates(updates).Error
}
