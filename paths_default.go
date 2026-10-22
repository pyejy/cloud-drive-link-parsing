//go:build !android

package main

import (
	"fmt"

	"pandl/internal/account"
)

// 电脑版：数据目录和下载目录用 service.go 里的默认规则，账号用本平台默认加密（Windows 为 DPAPI）。

func platformDataDir() string     { return "" }
func platformDownloadDir() string { return "" }

func platformProtector(string) account.Protector { return nil }

func storagePermissionHint(dir string) string {
	return fmt.Sprintf("下载目录“%s”无法写入，请在设置里换一个目录", dir)
}
