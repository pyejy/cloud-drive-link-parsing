<script setup lang="ts">
import { computed } from 'vue'
import type { TaskView } from '../../bindings/pandl/internal/queue'
import Icon from './Icon.vue'
import { formatBytes, formatETA, formatSpeed, percent, providerColor, providerName } from '../format'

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
const color = computed(() => providerColor(t.value.provider))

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
        return `失败，${s} 秒后重试`
      }
      return '失败'
    default:
      return t.value.status
  }
})

const sizeText = computed(() => {
  const v = t.value
  if (v.status === 'completed') return formatBytes(v.size)
  if (v.size < 0) return formatBytes(v.downloaded)
  return `${formatBytes(v.downloaded)} / ${formatBytes(v.size)}`
})
</script>

<template>
  <div class="task" :class="t.status" :style="{ '--c': color }">
    <div class="ficon"><Icon name="file" :size="20" /></div>

    <div class="main">
      <div class="line1">
        <span class="name" :title="t.filePath || t.name">{{ t.name }}</span>
        <span v-if="t.status === 'running' && t.speed > 0" class="rate">
          {{ formatSpeed(t.speed) }}<span class="eta"> · {{ formatETA(t.eta) }}</span>
        </span>
      </div>
      <div class="bar"><div class="fill" :style="{ width: pct + '%' }"></div></div>
      <div class="line2">
        <span class="prov">{{ providerName(t.provider) }}</span>
        <span class="status">{{ statusText }}</span>
        <span
          v-if="t.status === 'completed' && t.verified"
          class="verified"
          :title="`已按网盘提供的 ${t.verified} 校验，文件完整`"
        >
          <Icon name="check" :size="12" />{{ t.verified }}
        </span>
        <span class="num">{{ sizeText }}</span>
        <span v-if="t.status !== 'completed' && t.size > 0" class="num">{{ pct.toFixed(1) }}%</span>
        <span v-if="t.status === 'running' && t.conns > 0" class="faint conns">{{ t.conns }} 连接</span>
        <span v-if="t.status === 'failed' && t.error" class="err" :title="t.error">{{ t.error }}</span>
      </div>
    </div>

    <div class="actions">
      <button
        v-if="t.status === 'running' || t.status === 'queued'"
        class="ghost icon"
        title="暂停"
        @click="emit('pause', t.id)"
      >
        <Icon name="pause" />
      </button>
      <button v-else-if="t.status === 'paused'" class="ghost icon" title="继续" @click="emit('resume', t.id)">
        <Icon name="play" :size="16" />
      </button>
      <button v-else-if="t.status === 'failed'" class="ghost icon" title="重试" @click="emit('resume', t.id)">
        <Icon name="retry" />
      </button>
      <button v-if="t.status === 'completed'" class="ghost icon" title="打开" @click="emit('openFile', t.id)">
        <Icon name="open" />
      </button>
      <button v-if="!mobile" class="ghost icon" title="打开所在文件夹" @click="emit('openFolder', t.id)">
        <Icon name="folder" />
      </button>
      <button class="ghost icon del" title="删除" @click="emit('remove', t)">
        <Icon name="trash" />
      </button>
    </div>
  </div>
</template>

<style scoped>
.task {
  display: flex;
  align-items: center;
  gap: 14px;
  padding: 12px 14px 12px 16px;
  border-bottom: 1px solid var(--line);
  transition: background 0.15s;
  /* 任务很多时，屏幕外的行不渲染 */
  content-visibility: auto;
  contain-intrinsic-size: auto 70px;
}
.task:hover {
  background: var(--segment-bg);
}
.ficon {
  width: 40px;
  height: 40px;
  border-radius: 12px;
  flex-shrink: 0;
  display: flex;
  align-items: center;
  justify-content: center;
  color: var(--c);
  background: color-mix(in srgb, var(--c) 13%, transparent);
}
.main {
  flex: 1;
  min-width: 0;
  display: flex;
  flex-direction: column;
  gap: 6px;
}
.line1 {
  display: flex;
  align-items: baseline;
  gap: 12px;
  min-width: 0;
}
.name {
  flex: 1;
  min-width: 0;
  font-weight: 550;
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
}
.rate {
  flex-shrink: 0;
  font-size: 13px;
  font-weight: 600;
  color: var(--primary);
  font-variant-numeric: tabular-nums;
}
.eta {
  color: var(--muted);
  font-weight: 500;
}
.bar {
  height: 5px;
  border-radius: 3px;
  background: var(--bar-bg);
  overflow: hidden;
}
.fill {
  height: 100%;
  border-radius: 3px;
  background: var(--faint);
  transition: width 0.5s linear;
}
.running .fill {
  background: linear-gradient(90deg, color-mix(in srgb, var(--primary) 55%, white), var(--primary));
}
.completed .fill {
  background: var(--ok);
}
.failed .fill {
  background: var(--danger);
}
.line2 {
  display: flex;
  align-items: center;
  gap: 10px;
  min-width: 0;
  font-size: 12.5px;
  color: var(--muted);
  white-space: nowrap;
}
.prov {
  color: var(--c);
  font-weight: 600;
}
.running .status {
  color: var(--primary);
}
.completed .status {
  color: var(--ok);
}
.failed .status {
  color: var(--danger);
}
.verified {
  display: inline-flex;
  align-items: center;
  gap: 3px;
  height: 18px;
  padding: 0 6px;
  border-radius: 9px;
  font-size: 11.5px;
  font-weight: 600;
  background: var(--ok-soft);
  color: var(--ok);
}
.num {
  font-variant-numeric: tabular-nums;
}
.err {
  flex: 1;
  min-width: 0;
  overflow: hidden;
  text-overflow: ellipsis;
  color: var(--danger);
}
.actions {
  display: flex;
  gap: 2px;
  flex-shrink: 0;
}
.actions .del:hover:not(:disabled) {
  color: var(--danger);
  background: var(--danger-soft);
}

@media (max-width: 600px) {
  .task {
    gap: 10px;
    padding: 12px 8px 12px 12px;
  }
  .ficon,
  .conns {
    display: none;
  }
  .line1 {
    flex-direction: column;
    align-items: stretch;
    gap: 2px;
  }
  .line2 {
    flex-wrap: wrap;
    row-gap: 2px;
    column-gap: 8px;
  }
  .err {
    flex-basis: 100%;
    white-space: normal;
    display: -webkit-box;
    -webkit-box-orient: vertical;
    -webkit-line-clamp: 2;
    overflow-wrap: anywhere;
  }
  .actions button {
    width: 32px;
  }
}
</style>
