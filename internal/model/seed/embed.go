package seed

import _ "embed"

// DeveloperTop10Source 标识属于开发者 Top 10 演示数据的播放流水来源，便于展示欢迎提示与后续一键清理。
const DeveloperTop10Source = "Developer Top 10"

// DeveloperTop10Greeting 是面向首次启动体验用户的友好欢迎语。
const DeveloperTop10Greeting = "当前包含开发者精选的 Top 10 唱片演示数据，希望你会喜欢这些声音。正式接入你的播放器后，可执行 ./sonic-lens seed clear 一键清空演示数据。"

// DeveloperTop10AlbumIDs 是内置演示种子包含的 10 张唱片主键 ID 集合。
var DeveloperTop10AlbumIDs = []int64{1, 47, 94, 127, 176, 196, 201, 309, 499, 4645}

// DeveloperTop10SQL 内嵌完整的 MySQL 8.0+ 演示数据初始化脚本。
//
//go:embed developer_top10.sql
var DeveloperTop10SQL string
