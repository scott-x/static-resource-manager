# 🖼️ 静态资源管理系统

带 Web UI 的图片管理平台，支持文件夹分类、API Key 认证和完整的 RESTful API。

## 功能特性

- 🔐 登录认证（Session / API Key）
- 📤 图片上传（Web UI / API）
- 📁 文件夹分类管理
- 🔍 图片预览和 Lightbox
- 📊 数据统计仪表盘
- 📝 登录日志记录
- 🔑 多 API Key 管理（可命名）
- 🔄 图片移动（跨文件夹）
- 📄 分页 + 多维度排序
- 🔗 自定义 BaseURL

## 快速启动

```bash
cd static-resource-manager

# 编译
go build -o srm .

# 启动（必填：管理员密码）
export ADMIN_PASSWORD="your-password"
./srm
```

访问 http://localhost:10097

## 环境变量

| 变量 | 默认值 | 说明 |
|------|--------|------|
| `PORT` | 10097 | 服务端口 |
| `UPLOAD_DIR` | ./uploads | 上传文件存储目录 |
| `DB_PATH` | ./data/resources.json | 资源数据库路径 |
| `AUTH_DB_PATH` | ./data/auth.json | 认证数据库路径 |
| `ADMIN_PASSWORD` | - | **必填** 管理员密码 |
| `BASE_URL` | (自动获取) | 图片链接基础域名 |
| `API_KEYS` | - | 预置 API Keys（逗号分隔）|

## API 文档

所有 API 支持两种认证方式：

### 认证方式

**1. Session Token（Web UI 登录获取）**
```bash
curl -H "Authorization: Session YOUR_SESSION_TOKEN" ...
```

**2. API Key（适合程序调用）**
```bash
curl -H "Authorization: YOUR_API_KEY" ...
```

---

### 📤 上传图片

```bash
# 使用 API Key
curl -X POST http://localhost:10097/api/upload \
  -H "Authorization: YOUR_API_KEY" \
  -F "file=@/path/to/image.jpg"

# 使用 Session Token
curl -X POST http://localhost:10097/api/upload \
  -H "Authorization: Session YOUR_TOKEN" \
  -F "file=@/path/to/image.jpg"

# 上传到指定文件夹
curl -X POST http://localhost:10097/api/upload \
  -H "Authorization: YOUR_API_KEY" \
  -F "file=@image.jpg" \
  -F "folder=FOLDER_ID"
```

**响应：**
```json
{
  "id": "abc123...",
  "name": "image.jpg",
  "url": "/uploads/abc123....jpg",
  "size": 102400,
  "mimeType": "image/jpeg",
  "ext": ".jpg",
  "folder": ""
}
```

---

### 📋 图片管理

```bash
# 获取图片列表（支持分页和排序）
curl http://localhost:10097/api/resources \
  -H "Authorization: YOUR_API_KEY"

# 按文件夹筛选
curl "http://localhost:10097/api/resources?folder=FOLDER_ID" \
  -H "Authorization: YOUR_API_KEY"

# 排序（sort: name/size/created_at, order: asc/desc）
curl "http://localhost:10097/api/resources?sort=size&order=desc" \
  -H "Authorization: YOUR_API_KEY"

# 分页（每页50张）
curl "http://localhost:10097/api/resources?page=2&limit=50" \
  -H "Authorization: YOUR_API_KEY"

# 移动图片到文件夹
curl -X POST http://localhost:10097/api/resources/IMAGE_ID/move \
  -H "Authorization: YOUR_API_KEY" \
  -H "Content-Type: application/json" \
  -d '{"folder":"FOLDER_ID"}'

# 删除图片
curl -X DELETE http://localhost:10097/api/resources/IMAGE_ID \
  -H "Authorization: YOUR_API_KEY"
```

---

### 📁 文件夹管理

```bash
# 获取文件夹列表
curl http://localhost:10097/api/folders \
  -H "Authorization: YOUR_API_KEY"

# 创建文件夹（需要 Session）
curl -X POST http://localhost:10097/admin/folders \
  -H "Authorization: Session YOUR_TOKEN" \
  -H "Content-Type: application/json" \
  -d '{"name":"风景"}'

# 删除文件夹（图片会移到根目录）
curl -X DELETE http://localhost:10097/admin/folders/FOLDER_ID \
  -H "Authorization: Session YOUR_TOKEN"
```

---

### 🔑 API Key 管理（需要 Session）

```bash
# 获取所有 API Keys
curl http://localhost:10097/admin/keys \
  -H "Authorization: Session YOUR_TOKEN"

# 生成新的 API Key
curl -X POST http://localhost:10097/admin/keys \
  -H "Authorization: Session YOUR_TOKEN" \
  -H "Content-Type: application/json" \
  -d '{"name":"生产环境"}'

# 删除 API Key
curl -X DELETE http://localhost:10097/admin/keys \
  -H "Authorization: Session YOUR_TOKEN" \
  -H "Content-Type: application/json" \
  -d '{"key":"API_KEY_VALUE"}'
```

---

### 🔐 认证接口

```bash
# 登录
curl -X POST http://localhost:10097/api/login \
  -H "Content-Type: application/json" \
  -d '{"password":"your-password"}'

# 响应包含 token 和过期时间
# {"token":"...", "expires":1234567890, "message":"login success"}

# 登出
curl -X POST http://localhost:10097/api/logout \
  -H "Authorization: Session YOUR_TOKEN"

# 检查认证状态
curl http://localhost:10097/api/auth/status
```

---

### ⚙️ 设置（需要 Session）

```bash
# 获取/设置 Base URL（图片链接域名）
curl http://localhost:10097/admin/baseurl \
  -H "Authorization: Session YOUR_TOKEN"

curl -X POST http://localhost:10097/admin/baseurl \
  -H "Authorization: Session YOUR_TOKEN" \
  -H "Content-Type: application/json" \
  -d '{"baseurl":"https://cdn.example.com"}'

# 修改密码
curl -X POST http://localhost:10097/admin/password \
  -H "Authorization: Session YOUR_TOKEN" \
  -H "Content-Type: application/json" \
  -d '{"old_password":"old","new_password":"new"}'
```

---

### 📊 统计（需要 Session）

```bash
# 获取统计数据
curl http://localhost:10097/admin/stats \
  -H "Authorization: Session YOUR_TOKEN"

# 响应
# {
#   "total_images": 100,
#   "total_size": 52428800,
#   "login_count": 50,
#   "active_sessions": 3
# }

# 获取登录历史
curl http://localhost:10097/admin/login-history \
  -H "Authorization: Session YOUR_TOKEN"
```

---

## Python 调用示例

```python
import requests

API_KEY = "your-api-key"
BASE_URL = "https://your-domain.com"

# 上传图片
def upload_image(file_path, folder=None):
    url = f"{BASE_URL}/api/upload"
    with open(file_path, 'rb') as f:
        files = {'file': f}
        data = {'folder': folder} if folder else {}
        resp = requests.post(url, files=files, data=data,
                           headers={'Authorization': API_KEY})
    return resp.json()

# 获取图片列表
def list_images(page=1, sort='created_at', order='desc'):
    url = f"{BASE_URL}/api/resources"
    params = {'page': page, 'sort': sort, 'order': order}
    resp = requests.get(url, params=params,
                        headers={'Authorization': API_KEY})
    return resp.json()

# 移动图片
def move_image(image_id, folder_id):
    url = f"{BASE_URL}/api/resources/{image_id}/move"
    resp = requests.post(url, json={'folder': folder_id},
                        headers={'Authorization': API_KEY})
    return resp.json()

# 删除图片
def delete_image(image_id):
    url = f"{BASE_URL}/api/resources/{image_id}"
    resp = requests.delete(url, headers={'Authorization': API_KEY})
    return resp.json()
```

## 目录结构

```
.
├── main.go              # 入口文件
├── go.mod / go.sum      # Go 依赖
├── srm                  # 编译好的二进制
├── static/
│   └── index.html       # Web UI
├── internal/
│   ├── config/          # 配置管理
│   ├── handler/         # API 处理器
│   ├── middleware/      # 认证中间件
│   └── storage/         # 数据存储
├── uploads/             # 上传文件目录
└── data/                # 数据库目录
    ├── auth.json         # 认证数据
    └── resources.json   # 资源元数据
```

## 部署注意

1. **线上部署务必设置 `ADMIN_PASSWORD` 环境变量**
2. **建议启用 HTTPS**（生产环境）
3. **API Key 适合程序调用**，Session 适合 Web UI
4. **定期备份 `data/` 目录**

## 许可证

MIT
