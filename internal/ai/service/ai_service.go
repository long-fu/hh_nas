package ai

import (
	"context"
	"fmt"
	"strings"

	aimodel "hh_nas/internal/ai/model"
	airegistry "hh_nas/internal/ai/provider"
	airepo "hh_nas/internal/ai/repository"
	"hh_nas/internal/storage"

	"hh_nas/internal/model"
	"hh_nas/internal/repository"

	"gorm.io/gorm"
)

// AIService handles AI analysis orchestration
type AIService struct {
	db           *gorm.DB
	taskRepo     *airepo.AITaskRepository
	resultRepo   *airepo.AIResultRepository
	fileRepo     *repository.FileRepository
	registry     *airegistry.ProviderRegistry
	minioStorage *storage.MinioStorage
}

func NewAIService(
	db *gorm.DB,
	taskRepo *airepo.AITaskRepository,
	resultRepo *airepo.AIResultRepository,
	fileRepo *repository.FileRepository,
	registry *airegistry.ProviderRegistry,
	minioStorage *storage.MinioStorage,
) *AIService {
	return &AIService{
		db:           db,
		taskRepo:     taskRepo,
		resultRepo:   resultRepo,
		fileRepo:     fileRepo,
		registry:     registry,
		minioStorage: minioStorage,
	}
}

// AnalysisTypeSet is a set of analysis types for deduplication
type AnalysisTypeSet map[airegistry.AnalysisType]struct{}

func NewAnalysisTypeSet(types []string) AnalysisTypeSet {
	set := make(AnalysisTypeSet)
	for _, t := range types {
		set[airegistry.AnalysisType(t)] = struct{}{}
	}
	return set
}

// TriggerAnalysis triggers AI analysis for a file, returning created task IDs
func (s *AIService) TriggerAnalysis(
	ctx context.Context,
	fileID uint64,
	ownerID uint64,
	typeFilter AnalysisTypeSet,
	priority int,
) ([]uint64, error) {
	file, err := s.fileRepo.FindByID(ctx, fileID)
	if err != nil {
		return nil, fmt.Errorf("find file: %w", err)
	}
	if file == nil {
		return nil, fmt.Errorf("file not found: %d", fileID)
	}

	// Determine which analysis types to run
	var analysisTypes []airegistry.AnalysisType
	if len(typeFilter) == 0 {
		// Auto-detect based on MIME type
		analysisTypes = s.autoDetectAnalysisTypes(file.MimeType)
	} else {
		for t := range typeFilter {
			analysisTypes = append(analysisTypes, t)
		}
	}

	if len(analysisTypes) == 0 {
		return nil, nil
	}

	// Create tasks
	tasks := make([]*aimodel.AIAnalysisTask, 0, len(analysisTypes))
	for _, at := range analysisTypes {
		tasks = append(tasks, &aimodel.AIAnalysisTask{
			FileID:       fileID,
			AnalysisType: string(at),
			Status:       aimodel.AIStatusPending,
			Priority:     priority,
			MaxRetries:   3,
		})
	}

	if err := s.taskRepo.CreateMany(ctx, nil, tasks); err != nil {
		return nil, fmt.Errorf("create tasks: %w", err)
	}

	// Update file status to analyzing
	if err := s.db.WithContext(ctx).Model(&model.FileObject{}).Where("id = ?", fileID).Update("ai_status", "analyzing").Error; err != nil {
		// Non-fatal: worker will pick it up anyway
	}

	taskIDs := make([]uint64, 0, len(tasks))
	for _, t := range tasks {
		taskIDs = append(taskIDs, t.ID)
	}
	return taskIDs, nil
}

// GetFileAnalysisStatus returns the AI analysis status for a file
func (s *AIService) GetFileAnalysisStatus(ctx context.Context, fileID uint64) (map[string]interface{}, error) {
	tasks, err := s.taskRepo.FindByFileID(ctx, fileID)
	if err != nil {
		return nil, fmt.Errorf("find tasks: %w", err)
	}
	if len(tasks) == 0 {
		return nil, nil
	}

	results, err := s.resultRepo.FindByFileID(ctx, fileID)
	if err != nil {
		return nil, fmt.Errorf("find results: %w", err)
	}

	// Build result map by analysis type
	resultMap := make(map[string]*aimodel.AIAnalysisResult)
	for _, r := range results {
		t, _ := findTask(tasks, r.TaskID)
		if t != nil {
			resultMap[t.AnalysisType] = r
		}
	}

	status := make(map[string]interface{})
	status["file_id"] = fileID
	status["ai_status"] = aggregateFileAIStatus(tasks)

	taskStatuses := make([]map[string]interface{}, 0, len(tasks))
	for _, t := range tasks {
		taskInfo := map[string]interface{}{
			"type":    t.AnalysisType,
			"status":  t.Status,
			"message": t.ErrorMessage,
		}
		if r, ok := resultMap[t.AnalysisType]; ok {
			taskInfo["result"] = map[string]interface{}{
				"tags":           r.Tags,
				"extracted_text": r.ExtractedText,
				"summary":        r.Summary,
				"metadata":       r.Metadata,
			}
		}
		taskStatuses = append(taskStatuses, taskInfo)
	}
	status["tasks"] = taskStatuses

	return status, nil
}

// ProcessTask processes a single AI analysis task (called by worker)
func (s *AIService) ProcessTask(ctx context.Context, taskID uint64) error {
	task, err := s.taskRepo.FindByID(ctx, taskID)
	if err != nil {
		return fmt.Errorf("find task: %w", err)
	}
	if task == nil {
		return fmt.Errorf("task not found: %d", taskID)
	}
	if task.Status != aimodel.AIStatusPending {
		return nil // Already processed
	}

	// Mark as processing
	if err := s.taskRepo.UpdateStatus(ctx, taskID, aimodel.AIStatusProcessing, ""); err != nil {
		return fmt.Errorf("update status to processing: %w", err)
	}

	// Get file record
	file, err := s.fileRepo.FindByID(ctx, task.FileID)
	if err != nil {
		s.failTask(ctx, task, fmt.Errorf("find file: %w", err))
		return err
	}

	// Get provider
	p := s.registry.Get(airegistry.AnalysisType(task.AnalysisType))
	if p == nil {
		s.failTask(ctx, task, fmt.Errorf("no provider for type: %s", task.AnalysisType))
		return fmt.Errorf("no provider for type: %s", task.AnalysisType)
	}

	// Open file from MinIO
	reader, err := s.minioStorage.GetObject(ctx, file.ObjectName)
	if err != nil {
		s.failTask(ctx, task, fmt.Errorf("get object from minio: %w", err))
		return err
	}
	defer reader.Close()

	// Run analysis
	result, err := p.Analyze(ctx, file, reader)
	if err != nil {
		s.failTask(ctx, task, fmt.Errorf("analysis failed: %w", err))
		return err
	}

	// Save result
	result.TaskID = taskID
	result.FileID = task.FileID
	if err := s.resultRepo.Create(ctx, result); err != nil {
		s.failTask(ctx, task, fmt.Errorf("save result: %w", err))
		return err
	}

	// Mark task completed
	if err := s.taskRepo.UpdateStatus(ctx, taskID, aimodel.AIStatusCompleted, ""); err != nil {
		return fmt.Errorf("update status to completed: %w", err)
	}

	// Update file's overall AI status
	if err := s.taskRepo.UpdateFileAIStatus(ctx, task.FileID); err != nil {
		// Non-fatal
	}

	return nil
}

func (s *AIService) failTask(ctx context.Context, task *aimodel.AIAnalysisTask, err error) {
	if task.RetryCount >= task.MaxRetries {
		s.taskRepo.UpdateStatus(ctx, task.ID, aimodel.AIStatusFailed, err.Error())
	} else {
		s.taskRepo.IncrementRetry(ctx, task.ID, err.Error())
	}
}

// autoDetectAnalysisTypes determines which analysis types to run based on MIME type
func (s *AIService) autoDetectAnalysisTypes(mimeType string) []airegistry.AnalysisType {
	mimeType = strings.ToLower(mimeType)
	var types []airegistry.AnalysisType

	// Image analysis
	if strings.HasPrefix(mimeType, "image/") {
		types = append(types, airegistry.AnalysisTypeImage)
	}

	// Video analysis (same as image for now)
	if strings.HasPrefix(mimeType, "video/") {
		types = append(types, airegistry.AnalysisTypeImage)
	}

	// OCR for documents and images
	if mimeType == "application/pdf" ||
		strings.HasPrefix(mimeType, "image/tiff") ||
		strings.HasPrefix(mimeType, "image/") {
		types = append(types, airegistry.AnalysisTypeOCR)
	}

	// Transcription for audio/video
	if strings.HasPrefix(mimeType, "audio/") || strings.HasPrefix(mimeType, "video/") {
		types = append(types, airegistry.AnalysisTypeTranscription)
	}

	// Classification for all files
	types = append(types, airegistry.AnalysisTypeClassification)

	return types
}

func findTask(tasks []*aimodel.AIAnalysisTask, taskID uint64) (*aimodel.AIAnalysisTask, bool) {
	for _, t := range tasks {
		if t.ID == taskID {
			return t, true
		}
	}
	return nil, false
}

func aggregateFileAIStatus(tasks []*aimodel.AIAnalysisTask) string {
	allPending := true
	hasProcessing := false
	for _, t := range tasks {
		if t.Status == aimodel.AIStatusProcessing {
			hasProcessing = true
			allPending = false
		} else if t.Status == aimodel.AIStatusCompleted {
			allPending = false
		}
	}
	if hasProcessing {
		return "analyzing"
	}
	if allPending {
		return "pending"
	}
	return "completed"
}
