# download 文件放置规则

## 目录结构

每个应用在 `download_file/` 下创建一个以 slug 命名的子目录：

```
download_file/
├── download_list.json   # 文档性说明（非运行时配置）
├── rule.md              # 本文件
└── cardchess/
    ├── cardchess.apk    # Android 安装包
    └── cardchess.exe    # Windows 安装包
```

## 命名约定

| 平台 | 扩展名 | 示例 |
|------|--------|------|
| Android | `.apk` | `cardchess/cardchess.apk` |
| Windows | `.exe` | `cardchess/cardchess.exe` |
| macOS | `.dmg` | `myapp/myapp.dmg` |
| Linux | `.AppImage` | `myapp/myapp.AppImage` |
| iOS | `.ipa` | `myapp/myapp.ipa` |

> **文件名固定不变**，更新版本时直接覆盖同名文件即可，无需修改任何代码。

## 注册到下载中心

文件放好后，在 `config.json` 的 `apps` 数组中添加一项（详见 `docs/add-app.md`）。
