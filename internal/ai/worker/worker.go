package worker

import (
	"context"
	"fmt"
	"log"
	"sync"
	"time"

	ai_model "hh_nas/internal/ai/model"
	airegistry "hh_nas/internal/ai/provider"
	airepo "hh_nas/internal/ai/repository"
	"hh_nas/internal/repository"
	"hh_nas/internal/storage"
)

// Worker processes AI analysis tasks from the queue.
type Worker struct {
	taskRepo    *airepo.AITaskRepository
	resultRepo  *airepo.AIResultRepository
	fileRepo    *repository.FileRepository
	registry    *airegistry.ProviderRegistry
	storage     *storage.MinioStorage
	workerCount int
	pollInterval time.Duration
	stopCh     chan struct{}
	wg          sync.WaitGroup
}

func NewWorker(
	taskRepo *airepo.AITaskRepository,
	resultRepo *airepo.AIResultRepository,
	fileRepo *repository.FileRepository,
	registry *airegistry.ProviderRegistry,
	storage *storage.MinioStorage,
	workerCount int,
) *Worker {
	if workerCount <= 0 {
		workerCount = 2
	}
	return &Worker{
		taskRepo:    taskRepo,
		resultRepo:  resultRepo,
		fileRepo:    fileRepo,
		registry:    registry,
		storage:     storage,
		workerCount: workerCount,
		pollInterval: 5 * time.Second,
		stopCh:     make(chan struct{}),
	}
}

// Start begins the worker pool
func (w *Worker) Start(ctx context.Context) {
	log.Printf("[AI-Worker] Starting %d workers", w.workerCount)
	for i := 0; i < w.workerCount; i++ {
		w.wg.Add(1)
		go w.runWorker(ctx, i)
	}
}

// Stop gracefully shuts down the worker pool
func (w *Worker) Stop() {
	log.Printf("[AI-Worker] Stopping workers...")
	close(w.stopCh)
	w.wg.Wait()
	log.Printf("[AI-Worker] All workers stopped")
}

func (w *Worker) runWorker(ctx context.Context, id int) {
	defer w.wg.Done()
	log.Printf("[AI-Worker-%d] Started", id)

	for {
		select {
		case <-w.stopCh:
			log.Printf("[AI-Worker-%d] Stopping", id)
			return
		case <-ctx.Done():
			log.Printf("[AI-Worker-%d] Context cancelled", id)
			return
		default:
			w.processOneTask(ctx, id)
		}
	}
}

func (w *Worker) processOneTask(ctx context.Context, workerID int) {
	// Claim a task (optimistic locking via UPDATE ... WHERE status=pending RETURNING *)
	task, err := w.taskRepo.ClaimTask(ctx)
	if err != nil {
		log.Printf("[AI-Worker-%d] ClaimTask error: %v", workerID, err)
		time.Sleep(2 * time.Second)
		return
	}
	if task == nil {
		// No tasks available, wait before polling again
		time.Sleep(w.pollInterval)
		return
	}

	log.Printf("[AI-Worker-%d] Processing task %d (type=%s, file=%d)", workerID, task.ID, task.AnalysisType, task.FileID)

	// Mark as processing
	now := time.Now()
	task.StartedAt = &now
	if err := w.taskRepo.UpdateStatus(ctx, task.ID, ai_model.AIStatusProcessing, ""); err != nil {
		log.Printf("[AI-Worker-%d] Failed to update task %d status to processing: %v", workerID, task.ID, err)
		time.Sleep(1 * time.Second)
		return
	}

	// Get the provider
	provider := w.registry.Get(airegistry.AnalysisType(task.AnalysisType))
	if provider == nil {
		errMsg := fmt.Sprintf("no provider registered for type: %s", task.AnalysisType)
		log.Printf("[AI-Worker-%d] %s", workerID, errMsg)
		w.failTask(ctx, task, errMsg)
		return
	}

	// Get the file metadata
	file, err := w.fileRepo.FindByID(ctx, task.FileID)
	if err != nil || file == nil {
		errMsg := fmt.Sprintf("file not found: %d", task.FileID)
		log.Printf("[AI-Worker-%d] %s", workerID, errMsg)
		w.failTask(ctx, task, errMsg)
		return
	}

	// Get the file content from storage
	reader, err := w.storage.GetObject(ctx, file.ObjectName)
	if err != nil {
		errMsg := fmt.Sprintf("failed to read object %s: %v", file.ObjectName, err)
		log.Printf("[AI-Worker-%d] %s", workerID, errMsg)
		w.failTask(ctx, task, errMsg)
		return
	}

	// Run the analysis
	result, analyzeErr := provider.Analyze(ctx, file, reader)

	if reader != nil {
		_ = reader.Close()
	}

	if analyzeErr != nil {
		errMsg := fmt.Sprintf("analysis failed: %v", analyzeErr)
		log.Printf("[AI-Worker-%d] Task %d failed: %s", workerID, task.ID, errMsg)
		w.failTask(ctx, task, errMsg)
		return
	}

	// Save the result
	resultRecord := &ai_model.AIAnalysisResult{
		TaskID:        task.ID,
		FileID:        task.FileID,
		Tags:          result.Tags,
		ExtractedText: result.ExtractedText,
		Summary:       result.Summary,
		Metadata:      result.Metadata,
	}
	if err := w.resultRepo.Create(ctx, resultRecord); err != nil {
		errMsg := fmt.Sprintf("failed to save result: %v", err)
		log.Printf("[AI-Worker-%d] %s", workerID, errMsg)
		w.failTask(ctx, task, errMsg)
		return
	}

	// Mark task as completed
	completedAt := time.Now()
	if err := w.taskRepo.UpdateResult(ctx, task.ID, ai_model.AIStatusCompleted, "", &completedAt); err != nil {
		log.Printf("[AI-Worker-%d] Failed to mark task %d as completed: %v", workerID, task.ID, err)
		return
	}

	// Update file's AI status (aggregates all task statuses)
	if err := w.taskRepo.UpdateFileAIStatus(ctx, task.FileID); err != nil {
		log.Printf("[AI-Worker-%d] Failed to update file %d AI status: %v", workerID, task.FileID, err)
	}

	log.Printf("[AI-Worker-%d] Task %d completed successfully", workerID, task.ID)
}

func (w *Worker) failTask(ctx context.Context, task *ai_model.AIAnalysisTask, errMsg string) {
	// Increment retry count
	retryCount := task.RetryCount + 1
	if retryCount < task.MaxRetries {
		// Schedule for retry with backoff
		if err := w.taskRepo.IncrementRetry(ctx, task.ID, errMsg); err != nil {
			log.Printf("Failed to increment retry for task %d: %v", task.ID, err)
		}
		log.Printf("Task %d scheduled for retry %d/%d: %s", task.ID, retryCount, task.MaxRetries, errMsg)
	} else {
		// Max retries exceeded, mark as failed
		if err := w.taskRepo.UpdateStatus(ctx, task.ID, ai_model.AIStatusFailed, errMsg); err != nil {
			log.Printf("Failed to mark task %d as failed: %v", task.ID, err)
		}
		// Update file AI status too
		_ = w.taskRepo.UpdateFileAIStatus(ctx, task.FileID)
		log.Printf("Task %d permanently failed after %d retries: %s", task.ID, task.MaxRetries, errMsg)
	}
}
