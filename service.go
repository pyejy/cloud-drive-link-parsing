package main

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"sync/atomic"

	"github.com/wailsapp/wails/v3/pkg/application"

	"pandl/internal/config"
	"pandl/internal/core"
	"pandl/internal/queue"
	"pandl/internal/share"
)

// DownloadService 是界面可以调用的方法集合（外壳层：只做转发，业务逻辑都在 internal/core）。
type DownloadService struct {
	core   *core.Core
	events *eventBridge

	app      *application.App
	win      *application.WebviewWindow
	tray     *application.SystemTray
	quitting atomic.Bool
	stopClip chan struct{}

	clipMu    sync.Mutex
	clipLinks []share.Link // 剪贴板里识别到、界面还没取走的分享链接
}

// ServiceStartup 在程序启动时调用。
func (s *DownloadService) ServiceStartup(ctx context.Context, options application.ServiceOptions) error {
	dataDir, err := appDataDir()
	if err != nil {
		return err
	}
	s.events = newEventBridge()
	s.events.onProgress = s.trayUpdater()
	c, err := core.New(core.Options{
		Interactive: true,
		DataDir:     dataDir,
		Defaults:    config.Defaults(defaultDownloadDir()),
		Events:      s.events,
		Protector:   platformProtector(dataDir), // nil 表示用本平台默认（Windows 为 DPAPI）
	})
	if err != nil {
		return err
	}
	_ = os.MkdirAll(c.Queue.Settings().DownloadDir, 0o755) // 先建好下载目录，选择目录时能直接定位
	c.Start()
	s.core = c
	if s.app != nil {
		s.stopClip = make(chan struct{})
		go s.watchClipboard(s.stopClip)
	}
	return nil
}

// PendingCaptchas 返回待人工输入的验证码，不暴露平台凭证。
func (s *DownloadService) PendingCaptchas() []core.CaptchaView { return s.core.PendingCaptchas() }
func (s *DownloadService) SubmitCaptcha(id, code string) error { return s.core.SubmitCaptcha(id, code) }
func (s *DownloadService) CancelCaptcha(id string) error       { return s.core.CancelCaptcha(id) }

// ServiceShutdown 在程序退出时调用：保存进度，下次启动自动继续。
func (s *DownloadService) ServiceShutdown() error {
	if s.stopClip != nil {
		close(s.stopClip)
	}
	if s.core != nil {
		s.core.Close()
	}
	if s.events != nil {
		s.events.close()
	}
	return nil
}

// ---------------- 链接识别与分享解析 ----------------

// DetectLinks 从一段文字里识别出网盘分享链接和普通直链。
func (s *DownloadService) DetectLinks(text string) share.DetectResult { return s.core.Detect(text) }

// AddDirectLinks 添加普通直链。saveDir 为空时用默认下载目录。
func (s *DownloadService) AddDirectLinks(urls []string, saveDir string) core.AddResult {
	return s.core.AddDirect(urls, saveDir)
}

// OpenShare 打开分享并列出根目录。pwd 为空时使用链接里自带的提取码。
func (s *DownloadService) OpenShare(ctx context.Context, link share.Link, pwd string) (core.OpenResult, error) {
	return s.core.OpenShare(ctx, link, pwd)
}

// ListShareDir 列出分享里的子目录。
func (s *DownloadService) ListShareDir(ctx context.Context, sessionID, dirID string) ([]share.Entry, error) {
	return s.core.ListShareDir(ctx, sessionID, dirID)
}

// AddShareTasks 把选中的文件/文件夹加入下载队列。
func (s *DownloadService) AddShareTasks(ctx context.Context, sessionID string, entries []share.Entry, saveDir string) (core.AddResult, error) {
	return s.core.AddShareTasks(ctx, sessionID, entries, saveDir)
}

// CloseShare 丢弃解析结果。
func (s *DownloadService) CloseShare(sessionID string) { s.core.CloseShare(sessionID) }

// ShareDownloadNote 重新检查分享能否下载（登录后调用）。为空表示可以下载。
func (s *DownloadService) ShareDownloadNote(sessionID string) (string, error) {
	return s.core.ShareDownloadNote(sessionID)
}

// ---------------- 账号 ----------------

// Accounts 返回所有网盘的登录状态。
func (s *DownloadService) Accounts() []core.AccountView { return s.core.Accounts() }

// StartQRLogin 生成登录二维码。
func (s *DownloadService) StartQRLogin(ctx context.Context, provider string) (core.QRView, error) {
	return s.core.StartQRLogin(ctx, provider)
}

// PollQRLogin 查询扫码结果。
func (s *DownloadService) PollQRLogin(ctx context.Context, provider, id string) (core.QRPoll, error) {
	return s.core.PollQRLogin(ctx, provider, id)
}

// LoginWithToken 用手动粘贴的登录凭证登录。
func (s *DownloadService) LoginWithToken(ctx context.Context, provider, token string) (core.AccountView, error) {
	return s.core.LoginWithToken(ctx, provider, token)
}

// RefreshAccount 刷新账号信息。
func (s *DownloadService) RefreshAccount(ctx context.Context, provider string) (core.AccountView, error) {
	return s.core.RefreshAccount(ctx, provider)
}

// Logout 退出登录。
func (s *DownloadService) Logout(provider string) error { return s.core.Logout(provider) }

// ---------------- 下载队列 ----------------

// ListTasks 返回所有任务。
func (s *DownloadService) ListTasks() []queue.TaskView { return s.core.Queue.List() }

// Pause 暂停任务。
func (s *DownloadService) Pause(id string) error { return s.core.Queue.Pause(id) }

// Resume 继续或重试任务。
func (s *DownloadService) Resume(id string) error { return s.core.Queue.Resume(id) }

// Remove 删除任务；deleteFile 为 true 时同时删除已下载的文件。
func (s *DownloadService) Remove(id string, deleteFile bool) error {
	return s.core.Queue.Remove(id, deleteFile)
}

// PauseAll 暂停全部。
func (s *DownloadService) PauseAll() { s.core.Queue.PauseAll() }

// ResumeAll 全部开始。
func (s *DownloadService) ResumeAll() { s.core.Queue.ResumeAll() }

// ClearCompleted 清除已完成的任务（不删文件）。
func (s *DownloadService) ClearCompleted() { s.core.Queue.ClearCompleted() }

// RetryFailed 重试所有失败的任务，返回重试的数量。
func (s *DownloadService) RetryFailed() int { return s.core.Queue.RetryFailed() }

// GetSettings 返回当前设置。
func (s *DownloadService) GetSettings() config.Settings { return s.core.Queue.Settings() }

// SaveSettings 保存设置。
func (s *DownloadService) SaveSettings(st config.Settings) (config.Settings, error) {
	saved, err := s.core.Queue.UpdateSettings(st)
	if err == nil {
		_ = os.MkdirAll(saved.DownloadDir, 0o755)
	}
	return saved, err
}

// ---------------- 系统相关 ----------------

// Platform 返回运行平台（windows、android 等），界面据此隐藏手机上用不了的功能。
func (s *DownloadService) Platform() string { return runtime.GOOS }

// SafeArea 返回手机屏幕的安全区域（状态栏、底部手势条占用的物理像素，JSON：top/bottom/left/right）；电脑上为空。
func (s *DownloadService) SafeArea() string { return application.Mobile.SafeAreaJSON() }

// SetStatusBarDark 设置手机状态栏图标颜色：dark 为 true 时用深色图标（浅色界面），否则用浅色图标。电脑上无效。
func (s *DownloadService) SetStatusBarDark(dark bool) {
	style := "light"
	if dark {
		style = "dark"
	}
	application.Mobile.SetStatusBar(`{"style":"` + style + `"}`)
}

// CheckClipboard 立即看一次剪贴板，返回新出现的分享链接（手机上在切回软件时调用，不在后台轮询）。
func (s *DownloadService) CheckClipboard() []share.Link {
	out := []share.Link{}
	if s.app == nil || !s.core.Queue.Settings().ClipboardWatch {
		return out
	}
	if text, ok := s.app.Clipboard.Text(); ok {
		out = append(out, s.core.ClipboardLinks(text)...)
	}
	return out
}

// StorageStatus 检查下载目录能不能写入；不能写时返回给用户看的原因（为空表示正常）。
func (s *DownloadService) StorageStatus() string {
	dir := s.core.Queue.Settings().DownloadDir
	if err := os.MkdirAll(dir, 0o755); err == nil {
		f, err := os.CreateTemp(dir, ".pandl-check-*")
		if err == nil {
			name := f.Name()
			f.Close()
			os.Remove(name)
			return ""
		}
	}
	return storagePermissionHint(dir)
}

// TakeClipboardLinks 取走剪贴板里识别到的新分享链接（取走后清空）。
func (s *DownloadService) TakeClipboardLinks() []share.Link {
	s.clipMu.Lock()
	defer s.clipMu.Unlock()
	out := s.clipLinks
	s.clipLinks = nil
	if out == nil {
		out = []share.Link{}
	}
	return out
}

// HideToTray 把窗口藏到托盘（下载继续）。
func (s *DownloadService) HideToTray() {
	if s.win != nil {
		s.win.Hide()
	}
}

// Quit 退出程序。没下完的任务下次打开时自动继续。
func (s *DownloadService) Quit() {
	s.quitting.Store(true)
	if s.app != nil {
		s.app.Quit()
	}
}

// unfinishedCount 返回还没下载完的任务数（正在下载或排队中）。
func (s *DownloadService) unfinishedCount() int {
	n := 0
	for _, t := range s.core.Queue.List() {
		if t.Status == queue.StatusRunning || t.Status == queue.StatusQueued {
			n++
		}
	}
	return n
}

// ChooseDirectory 弹出选择文件夹对话框，取消时返回空字符串。
func (s *DownloadService) ChooseDirectory(current string) (string, error) {
	d := application.Get().Dialog.OpenFile().
		CanChooseDirectories(true).
		CanChooseFiles(false).
		CanCreateDirectories(true).
		SetTitle("选择下载目录")
	// 目录不存在时 Windows 对话框会直接打不开，所以退到最近一个存在的上级目录
	if dir := nearestExistingDir(current); dir != "" {
		d = d.SetDirectory(dir)
	}
	return d.PromptForSingleSelection()
}

// OpenFolder 在资源管理器中打开任务所在的文件夹（并选中文件）。
func (s *DownloadService) OpenFolder(id string) error {
	v, err := s.core.Queue.Get(id)
	if err != nil {
		return err
	}
	if v.Status == queue.StatusCompleted && v.FilePath != "" {
		if _, err := os.Stat(v.FilePath); err == nil {
			return revealFile(v.FilePath)
		}
	}
	if dir := nearestExistingDir(v.SaveDir); dir != "" {
		return openPath(dir)
	}
	return errors.New("文件夹不存在")
}

// OpenFile 用系统默认程序打开已下载的文件。
func (s *DownloadService) OpenFile(id string) error {
	v, err := s.core.Queue.Get(id)
	if err != nil {
		return err
	}
	if v.Status != queue.StatusCompleted {
		return errors.New("文件还没有下载完成")
	}
	if _, err := os.Stat(v.FilePath); err != nil {
		return errors.New("文件已被移动或删除")
	}
	return openPath(v.FilePath)
}

// appDataDir 返回保存任务列表和设置的目录。可用环境变量 PANDL_DATA_DIR 指定（测试/便携版用）。
func appDataDir() (string, error) {
	if d := os.Getenv("PANDL_DATA_DIR"); d != "" {
		return d, nil
	}
	if d := platformDataDir(); d != "" {
		return d, nil
	}
	base, err := os.UserConfigDir()
	if err != nil {
		return "", fmt.Errorf("找不到用户数据目录：%w", err)
	}
	return filepath.Join(base, "PanDL"), nil
}

// defaultDownloadDir 返回默认下载目录：程序所在文件夹下的 Download
// （程序在 bin 文件夹里时用上一级，即项目根目录下的 Download）。
// 可用环境变量 PANDL_DOWNLOAD_DIR 指定。
func defaultDownloadDir() string {
	if d := os.Getenv("PANDL_DOWNLOAD_DIR"); d != "" {
		return d
	}
	if d := platformDownloadDir(); d != "" {
		return d
	}
	if exe, err := os.Executable(); err == nil {
		dir := filepath.Dir(exe)
		if strings.EqualFold(filepath.Base(dir), "bin") {
			dir = filepath.Dir(dir)
		}
		return filepath.Join(dir, "Download")
	}
	home, err := os.UserHomeDir()
	if err != nil {
		return "Download"
	}
	return filepath.Join(home, "Downloads", "PanDL")
}

// nearestExistingDir 返回 p 本身或它最近的一个存在的上级目录（都不存在时返回空）。
func nearestExistingDir(p string) string {
	for p != "" {
		if fi, err := os.Stat(p); err == nil && fi.IsDir() {
			return p
		}
		parent := filepath.Dir(p)
		if parent == p {
			break
		}
		p = parent
	}
	return ""
}
