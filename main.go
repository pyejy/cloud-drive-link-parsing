package main

import (
	"embed"
	"log"

	"github.com/wailsapp/wails/v3/pkg/application"

	"pandl/internal/queue"
)

// 前端打包后的文件（frontend/dist）嵌入到 exe 里。
//
//go:embed all:frontend/dist
var assets embed.FS

func init() {
	// 注册事件的数据类型，绑定生成器会据此生成带类型的前端代码。
	application.RegisterEvent[queue.TaskView]("task:updated")
	application.RegisterEvent[string]("task:removed")
	application.RegisterEvent[queue.Progress]("progress")
}

func main() {
	app := application.New(application.Options{
		Name:        "PanDL",
		Description: "网盘分享链接解析下载器",
		Services: []application.Service{
			application.NewService(&DownloadService{}),
		},
		Assets: application.AssetOptions{
			Handler: application.AssetFileServerFS(assets),
		},
		Mac: application.MacOptions{
			ApplicationShouldTerminateAfterLastWindowClosed: true,
		},
	})

	app.Window.NewWithOptions(application.WebviewWindowOptions{
		Title:            "PanDL 网盘下载器",
		Width:            1180,
		Height:           760,
		MinWidth:         720,
		MinHeight:        480,
		BackgroundColour: application.NewRGB(255, 255, 255),
		URL:              "/",
	})

	if err := app.Run(); err != nil {
		log.Fatal(err)
	}
}
