package repository

import (
	"context"

	"hh_nas/internal/model"

	"gorm.io/gorm"
)

type FolderRepository struct {
	db *gorm.DB
}

func NewFolderRepository(db *gorm.DB) *FolderRepository {
	return &FolderRepository{db: db}
}

func (r *FolderRepository) WithTx(tx *gorm.DB) *gorm.DB {
	if tx != nil {
		return tx
	}
	return r.db
}

func (r *FolderRepository) FindByOwnerParentAndName(
	ctx context.Context,
	tx *gorm.DB,
	ownerID uint64,
	parentID uint64,
	name string,
) (*model.Folder, error) {
	db := r.WithTx(tx).WithContext(ctx)

	var f model.Folder
	err := db.Where("owner_id = ? AND parent_id = ? AND name = ?", ownerID, parentID, name).
		First(&f).Error
	if err != nil {
		if err == gorm.ErrRecordNotFound {
			return nil, nil
		}
		return nil, err
	}
	return &f, nil
}

func (r *FolderRepository) Create(
	ctx context.Context,
	tx *gorm.DB,
	folder *model.Folder,
) error {
	db := r.WithTx(tx).WithContext(ctx)
	return db.Create(folder).Error
}

