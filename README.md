# HH NAS 后端（Go + MVC + CRUD + MinIO）

本项目当前实现了文件夹上传接口：`POST /api/folders/upload`，并把文件内容存入 MinIO，把目录/文件元数据落库到数据库（gorm 自动建表）。

## 环境变量

必需：
- `PORT`（默认：8080）
- `DB_DSN`（例如：`postgres://user:pass@host:5432/dbname?sslmode=disable`）
- `DB_DRIVER`（当前实现默认使用 `postgres`，建议不改）
- `MINIO_ENDPOINT`（例如：`localhost:9000`）
- `MINIO_ACCESS_KEY`
- `MINIO_SECRET_KEY`
- `MINIO_BUCKET`（默认：`nas`）

可选：
- `MINIO_USE_SSL`（默认：`false`）
- `DEFAULT_OWNER_ID`（当请求未携带 `X-Owner-Id` 时使用）

## 文件夹上传接口

`POST /api/folders/upload`

multipart/form-data 字段：
- `parent_id`（可选，默认：`0`。0 表示创建到根目录下）
- `files`（必选之一；多文件上传）
  - 每个 part 的 `filename` 需要是“相对路径”，格式如：`myfolder/sub/a.txt`
  - 服务端会用 `filename` 解析目录树并生成 MinIO `objectName`
- `directories`（可选；JSON 字符串数组，用于创建空目录）
  - 例如：`["myfolder/sub/empty"]`

返回：
```json
{
  "code": 0,
  "message": "ok",
  "data": {
    "root_folder_id": 123,
    "uploaded_files": 10
  }
}
```

## 前端如何上传目录（关键：webkitRelativePath）

推荐做法：使用 `input[type=file]` 的 `webkitdirectory`（仅 Chromium/部分浏览器支持）。

示例（重点是 `formData.append('files', file, file.webkitRelativePath)`，第三个参数会被后端当作 multipart 的 `filename`）：

```javascript
const input = document.createElement('input');
input.type = 'file';
input.multiple = true;
input.webkitdirectory = true; // 或 input.directory = true;

input.onchange = async () => {
  const parentId = 0; // 目标父目录
  const formData = new FormData();
  formData.append('parent_id', String(parentId));

  for (const file of input.files) {
    // webkitRelativePath 类似：myfolder/sub/a.txt
    formData.append('files', file, file.webkitRelativePath);
  }

  // 若你需要创建“空目录”，可额外 append 一个 directories JSON 字符串
  // formData.append('directories', JSON.stringify(["myfolder/sub/empty"]));

  const resp = await fetch('/api/folders/upload', {
    method: 'POST',
    body: formData,
  });

  console.log(await resp.json());
};

input.click();
```

