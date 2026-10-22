<script setup lang="ts">
import { computed, onMounted, onUnmounted, ref, watch } from 'vue'
import { Events } from '@wailsio/runtime'
import { DownloadService } from '../../bindings/pandl'
import * as Ev from '../../bindings/events'
import type { Entry, Link } from '../../bindings/pandl/internal/share'
import type { OpenResult } from '../../bindings/pandl/internal/core'
import { errText, formatBytes, providerColor } from '../format'
import { isMobile } from '../platform'
import Icon from './Icon.vue'

const props = defineProps<{
  link: Link
  defaultSaveDir: string
  remaining: number
  canLogin: boolean
  accountVersion: number
}>()
const emit = defineEmits<{ close: []; added: [count: number, errors: string[]]; login: [provider: string] }>()

// 在账号窗口登录/退出后，重新检查这个分享能不能下载
watch(
  () => props.accountVersion,
  async () => {
    if (!result.value?.sessionId) return
    try {
      result.value.downloadNote = await DownloadService.ShareDownloadNote(result.value.sessionId)
    } catch (e) {
      errorText.value = errText(e)
    }
  },
)

interface TNode {
  e: Entry
  depth: number
  open: boolean
  loading: boolean
  loaded: boolean
  error: string
  children: TNode[]
  parent: TNode | null
}

type Phase = 'loading' | 'password' | 'list' | 'error'
const phase = ref<Phase>('loading')
const errorText = ref('')
const pwd = ref(props.link.pwd || '')
const pwdLabel = ref('提取码')
const pwdWrong = ref(false)
const result = ref<OpenResult | null>(null)
const roots = ref<TNode[]>([])
const selected = ref(new Set<string>())
const saveDir = ref(props.defaultSaveDir)
const adding = ref(false)
const pwdInput = ref<HTMLInputElement | null>(null)

let opening: { cancel(): void } | null = null
let addingCall: { cancel(): void } | null = null
const walk = ref<{ folders: number; files: number } | null>(null) // 读取文件夹的进度

const offProgress = Events.On(Ev.AddProgress, (ev) => {
  if (adding.value && ev.data.sessionId === result.value?.sessionId) {
    walk.value = { folders: ev.data.folders, files: ev.data.files }
  }
})

async function open(password: string) {
  phase.value = 'loading'
  errorText.value = ''
  const p = DownloadService.OpenShare(props.link, password)
  opening = p
  try {
    const r = await p
    if (r.needPassword) {
      pwdLabel.value = r.passwordLabel || '提取码'
      pwdWrong.value = r.wrongPassword
      phase.value = 'password'
      setTimeout(() => pwdInput.value?.focus(), 0)
      return
    }
    result.value = r
    roots.value = (r.entries ?? []).map((e) => mkNode(e, 0, null))
    // 默认全选
    selected.value = new Set(roots.value.map((n) => n.e.id))
    phase.value = 'list'
  } catch (e) {
    errorText.value = errText(e)
    phase.value = 'error'
  } finally {
    opening = null
  }
}

function mkNode(e: Entry, depth: number, parent: TNode | null): TNode {
  return { e, depth, open: false, loading: false, loaded: false, error: '', children: [], parent }
}

function submitPwd() {
  if (!pwd.value.trim()) return
  open(pwd.value.trim())
}

async function toggleOpen(n: TNode) {
  if (!n.e.isDir) return
  n.open = !n.open
  if (!n.open || n.loaded || n.loading || !result.value) return
  n.loading = true
  n.error = ''
  try {
    const list = (await DownloadService.ListShareDir(result.value.sessionId, n.e.id)) ?? []
    n.children = list.map((e) => mkNode(e, n.depth + 1, n))
    n.loaded = true
  } catch (e) {
    n.error = errText(e)
    n.open = false
  } finally {
    n.loading = false
  }
}

const rows = computed(() => {
  const out: TNode[] = []
  const walk = (list: TNode[]) => {
    for (const n of list) {
      out.push(n)
      if (n.open) walk(n.children)
    }
  }
  walk(roots.value)
  return out
})

function ancestorSelected(n: TNode): boolean {
  for (let p = n.parent; p; p = p.parent) if (selected.value.has(p.e.id)) return true
  return false
}

function isChecked(n: TNode) {
  return selected.value.has(n.e.id) || ancestorSelected(n)
}

function clearDescendants(n: TNode, set: Set<string>) {
  for (const c of n.children) {
    set.delete(c.e.id)
    clearDescendants(c, set)
  }
}

function toggleCheck(n: TNode) {
  if (ancestorSelected(n)) return // 已经随父文件夹选中
  const set = new Set(selected.value)
  if (set.has(n.e.id)) set.delete(n.e.id)
  else {
    set.add(n.e.id)
    clearDescendants(n, set) // 只保留最上层的选择
  }
  selected.value = set
}

const allChecked = computed(() => roots.value.length > 0 && roots.value.every((n) => selected.value.has(n.e.id)))

function toggleAll() {
  selected.value = allChecked.value ? new Set() : new Set(roots.value.map((n) => n.e.id))
}

// 选中的最上层条目
const picked = computed(() => {
  const out: Entry[] = []
  const walk = (list: TNode[]) => {
    for (const n of list) {
      if (selected.value.has(n.e.id)) out.push(n.e)
      else walk(n.children)
    }
  }
  walk(roots.value)
  return out
})

const summary = computed(() => {
  const files = picked.value.filter((e) => !e.isDir)
  const dirs = picked.value.length - files.length
  const size = files.reduce((s, e) => s + Math.max(0, e.size), 0)
  const parts: string[] = []
  if (files.length > 0) parts.push(`${files.length} 个文件（${formatBytes(size)}）`)
  if (dirs > 0) parts.push(`${dirs} 个文件夹`)
  return parts.length > 0 ? `已选 ${parts.join('、')}` : '还没有选择文件'
})

async function chooseDir() {
  try {
    const d = await DownloadService.ChooseDirectory(saveDir.value)
    if (d) saveDir.value = d
  } catch (e) {
    errorText.value = errText(e)
  }
}

async function download() {
  if (!result.value || picked.value.length === 0) return
  adding.value = true
  walk.value = null
  errorText.value = ''
  const p = DownloadService.AddShareTasks(result.value.sessionId, picked.value, saveDir.value)
  addingCall = p
  try {
    const r = await p
    emit('added', (r.added ?? []).length, r.errors ?? [])
    close()
  } catch (e) {
    errorText.value = addingCall ? errText(e) : '已停止添加'
  } finally {
    adding.value = false
    addingCall = null
  }
}

// 停止读取文件夹（还没有加入任何任务）
function stopAdding() {
  const p = addingCall
  addingCall = null
  p?.cancel()
}

function close() {
  opening?.cancel()
  stopAdding()
  emit('close')
}

onMounted(() => open(props.link.pwd || ''))
onUnmounted(() => {
  offProgress()
  opening?.cancel()
  addingCall?.cancel()
  if (result.value?.sessionId) DownloadService.CloseShare(result.value.sessionId).catch(() => {})
})
</script>

<template>
  <div class="mask">
    <div class="dialog share">
      <div class="dialog-head">
        <span class="prov-chip" :style="{ '--c': providerColor(link.provider) }">{{ link.providerName }}</span>
        <h3 :title="result?.title || link.url">{{ result?.title || '解析分享' }}</h3>
        <span v-if="remaining > 0" class="chip">还有 {{ remaining }} 个</span>
        <button class="ghost icon" title="关闭" @click="close"><Icon name="close" /></button>
      </div>

      <div v-if="phase === 'loading'" class="state"><span class="spinner"></span><span class="muted">正在解析…</span></div>

      <div v-else-if="phase === 'password'" class="pwd">
        <p class="faint small break">{{ link.url }}</p>
        <p>这个分享需要{{ pwdLabel }}，请输入后继续</p>
        <div class="inline">
          <input ref="pwdInput" v-model="pwd" :placeholder="pwdLabel" @keydown.enter="submitPwd" />
          <button class="primary" :disabled="!pwd.trim()" @click="submitPwd">确定</button>
        </div>
        <p v-if="pwdWrong" class="error small">{{ pwdLabel }}不对，请重新输入。</p>
      </div>

      <div v-else-if="phase === 'error'" class="state col">
        <span class="err-icon"><Icon name="alert" :size="26" /></span>
        <p class="error break">{{ errorText }}</p>
        <button @click="open(pwd)"><Icon name="retry" :size="16" />重试</button>
      </div>

      <template v-else>
        <div v-if="result?.downloadNote" class="notice">
          <Icon name="alert" :size="16" />
          <span class="note-text">{{ result.downloadNote }}。可以先查看文件列表。</span>
          <button v-if="canLogin" class="primary small" @click="emit('login', link.provider)">去登录</button>
        </div>
        <div class="tree">
          <div class="row header">
            <label class="check"><input type="checkbox" :checked="allChecked" @change="toggleAll" /> 全选</label>
            <span class="size">大小</span>
          </div>
          <div v-for="n in rows" :key="n.e.id" class="row" :class="{ dir: n.e.isDir }">
            <span class="indent" :style="{ width: n.depth * 18 + 'px' }"></span>
            <input type="checkbox" :checked="isChecked(n)" :disabled="ancestorSelected(n)" @change="toggleCheck(n)" />
            <button v-if="n.e.isDir" class="ghost icon tiny" :title="n.open ? '收起' : '展开'" @click="toggleOpen(n)">
              <span v-if="n.loading" class="spinner small"></span>
              <Icon v-else :name="n.open ? 'chevronDown' : 'chevronRight'" :size="14" />
            </button>
            <span v-else class="tiny-space"></span>
            <span class="ico"><Icon :name="n.e.isDir ? 'folder' : 'file'" :size="16" /></span>
            <span class="name" :title="n.e.path" @click="n.e.isDir ? toggleOpen(n) : toggleCheck(n)">{{ n.e.name }}</span>
            <span v-if="n.error" class="error small">{{ n.error }}</span>
            <span class="size">{{ n.e.isDir ? '' : formatBytes(n.e.size) }}</span>
          </div>
          <div v-if="rows.length === 0" class="state muted">分享里没有文件</div>
        </div>
        <label class="dir-field" :title="saveDir">
          <Icon name="folder" :size="16" />
          <input v-model="saveDir" spellcheck="false" aria-label="保存到" />
          <button v-if="!isMobile" class="ghost small" @click="chooseDir">更改</button>
        </label>
        <p v-if="adding" class="progress small muted">
          <span class="spinner small"></span>
          <span>正在读取文件夹…<template v-if="walk">已读取 {{ walk.folders }} 个文件夹，找到 {{ walk.files }} 个文件</template></span>
          <button class="link" @click="stopAdding">停止</button>
        </p>
        <p v-if="errorText" class="error small">{{ errorText }}</p>
      </template>

      <div class="dialog-foot">
        <span v-if="phase === 'list'" class="summary muted small">{{ summary }}</span>
        <span class="spacer"></span>
        <button @click="close">{{ remaining > 0 ? '跳过' : '取消' }}</button>
        <button
          v-if="phase === 'list'"
          class="primary"
          :disabled="adding || picked.length === 0 || !!result?.downloadNote"
          @click="download"
        >
          <Icon name="download" :size="16" />{{ adding ? '正在添加…' : '下载选中' }}
        </button>
      </div>
    </div>
  </div>
</template>

<style scoped>
.share {
  width: 760px;
  display: flex;
  flex-direction: column;
}
.prov-chip {
  flex-shrink: 0;
  height: 24px;
  padding: 0 10px;
  border-radius: 12px;
  display: inline-flex;
  align-items: center;
  font-size: 12px;
  font-weight: 600;
  color: var(--c);
  background: color-mix(in srgb, var(--c) 14%, transparent);
}
.state {
  display: flex;
  align-items: center;
  justify-content: center;
  gap: 10px;
  padding: 36px 0;
}
.state.col {
  flex-direction: column;
  gap: 4px;
  text-align: center;
}
.err-icon {
  color: var(--danger);
}
.pwd p {
  margin: 6px 0;
}
.inline {
  display: flex;
  gap: 8px;
  margin-top: 10px;
}
.inline input {
  flex: 1;
  max-width: 280px;
}
.notice {
  align-items: center;
  margin: 0 0 12px;
}
.note-text {
  flex: 1;
}
.tree {
  border: 1px solid var(--line);
  border-radius: 14px;
  background: var(--field);
  overflow: auto;
  min-height: 120px;
  max-height: 48vh;
}
.row {
  display: flex;
  align-items: center;
  gap: 8px;
  padding: 7px 12px;
  border-bottom: 1px solid var(--line);
  font-size: 13.5px;
}
.row:last-child {
  border-bottom: none;
}
.row:not(.header):hover {
  background: var(--segment-bg);
}
.row.header {
  position: sticky;
  top: 0;
  z-index: 1;
  background: var(--glass-strong);
  -webkit-backdrop-filter: var(--blur);
  backdrop-filter: var(--blur);
  color: var(--muted);
  font-size: 12.5px;
}
.row.header .check {
  flex: 1;
}
.indent {
  flex-shrink: 0;
}
button.tiny {
  width: 22px;
  height: 22px;
  border-radius: 6px;
}
.tiny-space {
  width: 22px;
  flex-shrink: 0;
}
.ico {
  color: var(--faint);
  display: flex;
}
.row.dir .ico {
  color: #f0a83a;
}
.name {
  flex: 1;
  min-width: 0;
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
  cursor: default;
}
.row.dir .name {
  cursor: pointer;
  font-weight: 550;
}
.size {
  width: 86px;
  flex-shrink: 0;
  text-align: right;
  color: var(--muted);
  font-size: 12.5px;
  font-variant-numeric: tabular-nums;
}
.dir-field {
  display: flex;
  align-items: center;
  gap: 6px;
  height: 36px;
  margin-top: 12px;
  padding: 0 3px 0 10px;
  border-radius: var(--radius-sm);
  background: var(--field);
  border: 1px solid var(--line);
  color: var(--muted);
  cursor: text;
}
.dir-field:focus-within {
  border-color: var(--primary);
  box-shadow: 0 0 0 3px var(--primary-soft);
}
.dir-field input {
  flex: 1;
  min-width: 0;
  height: 32px;
  border: none;
  background: transparent;
  padding: 0 2px;
  font-size: 13px;
  box-shadow: none;
}
.dir-field input:focus {
  background: transparent;
  box-shadow: none;
}
.progress {
  display: flex;
  align-items: center;
  gap: 8px;
}
.summary {
  font-variant-numeric: tabular-nums;
}
@media (max-width: 600px) {
  .tree {
    max-height: 46vh;
  }
  .summary {
    flex-basis: 100%;
  }
  .dialog-foot .spacer {
    display: none;
  }
}
</style>
