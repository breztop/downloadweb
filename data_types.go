package main

type AppConfig struct {
	Slug      string                   `json:"slug"`
	Name      string                   `json:"name"`
	Abbr      string                   `json:"abbr"`
	Icon      string                   `json:"icon"`
	Tagline   string                   `json:"tagline"`
	Desc      string                   `json:"desc"`
	Platforms map[string]PlatformEntry `json:"platforms"`
}

type AppListItem struct {
	Slug      string   `json:"slug"`
	Name      string   `json:"name"`
	Abbr      string   `json:"abbr"`
	Icon      string   `json:"icon"`
	Tagline   string   `json:"tagline"`
	Desc      string   `json:"desc"`
	Platforms []string `json:"platforms"`
}

type PlatformEntry struct {
	Label   string `json:"label"`
	Cls     string `json:"cls"`
	Icon    string `json:"icon"`
	File    string `json:"file"`
	Ext     string `json:"ext"`
	Size    string `json:"size"`
	Version string `json:"version"`
}
