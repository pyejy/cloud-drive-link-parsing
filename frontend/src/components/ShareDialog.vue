<script setup lang="ts">
import { computed, onMounted, onUnmounted, ref, watch } from 'vue'
import { Events } from '@wailsio/runtime'
import { DownloadService } from '../../bindings/pandl'
import * as Ev from '../../bindings/events'
import type { Entry, Link } from '../../bindings/pandl/internal/share'
import type { OpenResult } from '../../bindings/pandl/internal/core'
import { errText, formatBytes } from '../format'
import { isMobile } from '../platform'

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
  let text = `已选 ${files.length} 个文件（${formatBytes(size)}）`
  if (dirs > 0) text += `、${dirs} 个文件夹`
  return text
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
    <div class="dialog">
      <div class="head">
        <span class="badge">{{ link.providerName }}</span>
        <span class="title" :title="result?.title || link.url">{{ result?.title || link.url }}</span>
        <span v-if="remaining > 0" class="muted">（还有 {{ remaining }} 个链接待解析）</span>
      </div>

      <div v-if="phase === 'loading'" class="center muted">正在解析…</div>

      <div v-else-if="phase === 'password'" class="pwd">
        <p class="muted break">{{ link.url }}</p>
        <p>这个分享需要{{ pwdLabel }}，请输入后继续：</p>
        <div class="inline">
          <input ref="pwdInput" v-model="pwd" :placeholder="pwdLabel" @keydown.enter="submitPwd" />
          <button class="primary" :disabled="!pwd.trim()" @click="submitPwd">确定</button>
        </div>
        <p v-if="pwdWrong" class="error">{{ pwdLabel }}不对，请重新输入。</p>
      </div>

      <div v-else-if="phase === 'error'" class="center">
        <p class="error break">{{ errorText }}</p>
        <button @click="open(pwd)">重试</button>
      </div>

      <template v-else>
        <p v-if="result?.downloadNote" class="note">
          {{ result.downloadNote }}。目前可以先查看文件列表。
          <button v-if="canLogin" class="primary small-btn" @click="emit('login', link.provider)">去登录</button>
        </p>
        <div class="tree">
          <div class="row header">
            <label class="check"><input type="checkbox" :checked="allChecked" @change="toggleAll" /> 全选</label>
            <span class="size">大小</span>
          </div>
          <div v-for="n in rows" :key="n.e.id" class="row">
            <span class="indent" :style="{ width: n.depth * 20 + 'px' }"></span>
            <input type="checkbox" :checked="isChecked(n)" :disabled="ancestorSelected(n)" @change="toggleCheck(n)" />
            <span v-if="n.e.isDir" class="arrow" @click="toggleOpen(n)">{{ n.loading ? '…' : n.open ? '▾' : '▸' }}</span>
            <span v-else class="arrow"></span>
            <span class="name" :class="{ dir: n.e.isDir }" :title="n.e.path" @click="n.e.isDir ? toggleOpen(n) : toggleCheck(n)">
              {{ n.e.isDir ? '📁 ' : '' }}{{ n.e.name }}
            </span>
            <span v-if="n.error" class="error small">{{ n.error }}</span>
            <span class="size">{{ n.e.isDir ? '' : formatBytes(n.e.size) }}</span>
          </div>
          <div v-if="rows.length === 0" class="center muted">分享里没有文件</div>
        </div>
        <div class="footer">
          <span class="muted">保存到</span>
          <input class="dir" v-model="saveDir" :title="saveDir" />
          <button v-if="!isMobile" @click="chooseDir">更改…</button>
        </div>
        <p v-if="adding" class="muted">
          正在读取文件夹…<template v-if="walk">已读取 {{ walk.folders }} 个文件夹，找到 {{ walk.files }} 个文件</template>
          <button class="small-btn" @click="stopAdding">停止</button>
        </p>
        <p v-if="errorText" class="error">{{ errorText }}</p>
      </template>

      <div class="buttons">
        <span v-if="phase === 'list'" class="muted">{{ summary }}</span>
        <span class="spacer"></span>
        <button @click="close">{{ remaining > 0 ? '跳过' : '取消' }}</button>
        <button
          v-if="phase === 'list'"
          class="primary"
          :disabled="adding || picked.length === 0 || !!result?.downloadNote"
          @click="download"
        >
          {{ adding ? '正在添加…' : '下载选中' }}
        </button>
      </div>
    </div>
  </div>
</template>

<style scoped>
.mask {
  position: fixed;
  inset: 0;
  background: rgba(0, 0, 0, 0.35);
  display: flex;
  align-items: center;
  justify-content: center;
  padding: 16px;
  z-index: 10;
}
.dialog {
  background: var(--panel);
  border-radius: 10px;
  padding: 18px 20px;
  width: 760px;
  max-width: 100%;
  max-height: 100%;
  display: flex;
  flex-direction: column;
  gap: 10px;
}
.head {
  display: flex;
  align-items: center;
  gap: 8px;
  min-width: 0;
}
.badge {
  flex-shrink: 0;
  font-size: 12px;
  padding: 2px 8px;
  border-radius: 10px;
  background: var(--primary);
  color: #fff;
}
.title {
  font-weight: 600;
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
}
.muted {
  color: var(--muted);
}
.center {
  text-align: center;
  padding: 30px 0;
}
.break {
  word-break: break-all;
}
.pwd p {
  margin: 6px 0;
}
.inline,
.footer {
  display: flex;
  gap: 8px;
  align-items: center;
}
.inline input {
  width: 220px;
}
.dir {
  flex: 1;
  min-width: 0;
}
.note {
  margin: 0;
  padding: 8px 10px;
  border-radius: 6px;
  background: rgba(217, 119, 6, 0.12);
  color: var(--warn);
  font-size: 13px;
}
.small-btn {
  margin-left: 8px;
  padding: 2px 10px;
  font-size: 12px;
}
.tree {
  border: 1px solid var(--border);
  border-radius: 8px;
  overflow: auto;
  min-height: 120px;
  max-height: 50vh;
}
.row {
  display: flex;
  align-items: center;
  gap: 6px;
  padding: 5px 10px;
  border-bottom: 1px solid var(--border);
  font-size: 13px;
}
.row.header {
  position: sticky;
  top: 0;
  background: var(--panel);
  color: var(--muted);
}
.check {
  display: flex;
  align-items: center;
  gap: 6px;
  flex: 1;
}
.indent {
  flex-shrink: 0;
}
.arrow {
  width: 14px;
  flex-shrink: 0;
  cursor: pointer;
  color: var(--muted);
  text-align: center;
}
.name {
  flex: 1;
  min-width: 0;
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
  cursor: default;
}
.name.dir {
  cursor: pointer;
}
.size {
  width: 90px;
  flex-shrink: 0;
  text-align: right;
  color: var(--muted);
  font-variant-numeric: tabular-nums;
}
.buttons {
  display: flex;
  align-items: center;
  gap: 8px;
}
.spacer {
  flex: 1;
}
.error {
  color: var(--danger);
  margin: 0;
}
.small {
  font-size: 12px;
}
</style>
