package main

import "encoding/json"

// ─────────────────────────────────────────────
// 应用配置（存于 config.json apps 字段）
// ─────────────────────────────────────────────

// AppConfig 描述一个可下载应用的完整信息
type AppConfig struct {
	Slug      string                   `json:"slug"`      // URL 标识，如 "cardchessd"
	Name      string                   `json:"name"`      // 程序全名，如 "CardChessD"
	Abbr      string                   `json:"abbr"`      // Logo 缩写，如 "CC"
	Icon      string                   `json:"icon"`      // Emoji 图标，如 "🃏"
	Tagline   string                   `json:"tagline"`   // 一句话说明
	Desc      string                   `json:"desc"`      // 详细描述
	Platforms map[string]PlatformEntry `json:"platforms"` // key: "android"/"windows"/...
}

// AppListItem 是 /api/apps 列表接口的返回单元（不含 platforms 详情）
type AppListItem struct {
	Slug      string   `json:"slug"`
	Name      string   `json:"name"`
	Abbr      string   `json:"abbr"`
	Icon      string   `json:"icon"`
	Tagline   string   `json:"tagline"`
	Desc      string   `json:"desc"`
	Platforms []string `json:"platforms"` // 仅 key 列表，如 ["android","windows"]
}

// ─────────────────────────────────────────────
// index.html 对应的 TemplateData（兼容旧模板，保留备用）
// ─────────────────────────────────────────────

type IndexData struct {
	SiteTitle     string    // <title>
	SiteDesc      string    // meta description
	HeaderEyebrow string    // 顶部小标签，如 "Software Downloads"
	HeaderTitle   string    // 大标题，如 "Downloads"
	HeaderDesc    string    // 副标题说明文字
	Apps          []AppItem // 应用卡片列表
	Year          int       // 版权年份
	Copyright     string    // "brez.top"
	Version       string    // 可选，整站版本号
}

type AppItem struct {
	Name      string   // 程序名，如 "CardChessD"
	Abbr      string   // Logo 显示缩写，如 "CC"
	Desc      string   // 简短描述
	PageURL   string   // 子页面路径，如 "/dl/cardchessd"
	Platforms []string // 支持平台列表，如 ["android", "windows"]
}

// ─────────────────────────────────────────────
// download.html 对应的 TemplateData
// ─────────────────────────────────────────────

type DownloadData struct {
	AppName       string // 程序全名，如 "CardChessD"
	AppAbbr       string // Logo 缩写，如 "CC"
	AppTagline    string // 一句话介绍，如 "strategy card game · local client"
	AppDesc       string // 详细描述
	PlatformsJSON string // 由 Go 序列化的 JSON 字符串，注入到 window.DL_CONFIG.platforms
	Year          int
	Copyright     string
}

// PlatformEntry 描述每个可下载平台
// 序列化为 JSON 后注入前端
type PlatformEntry struct {
	Label   string `json:"label"`   // 显示名，如 "Android"
	Cls     string `json:"cls"`     // CSS class 后缀，如 "android"
	Icon    string `json:"icon"`    // Emoji，如 "🤖"
	File    string `json:"file"`    // 文件名，对应 /download/:filename，如 "cardchessd-1.0.0.apk"
	Ext     string `json:"ext"`     // 扩展名大写，如 "APK"
	Size    string `json:"size"`    // 可选，如 "42.3 MB"
	Version string `json:"version"` // 可选，如 "1.0.0"
}

// BuildDownloadData 构造下载子页数据的辅助函数示例
//
// 用法：
//
//	platforms := map[string]PlatformEntry{
//	  "android": { Label:"Android", Cls:"android", Icon:"🤖", File:"cardchessd-1.0.0.apk", Ext:"APK", Size:"42 MB", Version:"1.0.0" },
//	  "windows": { Label:"Windows", Cls:"windows", Icon:"🪟", File:"cardchessd-1.0.0-setup.exe", Ext:"EXE", Size:"55 MB", Version:"1.0.0" },
//	}
//	data, err := BuildDownloadData("CardChessD", "CC", "strategy card game", "...", platforms, 2026, "brez.top")
func BuildDownloadData(
	name, abbr, tagline, desc string,
	platforms map[string]PlatformEntry,
	year int, copyright string,
) (DownloadData, error) {
	b, err := json.Marshal(platforms)
	if err != nil {
		return DownloadData{}, err
	}
	return DownloadData{
		AppName:       name,
		AppAbbr:       abbr,
		AppTagline:    tagline,
		AppDesc:       desc,
		PlatformsJSON: string(b),
		Year:          year,
		Copyright:     copyright,
	}, nil
}
