package repository

import (
	"context"

	"hh_nas/internal/model"

	"gorm.io/gorm"
)

type FileRepository struct {
	db *gorm.DB
}

func NewFileRepository(db *gorm.DB) *FileRepository {
	return &FileRepository{db: db}
}

func (r *FileRepository) WithTx(tx *gorm.DB) *gorm.DB {
	if tx != nil {
		return tx
	}
	return r.db
}

func (r *FileRepository) FindConflict(
	ctx context.Context,
	tx *gorm.DB,
	ownerID uint64,
	folderID uint64,
	originalName string,
) (bool, uint64, error) {
	db := r.WithTx(tx).WithContext(ctx)

	var f model.FileObject
	err := db.Where(
		"owner_id = ? AND folder_id = ? AND original_name = ?",
		ownerID,
		folderID,
		originalName,
	).First(&f).Error

	if err != nil {
		if err == gorm.ErrRecordNotFound {
			return false, 0, nil
		}
		return false, 0, err
	}

	return true, f.ID, nil
}

func (r *FileRepository) FindByID(ctx context.Context, id uint64) (*model.FileObject, error) {
	var f model.FileObject
	err := r.db.WithContext(ctx).First(&f, id).Error
	if err != nil {
		if err == gorm.ErrRecordNotFound {
			return nil, nil
		}
		return nil, err
	}
	return &f, nil
}

func (r *FileRepository) CreateMany(
	ctx context.Context,
	tx *gorm.DB,
	files []*model.FileObject,
) error {
	db := r.WithTx(tx).WithContext(ctx)
	if len(files) == 0 {
		return nil
	}
	return db.Create(files).Error
}

