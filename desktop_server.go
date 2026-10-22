//go:build server

package main

import (
	"github.com/wailsapp/wails/v3/pkg/application"

	"pandl/internal/queue"
)

// 服务器模式（界面在浏览器里打开，用于测试）：没有托盘、剪贴板监听和单实例。

func singleInstance(string, *DownloadService) *application.SingleInstanceOptions { return nil }

func (s *DownloadService) setupDesktop(app *application.App, win *application.WebviewWindow) {
	s.app, s.win = app, win
}

func (s *DownloadService) showWindow() {}

func (s *DownloadService) trayUpdater() func(queue.Progress) { return nil }

func (s *DownloadService) watchClipboard(stop <-chan struct{}) {}
