//go:build !windows && !android

package main

import "github.com/wailsapp/wails/v3/pkg/application"

func revealFile(path string) error { return openPath(path) }

func openPath(path string) error { return application.Get().Browser.OpenFile(path) }
