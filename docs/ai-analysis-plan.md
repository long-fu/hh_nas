---
name: ai-analysis
overview: NAS 文件 AI 分析模块：图片/视频识别、文档 OCR、音视频转录、文件智能分类
todos:
  - id: ai-db-models
    content: "扩展数据模型：ai_analysis_tasks 表、ai_analysis_results 表、files 表增加 ai_status 字段"
    status: pending
  - id: ai-provider-interface
    content: "设计 AI Provider 接口：支持多种后端（本地模型 / OpenAI / Claude）"
    status: pending
  - id: ai-service
    content: "实现 AI Service：分析任务调度、结果写入、状态管理"
    status: pending
  - id: ai-controller-api
    content: "实现 API 接口：手动触发分析、查询分析结果"
    status: pending
  - id: ai-auto-trigger
    content: "在文件上传后自动触发 AI 分析（上传流程集成）"
    status: pending
  - id: ai-background-worker
    content: "实现后台 Worker：异步消费分析任务队列"
    status: pending
  - id: ai-image-analysis
    content: "实现图片/视频 AI 分析（场景、物体、人脸识别 → 打标签）"
    status: pending
  - id: ai-ocr
    content: "实现文档 OCR 分析（PDF/图片文字提取）"
    status: pending
  - id: ai-transcription
    content: "实现音视频转录（语音→文字）"
    status: pending
  - id: ai-classification
    content: "实现文件智能分类（按内容类型打标签）"
    status: pending
isProject: false
---

## 模块概览

AI 分析模块为 NAS 系统提供四大能力：
1. **图片/视频 AI 识别** — 场景、物体、人脸检测，自动打标签
2. **文档 OCR** — PDF/图片文字提取
3. **音视频转录** — 语音转文字、内容摘要
4. **文件智能分类** — 按内容类型自动归类（风景/人物/文档/代码等）

## 架构设计

```
┌──────────────────────────────────────────────────────────────────┐
│                         NAS AI 分析模块                           │
├──────────────────────────────────────────────────────────────────┤
│  ┌─────────────┐    ┌─────────────┐    ┌─────────────────────┐ │
│  │ 文件上传触发 │    │  手动 API   │    │   后台 Worker        │ │
│  └──────┬──────┘    └──────┬──────┘    │  ┌─────────────────┐ │ │
│         │                 │           │  │  Task Consumer  │ │ │
│         ▼                 ▼           │  │  (并行度可配)    │ │ │
│  ┌──────────────────────────────────┐  │  └────────┬────────┘ │ │
│  │         AI Service               │  │           ▼          │ │
│  │  · 任务分发   · 状态管理           │  │  ┌─────────────────┐ │ │
│  │  · 结果写入   · 错误重试           │  │  │  AI Providers   │ │ │
│  └──────────────┬───────────────────┘  │  │  · Vision       │ │ │
│                 │                     │  │  · OCR          │ │ │
│                 ▼                     │  │  · Transcription│ │ │
│  ┌──────────────────────────────┐     │  │  · Classifier   │ │ │
│  │   ai_analysis_tasks (队列)    │     │  └─────────────────┘ │ │
│  └──────────────────────────────┘     │                     │ │
│  ┌──────────────────────────────┐     │                     │ │
│  │  ai_analysis_results (结果)  │     │                     │ │
│  └──────────────────────────────┘     │                     │ │
└──────────────────────────────────────────────────────────────────┘
```

## 数据模型

### 扩展 `files` 表（ai_status 字段）

```sql
ALTER TABLE files ADD COLUMN ai_status VARCHAR(20) NOT NULL DEFAULT 'pending';
-- pending | analyzing | completed | failed
```

### 新表：`ai_analysis_tasks`（任务队列）

```sql
CREATE TABLE IF NOT EXISTS ai_analysis_tasks (
  id BIGSERIAL PRIMARY KEY,
  file_id BIGINT NOT NULL REFERENCES files(id) ON DELETE CASCADE,
  analysis_type VARCHAR(30) NOT NULL,  -- image | ocr | transcription | classification
  status VARCHAR(20) NOT NULL DEFAULT 'pending',  -- pending | processing | completed | failed
  priority INT NOT NULL DEFAULT 0,
  error_message TEXT,
  scheduled_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
  started_at TIMESTAMPTZ,
  completed_at TIMESTAMPTZ,
  created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
  updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE INDEX idx_ai_tasks_file ON ai_analysis_tasks(file_id);
CREATE INDEX idx_ai_tasks_status ON ai_analysis_tasks(status);
CREATE INDEX idx_ai_tasks_scheduled ON ai_analysis_tasks(scheduled_at);
```

### 新表：`ai_analysis_results`（分析结果）

```sql
CREATE TABLE IF NOT EXISTS ai_analysis_results (
  id BIGSERIAL PRIMARY KEY,
  task_id BIGINT NOT NULL REFERENCES ai_analysis_tasks(id) ON DELETE CASCADE,
  file_id BIGINT NOT NULL REFERENCES files(id) ON DELETE CASCADE,
  tags JSONB NOT NULL DEFAULT '[]',  -- [{"key": "scene", "value": "beach"}, {"key": "object", "value": "person"}]
  extracted_text TEXT,                -- OCR/转录 提取的文字
  summary TEXT,                       -- 内容摘要
  metadata JSONB NOT NULL DEFAULT '{}', -- 额外元数据（人脸数量、识别物体列表等）
  created_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE INDEX idx_ai_results_file ON ai_analysis_results(file_id);
```

## 分析类型详解

### 1. 图片/视频 AI 分析（image）

输入：图片/视频文件（jpeg, png, gif, mp4, mov 等）
处理：
- 调用视觉 AI（Vision API / 本地模型）
- 检测场景： beach, mountain, city, indoor 等
- 检测物体： person, car, dog, cat 等
- 人脸检测：数量、年龄、性别（可选）
输出：
```json
{
  "tags": [
    {"key": "scene", "value": "beach", "confidence": 0.95},
    {"key": "object", "value": "person", "confidence": 0.99},
    {"key": "object", "value": "dog", "confidence": 0.87}
  ],
  "metadata": {
    "faces_detected": 1,
    "image_width": 1920,
    "image_height": 1080
  }
}
```

### 2. 文档 OCR 分析（ocr）

输入：PDF、图片文件（pdf, jpeg, png, tiff 等）
处理：
- 文字区域检测
- 调用 OCR 引擎（Tesseract / Google Vision OCR）
- 文字识别
输出：
```json
{
  "tags": [
    {"key": "language", "value": "zh-CN", "confidence": 0.98},
    {"key": "document_type", "value": "invoice", "confidence": 0.85}
  ],
  "extracted_text": "发票\n日期：2024-01-01\n金额：¥1000.00",
  "metadata": {
    "page_count": 1,
    "languages_detected": ["zh-CN"]
  }
}
```

### 3. 音视频转录（transcription）

输入：音频/视频文件（mp3, wav, mp4, mov 等）
处理：
- 音频提取
- 调用语音识别（Whisper / Google Speech-to-Text）
- 可选：说话人分离
输出：
```json
{
  "tags": [
    {"key": "language", "value": "zh-CN", "confidence": 0.97},
    {"key": "has_subtitles", "value": "true", "confidence": 1.0}
  ],
  "extracted_text": "这是视频中说话的文字内容...",
  "summary": "一段关于项目进展的会议记录，主要讨论了...",
  "metadata": {
    "duration_seconds": 120,
    "speaker_count": 2
  }
}
```

### 4. 文件智能分类（classification）

输入：任意文件
处理：
- 分析文件内容/元数据
- 结合多个维度：文件类型、目录路径、实际内容
- 输出分类标签
输出：
```json
{
  "tags": [
    {"key": "category", "value": "photo", "confidence": 0.95},
    {"key": "category", "value": "vacation", "confidence": 0.78},
    {"key": "category", "value": "family", "confidence": 0.65}
  ]
}
```

## AI Provider 接口设计

```go
// AI Provider 接口，所有 AI 分析器实现此接口
type AIProvider interface {
    // 分析类型标识
    Type() AnalysisType  // image | ocr | transcription | classification

    // 是否支持此文件类型
    Supports(mimeType string) bool

    // 执行分析
    Analyze(ctx context.Context, file *FileObject, reader io.Reader) (*AnalysisResult, error)
}

// 分析结果
type AnalysisResult struct {
    Tags          []Tag       // 标签列表
    ExtractedText string      // 提取的文字（OCR/转录用）
    Summary       string      // 内容摘要
    Metadata      interface{} // 额外元数据
}

// 标签
type Tag struct {
    Key         string   `json:"key"`
    Value       string   `json:"value"`
    Confidence  float64  `json:"confidence"`
}
```

## API 接口

### 手动触发分析

```
POST /api/files/{file_id}/analyze
```

Body:
```json
{
  "types": ["image", "ocr"],  // 可选分析类型，默认全部
  "priority": 1               // 可选优先级，默认 0
}
```

Response:
```json
{
  "code": 0,
  "message": "ok",
  "data": {
    "task_ids": [1, 2]
  }
}
```

### 查询分析状态

```
GET /api/files/{file_id}/analyze
```

Response:
```json
{
  "code": 0,
  "message": "ok",
  "data": {
    "file_id": 123,
    "ai_status": "completed",
    "results": {
      "image": {
        "status": "completed",
        "tags": [
          {"key": "scene", "value": "beach", "confidence": 0.95}
        ]
      },
      "ocr": {
        "status": "completed",
        "extracted_text": "发票\n日期：2024-01-01"
      }
    }
  }
}
```

### 批量触发分析

```
POST /api/analyze/batch
```

Body:
```json
{
  "file_ids": [1, 2, 3],
  "types": ["image"]
}
```

## 代码结构

```
internal/
├── ai/
│   ├── model/
│   │   ├── analysis_task.go       # AI 任务 model
│   │   └── analysis_result.go     # AI 结果 model
│   ├── provider/
│   │   ├── provider.go            # Provider 接口定义
│   │   ├── vision_provider.go     # 图片/视频分析（可对接 OpenAI Vision / 本地模型）
│   │   ├── ocr_provider.go        # OCR 分析（Tesseract / Google Vision OCR）
│   │   ├── transcription_provider.go  # 音视频转录（Whisper / Google Speech）
│   │   └── classification_provider.go # 智能分类
│   ├── repository/
│   │   ├── task_repository.go     # 任务 CRUD
│   │   └── result_repository.go    # 结果 CRUD
│   ├── service/
│   │   └── ai_service.go          # 核心服务：任务分发、状态管理
│   ├── worker/
│   │   └── worker.go              # 后台 Worker：消费任务队列
│   └── controller/
│       └── ai_controller.go       # API 控制器
```

## 实现策略

### Phase 1：基础设施
1. 扩展 `files` 表 + 新建 `ai_analysis_tasks` + `ai_analysis_results` 表
2. 实现 `AIProvider` 接口框架
3. 实现 `AIService` 核心服务

### Phase 2：API + 自动触发
1. 实现 `/api/files/{id}/analyze` 接口
2. 在 `FolderService.UploadFolder()` 成功后，自动创建 AI 任务

### Phase 3：AI Providers
1. **Classification Provider**（最简单，先做）
   - 基于文件 MIME 类型 + 目录路径规则判断
2. **Vision Provider**
   - 支持 OpenAI GPT-4 Vision API（可切换本地模型）
3. **OCR Provider**
   - 支持 Tesseract OCR（本地）
4. **Transcription Provider**
   - 支持 Whisper API / 本地 Whisper 模型

### Phase 4：后台 Worker
1. 实现 Worker：轮询 `ai_analysis_tasks` 队列
2. 支持并行度配置（`AI_WORKER_CONCURRENCY`）
3. 失败重试机制（最大 3 次）

## 环境变量（新增）

```bash
# AI 分析配置
AI_ENABLED=true
AI_WORKER_CONCURRENCY=2
AI_AUTO_ANALYZE_ON_UPLOAD=true

# OpenAI（用于 Vision / 分类）
OPENAI_API_KEY=sk-...
OPENAI_API_BASE=https://api.openai.com/v1

# Whisper（用于转录）
WHISPER_API_KEY=
WHISPER_MODEL=whisper-1

# Tesseract（用于 OCR，可选本地）
TESSERACT_CMD=tesseract
```

## 文件上传自动触发流程

```
上传完成
    │
    ▼
FolderService 返回 UploadFolderResponse
    │
    ├─→ 自动创建 AI 任务（根据文件类型决定分析类型）
    │   image/jpeg, image/png, image/gif → image 分析
    │   application/pdf, image/tiff      → ocr 分析
    │   audio/*, video/*                → transcription 分析
    │   *                                 → classification 分析
    │
    ▼
Worker 消费任务 → 调用 AI Provider → 写入结果 → 更新 ai_status
```
