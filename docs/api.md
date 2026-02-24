# API 接口文档

**Base URL：** `http://<host>:<port>`  
**数据格式：** JSON  
**认证方式：** 无（通过答题令牌防滥用）

---

## 目录

- [应用列表](#1-get-apiapps)
- [应用详情](#2-get-apiappsslug)
- [获取题目](#3-get-apiquestion)
- [提交答案](#4-post-apiverify)
- [文件列表（兼容旧接口）](#5-get-apifiles)
- [下载文件](#6-get-downloadfilename)
- [题目图片](#7-get-question_picfilename)
- [错误码一览](#错误码一览)
- [限速说明](#限速说明)

---

## 1. GET /api/apps

获取所有已配置应用的列表（轻量，不含 platforms 详情）。

### 响应示例

```json
{
  "apps": [
    {
      "slug":      "cardchess",
      "name":      "CardChessD",
      "abbr":      "CC",
      "icon":      "🃏",
      "tagline":   "策略卡牌游戏 · 本地客户端",
      "desc":      "CardChessD 客户端下载，支持 Android 与 Windows 平台。",
      "platforms": ["android", "windows"]
    }
  ]
}
```

### 字段说明

| 字段 | 类型 | 说明 |
|------|------|------|
| `slug` | string | 应用唯一标识，用于构造下载页 URL `/dl/<slug>` |
| `name` | string | 显示名称 |
| `abbr` | string | Logo 缩写 |
| `icon` | string | Emoji 图标 |
| `tagline` | string | 一句话副标题 |
| `desc` | string | 详细描述 |
| `platforms` | string[] | 支持的平台 key 列表 |

---

## 2. GET /api/apps/:slug

获取单个应用的完整信息，包含各平台的文件名、版本号、大小等。`size` 字段在配置留空时由服务端自动读取。

### 路径参数

| 参数 | 说明 |
|------|------|
| `slug` | 应用标识，如 `cardchess` |

### 响应示例

```json
{
  "slug":    "cardchess",
  "name":    "CardChessD",
  "abbr":    "CC",
  "icon":    "🃏",
  "tagline": "策略卡牌游戏 · 本地客户端",
  "desc":    "CardChessD 客户端下载，支持 Android 与 Windows 平台。",
  "platforms": {
    "android": {
      "label":   "Android",
      "cls":     "android",
      "icon":    "🤖",
      "file":    "cardchess/cardchess.apk",
      "ext":     "APK",
      "size":    "42.3 MB",
      "version": "1.0.0"
    },
    "windows": {
      "label":   "Windows",
      "cls":     "windows",
      "icon":    "🪟",
      "file":    "cardchess/cardchess.exe",
      "ext":     "EXE",
      "size":    "55.1 MB",
      "version": "1.0.0"
    }
  }
}
```

### 错误响应

| 状态码 | error | 说明 |
|--------|-------|------|
| 404 | `app_not_found` | slug 不存在 |

---

## 3. GET /api/question

获取一道随机题目，返回答题令牌。令牌有效期由配置的 `question.timeout_seconds` 决定（默认 10 秒）。

> **限速：** 默认每小时最多 30 次，见 `rate_limit.question_requests`。

### 响应示例

```json
{
  "question_token": "eyJ...",
  "specific":       "f(x) = 2x + 1",
  "specific_type":  "latex",
  "pic_url":        "/question_pic/abc.png",
  "question":       "当 x=3 时，f(x) = ___",
  "placeholder":    "请输入数字",
  "hint":           "代入计算即可",
  "expires_in":     10
}
```

### 字段说明

| 字段 | 类型 | 说明 |
|------|------|------|
| `question_token` | string | HMAC 签名令牌，提交答案时需携带 |
| `specific` | string | 公式/代码内容，为空则不显示 |
| `specific_type` | string | `latex` / `code` / `text`，决定渲染方式 |
| `pic_url` | string | 辅助图片 URL，为空则不显示 |
| `question` | string | 题目正文，`___` 表示填空处 |
| `placeholder` | string | 输入框 placeholder |
| `hint` | string | 提示文字 |
| `expires_in` | int | 令牌有效秒数 |

### 错误响应

| 状态码 | error | 说明 |
|--------|-------|------|
| 429 | `rate_limited` | 请求过于频繁 |
| 503 | `no_questions` | 题库为空 |

---

## 4. POST /api/verify

提交答案，验证通过后返回一次性下载令牌。

### 请求体

```json
{
  "question_token": "eyJ...",
  "answer":         "7",
  "filename":       "cardchess/cardchess.apk"
}
```

| 字段 | 必填 | 说明 |
|------|------|------|
| `question_token` | ✓ | 由 `/api/question` 返回的令牌 |
| `answer` | ✓ | 用户填写的答案（不区分大小写，自动去首尾空格） |
| `filename` | ✓ | 对应 platform 的 `file` 字段值 |

### 成功响应 `200`

```json
{
  "download_token": "dl_aBcDeFgH",
  "expires_in":     60
}
```

| 字段 | 说明 |
|------|------|
| `download_token` | 一次性下载令牌，有效期由 `download_token.expires_seconds` 控制 |
| `expires_in` | 有效秒数 |

### 错误响应

| 状态码 | error | 说明 |
|--------|-------|------|
| 400 | `token_expired` | 答题超时（`expires_in` 已过） |
| 400 | `wrong_answer` | 答案错误 |
| 400 | `file_not_found` | filename 不存在或路径非法 |
| 400 | `invalid_request` | 请求体缺少必填字段 |
| 429 | `rate_limit_exceeded` | 错误答题次数超限 |

---

## 5. GET /api/files

列出 `files_dir` 根目录下的文件（扁平列表，兼容旧版下载页）。

> 新版应用下载建议使用 `/api/apps` + `/api/apps/:slug`。

### 响应示例

```json
{
  "files": [
    {
      "name":        "cardchess.apk",
      "size":        44367282,
      "size_human":  "42.3 MB",
      "modified_at": "2026-02-20T08:00:00Z"
    }
  ]
}
```

---

## 6. GET /download/:filename?token=xxx

凭有效的下载令牌下载文件。令牌为一次性，消费后立即失效。

### 路径参数

| 参数 | 说明 |
|------|------|
| `filename` | URL 编码的文件路径，如 `cardchess%2Fcardchess.apk` |

### 查询参数

| 参数 | 必填 | 说明 |
|------|------|------|
| `token` | ✓ | `/api/verify` 返回的 `download_token` |

### 响应

成功时返回 `200` 并以 `application/octet-stream` 流式传输文件，同时设置：

```
Content-Disposition: attachment; filename="cardchess.apk"
Content-Length: <bytes>
X-Content-Type-Options: nosniff
```

### 错误响应

| 状态码 | error | 说明 |
|--------|-------|------|
| 401 | `missing_token` | 未携带 token |
| 401 | `invalid_token` | token 无效或已过期/消费 |
| 403 | `filename_mismatch` | filename 与 token 绑定的文件不符 |
| 400 | `invalid_filename` | 文件名含路径穿越字符 |
| 404 | `file_not_found` | 文件不存在 |
| 429 | `rate_limited` | 下载请求过于频繁 |

---

## 7. GET /question_pic/:filename

获取题目辅助图片（由 `/api/question` 返回的 `pic_url` 指向）。

- 响应头包含 `Cache-Control: public, max-age=86400`
- 路径穿越会返回 `403`

---

## 错误码一览

| error | 含义 |
|-------|------|
| `app_not_found` | 应用 slug 不存在 |
| `no_questions` | 题库为空 |
| `token_expired` | 答题令牌已过期 |
| `wrong_answer` | 答案错误 |
| `file_not_found` | 文件不存在 |
| `invalid_request` | 请求体格式错误 |
| `rate_limited` | 请求频率超限 |
| `rate_limit_exceeded` | 错误答题超限 |
| `invalid_token` | 下载令牌无效/已消费 |
| `filename_mismatch` | 文件名与令牌不匹配 |
| `invalid_filename` | 文件名非法（含路径穿越） |
| `internal_error` | 服务端内部错误 |

---

## 限速说明

限速规则均通过滑动窗口实现，配置位于 `config.json` 的 `rate_limit` 字段：

| 规则 | 配置键 | 默认值 | 触发接口 |
|------|--------|--------|----------|
| 获取题目 | `question_requests` | 30次/小时 | `GET /api/question` |
| 触发下载 | `download_requests` | 10次/小时 | `GET /download/:filename` |
| 错误答题 | `wrong_answer` | 5次/10分钟 | `POST /api/verify`（答错时计数） |

超出限制时返回 `429`，响应体包含 `retry_after`（秒）字段。
