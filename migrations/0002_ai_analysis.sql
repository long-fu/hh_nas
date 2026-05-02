-- NAS AI Analysis Module: Phase 1
-- 1. Extend files table with ai_status
-- 2. Create ai_analysis_tasks table
-- 3. Create ai_analysis_results table

-- 1. Extend files table with ai_status
ALTER TABLE files ADD COLUMN IF NOT EXISTS ai_status VARCHAR(20) NOT NULL DEFAULT 'pending';

-- 2. Create ai_analysis_tasks table (task queue)
CREATE TABLE IF NOT EXISTS ai_analysis_tasks (
  id BIGSERIAL PRIMARY KEY,
  file_id BIGINT NOT NULL REFERENCES files(id) ON DELETE CASCADE,
  analysis_type VARCHAR(30) NOT NULL,  -- image | ocr | transcription | classification
  status VARCHAR(20) NOT NULL DEFAULT 'pending',  -- pending | processing | completed | failed
  priority INT NOT NULL DEFAULT 0,
  error_message TEXT,
  retry_count INT NOT NULL DEFAULT 0,
  max_retries INT NOT NULL DEFAULT 3,
  scheduled_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
  started_at TIMESTAMPTZ,
  completed_at TIMESTAMPTZ,
  created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
  updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE INDEX IF NOT EXISTS idx_ai_tasks_file ON ai_analysis_tasks(file_id);
CREATE INDEX IF NOT EXISTS idx_ai_tasks_status ON ai_analysis_tasks(status);
CREATE INDEX IF NOT EXISTS idx_ai_tasks_scheduled ON ai_analysis_tasks(scheduled_at);
CREATE INDEX IF NOT EXISTS idx_ai_tasks_type ON ai_analysis_tasks(analysis_type);

-- 3. Create ai_analysis_results table (results storage)
CREATE TABLE IF NOT EXISTS ai_analysis_results (
  id BIGSERIAL PRIMARY KEY,
  task_id BIGINT NOT NULL REFERENCES ai_analysis_tasks(id) ON DELETE CASCADE,
  file_id BIGINT NOT NULL REFERENCES files(id) ON DELETE CASCADE,
  tags JSONB NOT NULL DEFAULT '[]',  -- [{"key": "scene", "value": "beach", "confidence": 0.95}]
  extracted_text TEXT,                -- OCR / transcription extracted text
  summary TEXT,                       -- content summary
  metadata JSONB NOT NULL DEFAULT '{}', -- extra metadata (face_count, languages, etc.)
  created_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE INDEX IF NOT EXISTS idx_ai_results_file ON ai_analysis_results(file_id);
CREATE INDEX IF NOT EXISTS idx_ai_results_task ON ai_analysis_results(task_id);
