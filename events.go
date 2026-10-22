package main

import (
	"fmt"
	"sync"
	"time"

	"github.com/wailsapp/wails/v3/pkg/application"

	"pandl/internal/core"
	"pandl/internal/queue"
)

// TasksChanged 是合并后的一批任务变化：任务很多时（例如一次添加几千个文件）界面也不会卡。
type TasksChanged struct {
	Updated []queue.TaskView `json:"updated"`
	Removed []string         `json:"removed"`
}

// 合并事件的时间窗口。
const eventBatchWindow = 50 * time.Millisecond

// eventBridge 把核心层的事件合并后转发给界面，界面卡顿不会拖慢下载。
type eventBridge struct {
	mu       sync.Mutex
	index    map[string]int // 任务 ID -> 在 updated 里的位置
	updated  []queue.TaskView
	removed  []string
	gone     map[string]bool // 本批里已删除的任务
	progress *queue.Progress
	addProg  *core.AddProgress

	onProgress func(queue.Progress) // 可选：例如更新托盘提示

	wake chan struct{}
	quit chan struct{}
	done chan struct{}
}

func newEventBridge() *eventBridge {
	b := &eventBridge{
		index: map[string]int{},
		gone:  map[string]bool{},
		wake:  make(chan struct{}, 1),
		quit:  make(chan struct{}),
		done:  make(chan struct{}),
	}
	go b.loop()
	return b
}

func (b *eventBridge) loop() {
	defer close(b.done)
	for {
		select {
		case <-b.wake:
		case <-b.quit:
			b.flush()
			return
		}
		b.flush()
		time.Sleep(eventBatchWindow) // 这段时间里的事件合并到下一批
	}
}

func (b *eventBridge) signal() {
	select {
	case b.wake <- struct{}{}:
	default:
	}
}

func (b *eventBridge) flush() {
	b.mu.Lock()
	changed := TasksChanged{Updated: b.updated, Removed: b.removed}
	progress, addProg := b.progress, b.addProg
	b.index = map[string]int{}
	b.gone = map[string]bool{}
	b.updated, b.removed, b.progress, b.addProg = nil, nil, nil, nil
	b.mu.Unlock()

	app := application.Get()
	if app == nil {
		return
	}
	if len(changed.Updated) > 0 || len(changed.Removed) > 0 {
		if changed.Updated == nil {
			changed.Updated = []queue.TaskView{}
		}
		if changed.Removed == nil {
			changed.Removed = []string{}
		}
		app.Event.Emit("tasks:changed", changed)
	}
	if progress != nil {
		app.Event.Emit("progress", *progress)
		if b.onProgress != nil {
			b.onProgress(*progress)
		}
	}
	if addProg != nil {
		app.Event.Emit("add:progress", *addProg)
	}
}

// TaskUpdated 记下任务的最新状态（同一批里只保留最后一次）。
func (b *eventBridge) TaskUpdated(v queue.TaskView) {
	b.mu.Lock()
	if !b.gone[v.ID] {
		if i, ok := b.index[v.ID]; ok {
			b.updated[i] = v
		} else {
			b.index[v.ID] = len(b.updated)
			b.updated = append(b.updated, v)
		}
	}
	b.mu.Unlock()
	b.signal()
}

// TaskRemoved 记下被删除的任务。
func (b *eventBridge) TaskRemoved(id string) {
	b.mu.Lock()
	if !b.gone[id] {
		b.gone[id] = true
		b.removed = append(b.removed, id)
	}
	b.mu.Unlock()
	b.signal()
}

// Progress 只保留最新的一次进度。
func (b *eventBridge) Progress(p queue.Progress) {
	b.mu.Lock()
	b.progress = &p
	b.mu.Unlock()
	b.signal()
}

// AddProgress 只保留最新的一次“读取文件夹”进度。
func (b *eventBridge) AddProgress(p core.AddProgress) {
	b.mu.Lock()
	b.addProg = &p
	b.mu.Unlock()
	b.signal()
}

func (b *eventBridge) close() {
	close(b.quit)
	<-b.done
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
