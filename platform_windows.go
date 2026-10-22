//go:build windows

package main

import (
	"fmt"
	"os/exec"
	"syscall"
)

// revealFile 打开资源管理器并选中文件。
func revealFile(path string) error {
	cmd := exec.Command("explorer.exe")
	// explorer 的参数解析很特殊，必须写成 /select,"路径" 这种形式
	cmd.SysProcAttr = &syscall.SysProcAttr{CmdLine: fmt.Sprintf(`explorer.exe /select,"%s"`, path)}
	return cmd.Start()
}

// openPath 用系统默认程序打开文件或文件夹。
func openPath(path string) error {
	cmd := exec.Command("explorer.exe")
	cmd.SysProcAttr = &syscall.SysProcAttr{CmdLine: fmt.Sprintf(`explorer.exe "%s"`, path)}
	return cmd.Start()
}
