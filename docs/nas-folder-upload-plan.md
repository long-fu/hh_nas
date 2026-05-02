---
name: nas-folder-upload
overview: 实现“文件夹上传”（multipart 携带相对路径）与 MinIO 目录前缀存储的后端 API，符合 MVC 分层与 CRUD 设计。
todos:
  - id: init-go-module
    content: 初始化 Go 工程骨架与依赖（gin/gorm/minio-go/validator 等）
    status: completed
  - id: db-models-migrations
    content: 实现 `Folder`/`FileObject` gorm models，并添加必要索引与唯一约束
    status: completed
  - id: minio-storage
    content: 封装 MinIO：上传 `PutObject`、删除 `RemoveObject`；实现 object_name=目录前缀策略
    status: completed
  - id: folder-upload-controller
    content: 实现 `POST /api/folders/upload` controller：解析 multipart（files + 可选 directories）
    status: completed
  - id: folder-upload-service
    content: 实现 service：相对路径清洗、创建目录树（空目录来自 directories 参数）、冲突检测与 MinIO 上传
    status: completed
  - id: db-consistency-compensation
    content: 实现一致性补偿：DB 写失败时删除刚上传的 MinIO 对象；统一错误响应
    status: completed
  - id: tests-path-parsing
    content: 补齐单元测试：相对路径解析、安全校验、object_name 生成、目录树构建
    status: completed
  - id: docs-upload-format
    content: 补充文档：前端如何用 `webkitRelativePath` 作为 multipart 的 filename 传给后端
    status: completed
isProject: false
---

## 计划概览

本计划实现一个 Go 后端（gin + gorm），提供文件夹上传接口：前端用 `multipart/form-data` 上传多个文件，并把每个文件的 `filename` 设为其相对路径（如 `myfolder/sub/a.txt`）。后端在数据库中创建对应目录结构（包含空目录的能力：当客户端额外提交目录清单时），并把文件内容存到 MinIO，MinIO 的 `object_name/key` 使用目录前缀保留文件夹结构。

## 数据流（核心）

```mermaid
flowchart LR
  U[Client] -->|multipart files: filename=relativePath| C[Controller]
  C --> S[Service]
  S --> DB[(Postgres/SQLite)]
  S --> MINIO[MinIO]
  S --> R[JSON Response]
```

## 接口定义（本计划核心）

- `POST /api/folders/upload`
  - `multipart/form-data` parts：
    - `parent_id`（form field，目标父目录 ID；根目录可用 0 或空）
    - `files`（多文件；每个文件的 `filename` 为相对路径，如 `myfolder/sub/a.txt`）
    - （可选）`directories`（form field，JSON 字符串数组；用于创建空目录；例如 `["myfolder/sub/empty"]`）
  - 返回：创建的根目录信息（`root_folder_id`）与处理结果摘要

## 实现策略（符合你的选择）

- MinIO “存储也是文件夹”：
  - `object_name = owner_id + "/" + sanitizedRelativePath`（保留目录前缀）
- 空目录保留：
  - 仅靠 multipart 文件列表无法推断空目录
  - 因此提供可选 `directories` 参数；当客户端提交目录路径清单时，后端会创建 `folders` 记录
- 同目录同名文件冲突：
  - 采用拒绝覆盖策略：若存在相同 `owner_id + folder_id + original_name` 的文件记录，返回 `409 Conflict`

## 一致性与事务

- 为避免 MinIO 产生脏对象：

  1. 先解析所有文件路径，计算目标目录路径树
  2. 在数据库内完成“目录创建 + 冲突检测”（必要时用事务/批量 upsert）
  3. 若无冲突，再上传 MinIO 对象
  4. 上传成功后写入 `files` 表；若写 DB 失败则补偿删除刚上传的 MinIO 对象

## 代码结构（新建）

- [`cmd/server/main.go`](cmd/server/main.go)：启动 gin server
- [`internal/config/config.go`](internal/config/config.go)：读取环境变量（DB/MinIO 配置）
- [`internal/http/router.go`](internal/http/router.go)：路由定义
- [`internal/http/controller/folder_upload_controller.go`](internal/http/controller/folder_upload_controller.go)：`/api/folders/upload`
- [`internal/service/folder_service.go`](internal/service/folder_service.go)：业务编排（解析路径、ensureFolder、冲突检测、MinIO 上传、写 files 记录）
- [`internal/repository/folder_repository.go`](internal/repository/folder_repository.go)：folders CRUD/查重
- [`internal/repository/file_repository.go`](internal/repository/file_repository.go)：files CRUD/查重（unique 约束）
- [`internal/storage/minio_storage.go`](internal/storage/minio_storage.go)：MinIO 封装（PutObject/RemoveObject）
- [`internal/model/models.go`](internal/model/models.go)：gorm model（Folder、FileObject）与索引
- [`internal/middleware/request_id.go`](internal/middleware/request_id.go)：可选（trace_id）
- [`migrations/*`](migrations/*)：表结构迁移（或先用 gorm AutoMigrate）

## 路径解析与安全（必须）

- 把 `filename` 中的 `\\` 统一为 `/`
- 禁止：以 `/` 开头、包含 `..` 段、出现空段（`//`）
- 相对路径分割：
  - `segments[0..n-2]` => 目录段（创建 folders）
  - `segments[n-1]` => 文件名（写 files.original_name）

## 里程碑任务（Todos）

1. `go` 工程骨架与依赖初始化（gin/gorm/minio-go 等）
2. 建表与唯一约束：`folders`、`files`（强制同目录同名冲突）
3. MinIO storage 封装：`PutObject` 与补偿删除接口
4. 实现 `POST /api/folders/upload`：multipart 多文件解析、directories 可选处理
5. Service 层：ensureFolder（含递归创建与缓存）、冲突检测、上传与写 DB
6. 错误码与统一响应体：参数错误 `400`、冲突 `409`、存储/DB `500`
7. 单测：相对路径解析/清洗、object_name 生成、目录树构建

8.（可选）README：给出前端 multipart 组装方式与 curl/示例