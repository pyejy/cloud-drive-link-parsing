package main

import (
	"embed"
	"log"

	"github.com/wailsapp/wails/v3/pkg/application"

	"pandl/internal/core"
	"pandl/internal/queue"
)

// 前端打包后的文件（frontend/dist）嵌入到 exe 里。
//
//go:embed all:frontend/dist
var assets embed.FS

const appTitle = "PanDL 网盘下载器"

func init() {
	// 注册事件的数据类型，绑定生成器会据此生成带类型的前端代码。
	application.RegisterEvent[TasksChanged]("tasks:changed")
	application.RegisterEvent[queue.Progress]("progress")
	application.RegisterEvent[core.AddProgress]("add:progress")
	application.RegisterEvent[int]("clipboard:links")        // 剪贴板里新识别到的链接数，用 TakeClipboardLinks 取走
	application.RegisterEvent[int]("window:close-requested") // 用户点了关闭：数据是还没下载完的任务数
}

func main() {
	svc := &DownloadService{}
	dataDir, err := appDataDir()
	if err != nil {
		log.Fatal(err)
	}

	app := application.New(application.Options{
		Name:        "PanDL",
		Description: "网盘分享链接解析下载器",
		Services: []application.Service{
			application.NewService(svc),
		},
		Assets: application.AssetOptions{
			Handler: application.AssetFileServerFS(assets),
		},
		SingleInstance: singleInstance(dataDir, svc),
		Mac: application.MacOptions{
			ApplicationShouldTerminateAfterLastWindowClosed: true,
		},
	})

	win := app.Window.NewWithOptions(application.WebviewWindowOptions{
		Title:            appTitle,
		Width:            1180,
		Height:           760,
		MinWidth:         720,
		MinHeight:        480,
		BackgroundColour: application.NewRGB(232, 236, 242),
		URL:              "/",
	})
	svc.setupDesktop(app, win)

	if err := app.Run(); err != nil {
		log.Fatal(err)
	}
}
