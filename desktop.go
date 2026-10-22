//go:build !server

package main

import (
	"crypto/sha1"
	_ "embed"
	"encoding/hex"
	"fmt"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"github.com/wailsapp/wails/v3/pkg/application"
	"github.com/wailsapp/wails/v3/pkg/events"

	"pandl/internal/config"
	"pandl/internal/queue"
)

//go:embed build/trayicon.png
var trayIcon []byte

// singleInstance 让同一个数据目录只能打开一个 PanDL：再次打开时只是把已有的窗口显示出来
// （两个 PanDL 同时改同一份任务列表会出错）。
func singleInstance(dataDir string, s *DownloadService) *application.SingleInstanceOptions {
	h := sha1.Sum([]byte(strings.ToLower(filepath.Clean(dataDir))))
	return &application.SingleInstanceOptions{
		UniqueID:               "com.pandl.app." + hex.EncodeToString(h[:4]),
		OnSecondInstanceLaunch: func(application.SecondInstanceData) { s.showWindow() },
	}
}

// setupDesktop 创建托盘图标，并接管窗口的关闭按钮。
func (s *DownloadService) setupDesktop(app *application.App, win *application.WebviewWindow) {
	s.app, s.win = app, win

	tray := app.SystemTray.New()
	tray.SetIcon(trayIcon)
	tray.SetTooltip(appTitle)
	menu := app.NewMenu()
	menu.Add("显示主窗口").OnClick(func(*application.Context) { s.showWindow() })
	menu.AddSeparator()
	menu.Add("全部开始").OnClick(func(*application.Context) {
		if s.core != nil {
			s.core.Queue.ResumeAll()
		}
	})
	menu.Add("全部暂停").OnClick(func(*application.Context) {
		if s.core != nil {
			s.core.Queue.PauseAll()
		}
	})
	menu.AddSeparator()
	menu.Add("退出").OnClick(func(*application.Context) { s.Quit() })
	tray.SetMenu(menu)
	tray.OnClick(s.showWindow) // 左键显示窗口，右键弹出菜单
	s.tray = tray

	win.RegisterHook(events.Common.WindowClosing, func(e *application.WindowEvent) {
		if s.quitting.Load() || s.core == nil {
			return
		}
		e.Cancel()
		switch s.core.Queue.Settings().CloseAction {
		case config.CloseQuit:
			s.Quit()
		case config.CloseToTray:
			win.Hide()
		default: // 让界面问用户
			s.showWindow()
			app.Event.Emit("window:close-requested", s.unfinishedCount())
		}
	})
}

// showWindow 把主窗口显示到最前面（从托盘恢复、取消最小化）。
func (s *DownloadService) showWindow() {
	if s.win == nil {
		return
	}
	s.win.Show()
	if s.win.IsMinimised() {
		s.win.Restore()
	}
	s.win.Focus()
}

// trayUpdater 返回一个根据下载进度更新托盘提示文字的函数（最多 2 秒更新一次）。
func (s *DownloadService) trayUpdater() func(queue.Progress) {
	var mu sync.Mutex
	var last string
	var lastAt time.Time
	return func(p queue.Progress) {
		if s.tray == nil {
			return
		}
		tip := appTitle
		if p.Running > 0 {
			tip = fmt.Sprintf("PanDL：正在下载 %d 个，%s", p.Running, humanSpeed(p.TotalSpeed))
		}
		mu.Lock()
		defer mu.Unlock()
		if tip == last || (p.Running > 0 && time.Since(lastAt) < 2*time.Second) {
			return
		}
		last, lastAt = tip, time.Now()
		s.tray.SetTooltip(tip)
	}
}

// watchClipboard 每秒看一次剪贴板：复制了新的网盘分享链接时，弹出窗口让用户解析。
func (s *DownloadService) watchClipboard(stop <-chan struct{}) {
	select {
	case <-time.After(1500 * time.Millisecond): // 等界面加载好
	case <-stop:
		return
	}
	tk := time.NewTicker(time.Second)
	defer tk.Stop()
	last := ""
	for {
		if s.core.Queue.Settings().ClipboardWatch {
			if text, ok := s.app.Clipboard.Text(); ok && text != last {
				last = text
				if links := s.core.ClipboardLinks(text); len(links) > 0 {
					s.clipMu.Lock()
					s.clipLinks = append(s.clipLinks, links...)
					s.clipMu.Unlock()
					s.app.Event.Emit("clipboard:links", len(links))
					s.showWindow()
				}
			}
		}
		select {
		case <-tk.C:
		case <-stop:
			return
		}
	}
}

// humanSpeed 把字节/秒格式化成 “12.3 MB/s”。
func humanSpeed(b int64) string {
	f := float64(b)
	units := []string{"B/s", "KB/s", "MB/s", "GB/s"}
	i := 0
	for f >= 1024 && i < len(units)-1 {
		f /= 1024
		i++
	}
	if i == 0 {
		return fmt.Sprintf("%d %s", b, units[0])
	}
	return fmt.Sprintf("%.1f %s", f, units[i])
}
