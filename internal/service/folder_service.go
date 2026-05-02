package service

import (
	"context"
	"fmt"
	"mime"
	"mime/multipart"
	"path"
	"strings"

	"hh_nas/internal/apperrors"
	"hh_nas/internal/model"
	"hh_nas/internal/repository"
	"hh_nas/internal/storage"

	"gorm.io/gorm"
)

type FolderService struct {
	db            *gorm.DB
	folderRepo   *repository.FolderRepository
	fileRepo     *repository.FileRepository
	minioStorage *storage.MinioStorage
}

func NewFolderService(
	db *gorm.DB,
	folderRepo *repository.FolderRepository,
	fileRepo *repository.FileRepository,
	minioStorage *storage.MinioStorage,
) *FolderService {
	return &FolderService{
		db:            db,
		folderRepo:   folderRepo,
		fileRepo:     fileRepo,
		minioStorage: minioStorage,
	}
}

type UploadFolderResponse struct {
	RootFolderID uint64   `json:"root_folder_id"`
	UploadedFiles int      `json:"uploaded_files"`
	FileIDs      []uint64 `json:"file_ids,omitempty"`
}

type uploadItem struct {
	fileHeader              *multipart.FileHeader
	originalName            string
	sanitizedRelativePath  string
	dirSegments             []string // folders under root
	folderID                uint64   // resolved in transaction
	objectName              string
}

func (s *FolderService) UploadFolder(
	ctx context.Context,
	ownerID uint64,
	parentID uint64,
	fileHeaders []*multipart.FileHeader,
	directoryPaths []string,
) (UploadFolderResponse, error) {
	var resp UploadFolderResponse

	if len(fileHeaders) == 0 && len(directoryPaths) == 0 {
		return resp, apperrors.NewBadRequest("missing_upload", "Provide files or directories to upload")
	}

	// Parse and validate all paths, also extract a single rootName.
	var rootName string
	parsedItems := make([]*uploadItem, 0, len(fileHeaders))
	for _, fh := range fileHeaders {
		if fh == nil {
			continue
		}
		rn, dirSegments, originalName, sanitized, err := ParseRelativeFilePath(fh.Filename)
		if err != nil {
			return resp, apperrors.NewBadRequest("invalid_path", fmt.Sprintf("Invalid file path %q: %v", fh.Filename, err))
		}
		if rootName == "" {
			rootName = rn
		} else if rn != rootName {
			return resp, apperrors.NewBadRequest("inconsistent_root", "All paths must share the same root directory name")
		}

		parsedItems = append(parsedItems, &uploadItem{
			fileHeader:             fh,
			originalName:           originalName,
			sanitizedRelativePath: sanitized,
			dirSegments:            dirSegments,
		})
	}

	for _, dp := range directoryPaths {
		if strings.TrimSpace(dp) == "" {
			continue
		}
		rn, _, _, err := func() (string, []string, string, error) {
			root, segs, sanitized, err := ParseRelativeDirPath(dp)
			return root, segs, sanitized, err
		}()
		if err != nil {
			return resp, apperrors.NewBadRequest("invalid_directory_path", fmt.Sprintf("Invalid directory path %q: %v", dp, err))
		}
		if rootName == "" {
			rootName = rn
		} else if rn != rootName {
			return resp, apperrors.NewBadRequest("inconsistent_root", "All paths must share the same root directory name")
		}
	}

	// Resolve root folder + subfolders + conflict checks in a DB transaction.

	// Cache: (parentID,name) => folderID, per request.
	cache := make(map[string]uint64)

	type dirPlan struct {
		dirSegments []string
	}
	dirPlans := make([]dirPlan, 0, len(directoryPaths))
	for _, dp := range directoryPaths {
		if strings.TrimSpace(dp) == "" {
			continue
		}
		_, segs, _, err := ParseRelativeDirPath(dp)
		if err != nil {
			// Already validated above; keep as defensive.
			return resp, apperrors.NewBadRequest("invalid_directory_path", fmt.Sprintf("Invalid directory path %q: %v", dp, err))
		}
		dirPlans = append(dirPlans, dirPlan{dirSegments: segs})
	}

	err := s.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		ensureFolder := func(ownerID uint64, parentID uint64, name string) (uint64, error) {
			key := fmt.Sprintf("%d:%d:%s", ownerID, parentID, name)
			if id, ok := cache[key]; ok {
				return id, nil
			}

			existing, err := s.folderRepo.FindByOwnerParentAndName(ctx, tx, ownerID, parentID, name)
			if err != nil {
				return 0, err
			}
			if existing != nil {
				cache[key] = existing.ID
				return existing.ID, nil
			}

			f := &model.Folder{
				ParentID: parentID,
				OwnerID:  ownerID,
				Name:     name,
			}
			if err := s.folderRepo.Create(ctx, tx, f); err != nil {
				return 0, err
			}
			cache[key] = f.ID
			return f.ID, nil
		}

		rootID, err := ensureFolder(ownerID, parentID, rootName)
		if err != nil {
			return err
		}

		// Create empty directories (and any intermediate directories).
		for _, dp := range dirPlans {
			cur := rootID
			for _, seg := range dp.dirSegments {
				nextID, err := ensureFolder(ownerID, cur, seg)
				if err != nil {
					return err
				}
				cur = nextID
			}
		}

		// Resolve file directories and check conflicts before uploading.
		for _, it := range parsedItems {
			cur := rootID
			for _, seg := range it.dirSegments {
				nextID, err := ensureFolder(ownerID, cur, seg)
				if err != nil {
					return err
				}
				cur = nextID
			}
			it.folderID = cur

			conflict, _, err := s.fileRepo.FindConflict(ctx, tx, ownerID, cur, it.originalName)
			if err != nil {
				return err
			}
			if conflict {
				return apperrors.NewConflict("file_conflict", fmt.Sprintf("File %q already exists", it.originalName))
			}
			it.objectName = GenerateObjectName(ownerID, it.sanitizedRelativePath)
		}

		resp.RootFolderID = rootID
		return nil
	})
	if err != nil {
		return resp, err
	}

	resp.FileIDs = make([]uint64, 0, len(parsedItems))

	// Upload to MinIO.
	uploadedObjects := make([]string, 0, len(parsedItems))
	fileObjects := make([]*model.FileObject, 0, len(parsedItems))

	for _, it := range parsedItems {
		f, err := it.fileHeader.Open()
		if err != nil {
			// Compensation: delete already-uploaded objects.
			for _, objName := range uploadedObjects {
				_ = s.minioStorage.RemoveObject(ctx, objName)
			}
			return resp, apperrors.NewInternal("minio_upload_failed", fmt.Sprintf("Failed to open uploaded file: %v", err))
		}

		contentType := it.fileHeader.Header.Get("Content-Type")
		if contentType == "" {
			// Best-effort fallback using extension.
			ext := strings.ToLower(path.Ext(it.originalName))
			if ext != "" {
				contentType = mime.TypeByExtension(ext)
			}
			if contentType == "" {
				contentType = "application/octet-stream"
			}
		}

		etag, putErr := s.minioStorage.PutObject(ctx, it.objectName, f, it.fileHeader.Size, contentType)
		_ = f.Close()
		if putErr != nil {
			for _, objName := range uploadedObjects {
				_ = s.minioStorage.RemoveObject(ctx, objName)
			}
			return resp, apperrors.NewInternal("minio_upload_failed", fmt.Sprintf("Failed to upload object %q: %v", it.objectName, putErr))
		}

		uploadedObjects = append(uploadedObjects, it.objectName)
		fileObjects = append(fileObjects, &model.FileObject{
			FolderID:     it.folderID,
			OwnerID:      ownerID,
			OriginalName: it.originalName,
			ObjectName:   it.objectName,
			Size:         it.fileHeader.Size,
			MimeType:     contentType,
			ETag:         etag,
		})
	}

	// Write DB records. If DB write fails, delete uploaded objects (compensation).
	if err := s.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		return s.fileRepo.CreateMany(ctx, tx, fileObjects)
	}); err != nil {
		for _, objName := range uploadedObjects {
			_ = s.minioStorage.RemoveObject(ctx, objName)
		}
		return resp, apperrors.NewInternal("db_write_failed", fmt.Sprintf("Failed to create file records: %v", err))
	}

	resp.UploadedFiles = len(parsedItems)
	for _, fo := range fileObjects {
		resp.FileIDs = append(resp.FileIDs, fo.ID)
	}
	return resp, nil
}

