package main

import (
	"context"
	"log"
	"os"
	"os/signal"
	"syscall"

	aic "hh_nas/internal/ai/controller"
	aimodel "hh_nas/internal/ai/model"
	aiworker "hh_nas/internal/ai/worker"
	aiprov "hh_nas/internal/ai/provider"
	airegistry "hh_nas/internal/ai/provider"
	airepo "hh_nas/internal/ai/repository"
	aisvc "hh_nas/internal/ai/service"
	"hh_nas/internal/config"
	"hh_nas/internal/model"
	"hh_nas/internal/repository"
	"hh_nas/internal/service"
	"hh_nas/internal/storage"

	apihttp "hh_nas/internal/http"

	"gorm.io/driver/postgres"
	"gorm.io/gorm"
)

func main() {
	cfg, err := config.LoadFromEnv()
	if err != nil {
		log.Fatalf("config error: %v", err)
	}

	db, err := gorm.Open(postgres.Open(cfg.DBDSN), &gorm.Config{})
	if err != nil {
		log.Fatalf("db connect error: %v", err)
	}

	// Auto migrate all models
	if err := db.AutoMigrate(
		&model.Folder{},
		&model.FileObject{},
		&aimodel.AIAnalysisTask{},
		&aimodel.AIAnalysisResult{},
	); err != nil {
		log.Fatalf("db migrate error: %v", err)
	}

	minioStorage, err := storage.NewMinioStorage(cfg)
	if err != nil {
		log.Fatalf("minio init error: %v", err)
	}

	folderRepo := repository.NewFolderRepository(db)
	fileRepo := repository.NewFileRepository(db)
	folderSvc := service.NewFolderService(db, folderRepo, fileRepo, minioStorage)

	// AI infrastructure
	taskRepo := airepo.NewAITaskRepository(db)
	resultRepo := airepo.NewAIResultRepository(db)

	registry := airegistry.NewProviderRegistry()
	// Providers will be registered here (see Phase 3)
	RegisterAIProviders(registry, cfg)

	aiSvc := aisvc.NewAIService(db, taskRepo, resultRepo, fileRepo, registry, minioStorage)
	aiCtrl := aic.NewAIController(aiSvc)

	// Start AI worker pool
	ctx, cancel := context.WithCancel(context.Background())
	worker := aiworker.NewWorker(taskRepo, resultRepo, fileRepo, registry, minioStorage, cfg.AIWorkerConcurrency)
	worker.Start(ctx)

	router := apihttp.NewRouter(cfg, folderSvc, aiSvc, aiCtrl)

	// Graceful shutdown
	go func() {
		sigCh := make(chan os.Signal, 1)
		signal.Notify(sigCh, syscall.SIGINT, syscall.SIGTERM)
		<-sigCh
		log.Println("Shutting down...")
		cancel()
		worker.Stop()
		os.Exit(0)
	}()

	addr := ":" + cfg.ServerPort
	log.Printf("server listening on %s", addr)
	if err := router.Run(addr); err != nil {
		log.Fatalf("server run error: %v", err)
	}
}

// RegisterAIProviders registers all AI providers (called in Phase 3)
func RegisterAIProviders(registry *airegistry.ProviderRegistry, cfg config.Config) {
	// Classification provider (always available, no external API needed)
	classProv := aiprov.NewClassificationProvider()
	registry.Register(classProv)

	// Vision provider (OpenAI API or local model)
	visionProv := aiprov.NewVisionProvider(&cfg)
	registry.Register(visionProv)

	// OCR provider (Tesseract or cloud)
	ocrProv := aiprov.NewOCRProvider(&cfg)
	registry.Register(ocrProv)

	// Transcription provider (Whisper API or local)
	transProv := aiprov.NewTranscriptionProvider(&cfg)
	registry.Register(transProv)
}
