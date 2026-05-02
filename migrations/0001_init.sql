-- NAS backend initial schema (PostgreSQL)

CREATE TABLE IF NOT EXISTS folders (
  id BIGSERIAL PRIMARY KEY,
  parent_id BIGINT NOT NULL,
  owner_id BIGINT NOT NULL,
  name VARCHAR(255) NOT NULL,
  created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
  updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
  CONSTRAINT uk_folders_owner_parent_name UNIQUE (owner_id, parent_id, name)
);

CREATE INDEX IF NOT EXISTS idx_folders_owner_parent ON folders(owner_id, parent_id);

CREATE TABLE IF NOT EXISTS files (
  id BIGSERIAL PRIMARY KEY,
  folder_id BIGINT NOT NULL,
  owner_id BIGINT NOT NULL,
  original_name VARCHAR(255) NOT NULL,
  object_name VARCHAR(1024) NOT NULL,
  size BIGINT NOT NULL DEFAULT 0,
  mime_type VARCHAR(255) NULL,
  etag VARCHAR(255) NULL,
  created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
  updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
  CONSTRAINT uk_files_owner_folder_original_name UNIQUE (owner_id, folder_id, original_name),
  CONSTRAINT fk_files_folder FOREIGN KEY (folder_id) REFERENCES folders(id) ON DELETE CASCADE
);

CREATE INDEX IF NOT EXISTS idx_files_owner_folder ON files(owner_id, folder_id);

