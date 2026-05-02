package model

import (
	"time"
)

// Folder represents a directory in NAS.
// Root folder uses ParentID=0.
type Folder struct {
	ID        uint64 `gorm:"primaryKey"`
	ParentID  uint64 `gorm:"not null;index:idx_folders_owner_parent_name,priority:1;uniqueIndex:uk_folders_owner_parent_name"`
	OwnerID   uint64 `gorm:"not null;index:idx_folders_owner_parent_name,priority:2;uniqueIndex:uk_folders_owner_parent_name"`
	Name      string `gorm:"not null;type:varchar(255);index:idx_folders_owner_parent_name,priority:3;uniqueIndex:uk_folders_owner_parent_name"`
	CreatedAt time.Time
	UpdatedAt time.Time
}

type FileObject struct {
	ID           uint64 `gorm:"primaryKey"`
	FolderID    uint64 `gorm:"not null;index;uniqueIndex:uk_files_owner_folder_original_name"`
	OwnerID     uint64 `gorm:"not null;index;uniqueIndex:uk_files_owner_folder_original_name"`
	OriginalName string `gorm:"not null;type:varchar(255);uniqueIndex:uk_files_owner_folder_original_name"`
	ObjectName  string `gorm:"not null;type:varchar(1024);index"`
	Size         int64
	MimeType     string `gorm:"type:varchar(255)"`
	ETag         string `gorm:"type:varchar(255)"`
	AIStatus    string `gorm:"type:varchar(20);not null;default:'pending'"` // pending|analyzing|completed|failed
	CreatedAt    time.Time
	UpdatedAt    time.Time
}

// Unique constraint: same user, same folder, same original filename => conflict.
// (Hard delete schema for simplicity; no soft-delete.)
func (f *FileObject) TableName() string {
	return "files"
}

func (f *Folder) TableName() string {
	return "folders"
}

