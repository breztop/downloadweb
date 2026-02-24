# 新增应用指南

本文档说明如何在下载中心新增一个可下载的应用。整个流程只需修改 **一个配置文件** 并放置安装包，无需改动任何代码。

---

## 流程概览

```
1. 准备安装包文件
       ↓
2. 按规则放置到 download_file/<slug>/ 目录
       ↓
3. 在 config.json 的 apps 数组中追加一条记录
       ↓
4. 重启服务（或发送 SIGHUP 热重载题库）
       ↓
完成 ✓
```

---

## 第一步：准备安装包

将各平台安装包按如下命名规则放入对应目录：

```
download_file/
└── <slug>/
    ├── <slug>.apk        # Android
    ├── <slug>.exe        # Windows（或 <slug>-setup.exe）
    ├── <slug>.dmg        # macOS
    ├── <slug>.AppImage   # Linux
    └── <slug>.ipa        # iOS
```

**示例（应用 slug 为 `myapp`）：**

```
download_file/
└── myapp/
    ├── myapp.apk
    └── myapp.exe
```

> 文件名不做强制要求，只需与 `config.json` 中 `file` 字段保持一致。  
> 更新版本时直接覆盖同名文件即可，无需修改配置。

---

## 第二步：修改 config.json

打开项目根目录的 `config.json`，在 `apps` 数组末尾追加一条记录：

```json
{
  "apps": [
    // ...已有的应用...
    {
      "slug":    "myapp",
      "name":    "MyApp",
      "abbr":    "MA",
      "icon":    "🚀",
      "tagline": "一句话介绍",
      "desc":    "详细描述，显示在首页卡片和下载页中",
      "platforms": {
        "android": {
          "label":   "Android",
          "cls":     "android",
          "icon":    "🤖",
          "file":    "myapp/myapp.apk",
          "ext":     "APK",
          "size":    "",
          "version": "1.0.0"
        },
        "windows": {
          "label":   "Windows",
          "cls":     "windows",
          "icon":    "🪟",
          "file":    "myapp/myapp.exe",
          "ext":     "EXE",
          "size":    "",
          "version": "1.0.0"
        }
      }
    }
  ]
}
```

### 字段说明

| 字段 | 必填 | 说明 |
|------|------|------|
| `slug` | ✓ | URL 标识符，只能含小写字母、数字和连字符，唯一 |
| `name` | ✓ | 显示名称 |
| `abbr` | — | Logo 区缩写（未设置 icon 时显示） |
| `icon` | — | Emoji 图标，显示在首页卡片 Logo 区 |
| `tagline` | — | 卡片副标题（一行） |
| `desc` | — | 详细描述（首页卡片最多显示两行） |
| `platforms` | ✓ | 各平台包定义，key 为平台标识 |

### platforms 中每个平台的字段

| 字段 | 必填 | 说明 |
|------|------|------|
| `label` | ✓ | 显示名，如 `"Android"` |
| `cls` | — | CSS 徽章类后缀（`android`/`windows`/`macos`/`linux`/`ios`） |
| `icon` | — | Emoji 图标 |
| `file` | ✓ | 相对于 `files_dir` 的文件路径，如 `"myapp/myapp.apk"` |
| `ext` | — | 扩展名大写，如 `"APK"`，显示在下载按钮 |
| `size` | — | 留空 `""` 则由服务端自动读取文件大小 |
| `version` | — | 版本号，如 `"1.0.0"` |

---

## 第三步：重启或热重载

```bash
# 方式一：重启服务
systemctl restart downloadweb

# 方式二：发送 SIGHUP 热重载题库（应用列表会在下次 /api/apps 请求时生效）
kill -HUP <pid>
```

> 注意：`apps` 配置在进程启动时读入内存，修改 `config.json` 的 `apps` 字段需要重启进程才能生效（SIGHUP 目前只重载题库）。

---

## 验证

应用上线后可通过以下方式检验：

1. 访问首页 `/` → 应出现新应用卡片
2. 访问 `/dl/<slug>` → 应正确显示应用名称、描述和下载按钮
3. 调用 `GET /api/apps/<slug>` → 应返回正确 JSON
4. 点击下载按钮 → 答题通过后触发文件下载

---

## 常见问题

**Q：点击下载后提示文件不存在？**  
A：检查 `file` 字段的路径是否与 `download_file/` 目录下的实际文件路径一致（相对路径，区分大小写）。

**Q：想只提供 Windows 包，不提供 Android？**  
A：`platforms` 中只配置 `windows` 即可，系统会自动以第一个可用平台作为默认下载。

**Q：如何更新版本？**  
A：直接覆盖 `download_file/<slug>/` 目录下的同名文件，同时更新 `config.json` 中对应的 `version` 字段（需重启生效）。若只是覆盖文件内容而不改版本号，则无需重启。
