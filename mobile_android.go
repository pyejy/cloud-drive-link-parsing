//go:build android

package main

import (
	"crypto/aes"
	"crypto/cipher"
	"crypto/rand"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"os"
	"path/filepath"
	"sync"
	"time"

	"github.com/wailsapp/wails/v3/pkg/application"

	"pandl/internal/account"
	"pandl/internal/queue"
)

// 安卓外壳：没有托盘、多窗口和单实例；下载时用前台服务（通知栏）保持进程存活。

func singleInstance(string, *DownloadService) *application.SingleInstanceOptions { return nil }

func (s *DownloadService) setupDesktop(app *application.App, win *application.WebviewWindow) {
	s.app, s.win = app, win
}

func (s *DownloadService) showWindow() {}

// 手机上不在后台轮询剪贴板（安卓 10+ 不允许，安卓 12+ 每次读取还会弹提示）；
// 界面在切回软件时调用 CheckClipboard。
func (s *DownloadService) watchClipboard(stop <-chan struct{}) {}

// trayUpdater 在手机上管理前台服务：有任务在下载时显示“正在下载”通知（防止切到后台被系统杀掉），
// 全部结束后关掉。通知文字最多 3 秒更新一次。
func (s *DownloadService) trayUpdater() func(queue.Progress) {
	var mu sync.Mutex
	running := false
	var lastAt time.Time
	var lastText string
	return func(p queue.Progress) {
		mu.Lock()
		defer mu.Unlock()
		if p.Running == 0 {
			if running {
				application.Android.StopForegroundService()
				running = false
			}
			return
		}
		text := fmt.Sprintf("正在下载 %d 个任务，%s", p.Running, humanSpeed(p.TotalSpeed))
		if running && (text == lastText || time.Since(lastAt) < 3*time.Second) {
			return
		}
		payload, _ := json.Marshal(map[string]string{"title": "PanDL 正在下载", "text": text})
		application.Android.StartForegroundService(string(payload))
		running, lastAt, lastText = true, time.Now(), text
	}
}

// openPath 用其他应用打开文件（系统“打开方式”选择器）。
func openPath(path string) error {
	payload, _ := json.Marshal(map[string]string{"file": path})
	application.Mobile.Share(string(payload))
	return nil
}

// revealFile 手机上没有“在文件夹中显示”，同样用其他应用打开。
func revealFile(path string) error { return openPath(path) }

// platformDataDir 返回应用私有目录（其他应用读不到，卸载时删除）。
func platformDataDir() string {
	if d := application.Mobile.StoragePath(); d != "" {
		return filepath.Join(d, "PanDL")
	}
	return ""
}

// platformDownloadDir 返回公共“下载/PanDL”文件夹（需要“所有文件访问权限”）。
func platformDownloadDir() string {
	root := os.Getenv("EXTERNAL_STORAGE")
	if root == "" {
		root = "/storage/emulated/0"
	}
	return filepath.Join(root, "Download", "PanDL")
}

func storagePermissionHint(dir string) string {
	return fmt.Sprintf("无法写入下载目录“%s”。请在 系统设置 → 应用 → PanDL → 权限 里允许“所有文件访问权限”（或在设置里换一个目录）", dir)
}

// platformProtector 用 Android Keystore 保管的随机密钥（AES-GCM）加密账号文件。
func platformProtector(dataDir string) account.Protector {
	return &keystoreProtector{fallback: filepath.Join(dataDir, ".account-key")}
}

const keystoreKeyName = "pandl-accounts-key-v1"

type keystoreProtector struct {
	fallback string // Keystore 不可用时，退回到应用私有目录里的密钥文件（同样只有本应用能读）
	mu       sync.Mutex
	key      []byte
}

func (p *keystoreProtector) getKey() ([]byte, error) {
	p.mu.Lock()
	defer p.mu.Unlock()
	if p.key != nil {
		return p.key, nil
	}
	decode := func(s string) []byte {
		b, err := base64.StdEncoding.DecodeString(s)
		if err != nil || len(b) != 32 {
			return nil
		}
		return b
	}
	v, found, err := application.Mobile.SecureGet(keystoreKeyName)
	if err == nil && found {
		if k := decode(v); k != nil {
			p.key = k
			return k, nil
		}
	}
	if err != nil {
		log.Printf("安全存储不可用，改用应用私有目录保存密钥：%v", err)
		if b, rerr := os.ReadFile(p.fallback); rerr == nil {
			if k := decode(string(b)); k != nil {
				p.key = k
				return k, nil
			}
		}
	}
	k := make([]byte, 32)
	if _, err := rand.Read(k); err != nil {
		return nil, err
	}
	enc := base64.StdEncoding.EncodeToString(k)
	if err == nil {
		if serr := application.Mobile.SecureSet(keystoreKeyName, enc); serr != nil {
			return nil, fmt.Errorf("保存账号密钥失败：%w", serr)
		}
	} else {
		_ = os.MkdirAll(filepath.Dir(p.fallback), 0o700)
		if werr := os.WriteFile(p.fallback, []byte(enc), 0o600); werr != nil {
			return nil, fmt.Errorf("保存账号密钥失败：%w", werr)
		}
	}
	p.key = k
	return k, nil
}

func (p *keystoreProtector) gcm() (cipher.AEAD, error) {
	k, err := p.getKey()
	if err != nil {
		return nil, err
	}
	block, err := aes.NewCipher(k)
	if err != nil {
		return nil, err
	}
	return cipher.NewGCM(block)
}

func (p *keystoreProtector) Protect(b []byte) ([]byte, error) {
	g, err := p.gcm()
	if err != nil {
		return nil, err
	}
	nonce := make([]byte, g.NonceSize())
	if _, err := rand.Read(nonce); err != nil {
		return nil, err
	}
	return g.Seal(nonce, nonce, b, nil), nil
}

func (p *keystoreProtector) Unprotect(b []byte) ([]byte, error) {
	g, err := p.gcm()
	if err != nil {
		return nil, err
	}
	if len(b) < g.NonceSize() {
		return nil, errors.New("账号文件已损坏")
	}
	return g.Open(nil, b[:g.NonceSize()], b[g.NonceSize():], nil)
}
