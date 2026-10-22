<script setup lang="ts">
import { computed } from 'vue'
import type { TaskView } from '../../bindings/pandl/internal/queue'
import { formatBytes, formatETA, formatSpeed, percent, providerName } from '../format'

const props = defineProps<{ task: TaskView; now: number; mobile?: boolean }>()
const emit = defineEmits<{
  pause: [id: string]
  resume: [id: string]
  remove: [task: TaskView]
  openFolder: [id: string]
  openFile: [id: string]
}>()

const t = computed(() => props.task)
const pct = computed(() => (t.value.status === 'completed' ? 100 : percent(t.value.downloaded, t.value.size)))

const statusText = computed(() => {
  switch (t.value.status) {
    case 'queued':
      return '等待中'
    case 'running':
      return t.value.phase || '下载中'
    case 'paused':
      return '已暂停'
    case 'completed':
      return '已完成'
    case 'failed':
      if (t.value.retryAt > 0) {
        const s = Math.max(0, Math.ceil((t.value.retryAt - props.now) / 1000))
        return `失败，${s} 秒后自动重试`
      }
      return '失败'
    default:
      return t.value.status
  }
})

const sizeText = computed(() => {
  const v = t.value
  if (v.status === 'completed') return formatBytes(v.size)
  if (v.size < 0) return formatBytes(v.downloaded) + ' / 未知'
  return `${formatBytes(v.downloaded)} / ${formatBytes(v.size)}`
})
</script>

<template>
  <div class="row" :class="t.status">
    <div class="name-col">
      <div class="name" :title="t.filePath || t.name">
        <span class="badge">{{ providerName(t.provider) }}</span>{{ t.name }}
      </div>
      <div class="sub">
        <span class="status">{{ statusText }}</span>
        <span v-if="t.status === 'failed' && t.error" class="error" :title="t.error">{{ t.error }}</span>
        <span v-if="t.status === 'running' && t.conns > 0" class="muted">{{ t.conns }} 个连接</span>
        <span v-if="t.status === 'completed' && t.verified" class="ok" :title="`已按网盘提供的 ${t.verified} 校验，文件完整`">
          ✓ {{ t.verified }} 校验通过
        </span>
      </div>
    </div>
    <div class="progress-col">
      <div class="bar"><div class="fill" :style="{ width: pct + '%' }"></div></div>
      <div class="sub">
        <span>{{ pct.toFixed(1) }}%</span>
        <span class="muted">{{ sizeText }}</span>
      </div>
    </div>
    <div class="speed-col">
      <div>{{ t.status === 'running' ? formatSpeed(t.speed) : '—' }}</div>
      <div class="sub muted">{{ t.status === 'running' ? '剩余 ' + formatETA(t.eta) : '' }}</div>
    </div>
    <div class="actions">
      <button v-if="t.status === 'running' || t.status === 'queued'" @click="emit('pause', t.id)">暂停</button>
      <button v-else-if="t.status === 'paused'" @click="emit('resume', t.id)">继续</button>
      <button v-else-if="t.status === 'failed'" @click="emit('resume', t.id)">重试</button>
      <button v-if="t.status === 'completed'" @click="emit('openFile', t.id)">打开</button>
      <button v-if="!mobile" @click="emit('openFolder', t.id)">文件夹</button>
      <button class="danger" @click="emit('remove', t)">删除</button>
    </div>
  </div>
</template>

<style scoped>
.row {
  display: grid;
  grid-template-columns: minmax(0, 1fr) 240px 120px auto;
  gap: 16px;
  align-items: center;
  padding: 10px 14px;
  border-bottom: 1px solid var(--border);
  /* 任务很多时，屏幕外的行不渲染 */
  content-visibility: auto;
  contain-intrinsic-size: auto 62px;
}
.ok {
  color: var(--ok);
  flex-shrink: 0;
}
.name {
  font-weight: 500;
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
}
.badge {
  display: inline-block;
  font-size: 11px;
  font-weight: normal;
  padding: 0 6px;
  margin-right: 6px;
  border-radius: 8px;
  border: 1px solid var(--border);
  color: var(--muted);
  vertical-align: 1px;
}
.sub {
  display: flex;
  gap: 10px;
  margin-top: 4px;
  font-size: 12px;
  min-width: 0;
}
.muted {
  color: var(--muted);
}
.status {
  color: var(--muted);
  flex-shrink: 0;
}
.running .status {
  color: var(--primary);
}
.completed .status {
  color: var(--ok);
}
.failed .status,
.error {
  color: var(--danger);
}
.error {
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
}
.bar {
  height: 8px;
  border-radius: 4px;
  background: var(--bar-bg);
  overflow: hidden;
}
.fill {
  height: 100%;
  background: var(--muted);
  transition: width 0.4s linear;
}
.running .fill {
  background: var(--primary);
}
.completed .fill {
  background: var(--ok);
}
.failed .fill {
  background: var(--danger);
}
.speed-col {
  font-variant-numeric: tabular-nums;
}
.progress-col .sub {
  justify-content: space-between;
  font-variant-numeric: tabular-nums;
}
.actions {
  display: flex;
  gap: 6px;
  justify-content: flex-end;
}
@media (max-width: 860px) {
  .row {
    grid-template-columns: minmax(0, 1fr) 140px;
  }
  .speed-col {
    display: none;
  }
  .actions {
    grid-column: 1 / -1;
  }
}
</style>
