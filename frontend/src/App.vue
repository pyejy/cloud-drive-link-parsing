<script setup lang="ts">
import { computed, onMounted, onUnmounted, ref } from 'vue'
import { Clipboard, Events } from '@wailsio/runtime'
import { DownloadService } from '../bindings/pandl'
import * as Ev from '../bindings/events'
import type { TaskView } from '../bindings/pandl/internal/queue'
import type { Settings } from '../bindings/pandl/internal/config'
import type { Link } from '../bindings/pandl/internal/share'
import TaskRow from './components/TaskRow.vue'
import SettingsDialog from './components/SettingsDialog.vue'
import ShareDialog from './components/ShareDialog.vue'
import AccountsDialog from './components/AccountsDialog.vue'
import CaptchaDialog from './components/CaptchaDialog.vue'
import type { AccountView } from '../bindings/pandl/internal/core'
import type { TasksChanged } from '../bindings/pandl'
import Icon from './components/Icon.vue'
import { errText, formatSpeed, providerName } from './format'
import { isMobile, loadPlatform } from './platform'
import { applyTheme, resolvedTheme } from './theme'

const tasks = ref<TaskView[]>([])
const totalSpeed = ref(0)
const running = ref(0)
const settings = ref<Settings | null>(null)
const linkText = ref('')
const saveDir = ref('')
const addErrors = ref<string[]>([])
const adding = ref(false)
const filter = ref<'all' | 'active' | 'done' | 'failed'>('all')
const showSettings = ref(false)
const removing = ref<TaskView | null>(null)
const removeFileToo = ref(false)
const now = ref(Date.now())
const toast = ref('')
const shareQueue = ref<Link[]>([]) // 等待逐个解析的分享链接
const shareDialogKey = ref(0) // 仅切换当前分享时更新，追加链接不重建正在使用的弹窗
const accounts = ref<AccountView[]>([])
const showAccounts = ref(false)
const accountsFocus = ref('') // 打开账号窗口时直接开始登录的网盘
const accountVersion = ref(0) // 每次登录/退出加 1，解析窗口据此重新检查能否下载
const closeAsk = ref<{ unfinished: number } | null>(null) // 点了关闭按钮，询问最小化还是退出
const closeRemember = ref(false)
const index = new Map<string, number>() // 任务 ID -> 在 tasks 里的位置

async function loadAccounts() {
  try {
    accounts.value = (await DownloadService.Accounts()) ?? []
  } catch {
    /* 忽略 */
  }
}

function openAccounts(provider = '') {
  accountsFocus.value = provider
  showAccounts.value = true
}

function onAccountsChanged() {
  accountVersion.value++
  loadAccounts()
}

const canLogin = (provider: string) => accounts.value.some((a) => a.provider === provider && a.canLogin)

// 顶栏只显示各网盘是否已登录（不显示昵称：123 的昵称是手机号）
const loginAccounts = computed(() => accounts.value.filter((a) => a.canLogin))
let toastTimer: ReturnType<typeof setTimeout> | undefined

function showToast(msg: string) {
  toast.value = msg
  clearTimeout(toastTimer)
  toastTimer = setTimeout(() => (toast.value = ''), 4000)
}

async function call(fn: () => Promise<unknown>) {
  try {
    await fn()
  } catch (e) {
    showToast(errText(e))
  }
}

function rebuildIndex() {
  index.clear()
  tasks.value.forEach((t, i) => index.set(t.id, i))
}

// 应用一批任务变化（后台会把短时间内的变化合并成一批发过来）
function applyChanges(c: TasksChanged) {
  const list = tasks.value
  for (const v of c.updated ?? []) {
    const i = index.get(v.id)
    if (i !== undefined) list[i] = v
    else {
      index.set(v.id, list.length)
      list.push(v)
    }
  }
  const removed = c.removed ?? []
  if (removed.length > 0) {
    const gone = new Set(removed)
    tasks.value = list.filter((t) => !gone.has(t.id))
    rebuildIndex()
  }
}

const counts = computed(() => {
  let active = 0
  let done = 0
  let failed = 0
  for (const t of tasks.value) {
    if (t.status === 'completed') done++
    else active++
    if (t.status === 'failed') failed++
  }
  return { all: tasks.value.length, active, done, failed }
})

const shown = computed(() => {
  // 最新添加的排在最上面
  const list = [...tasks.value].reverse()
  if (filter.value === 'active') return list.filter((t) => t.status !== 'completed')
  if (filter.value === 'done') return list.filter((t) => t.status === 'completed')
  if (filter.value === 'failed') return list.filter((t) => t.status === 'failed')
  return list
})

async function addLinks() {
  if (!linkText.value.trim()) return
  adding.value = true
  addErrors.value = []
  try {
    const r = await DownloadService.DetectLinks(linkText.value)
    const shares = r.shares ?? []
    const direct = r.direct ?? []
    const unknown = r.unknown ?? []
    const errors = unknown.map((u) => '无法识别的网盘链接（不是分享链接）：' + u)
    if (shares.length === 0 && direct.length === 0 && unknown.length === 0) errors.push('没有找到链接')
    if (direct.length > 0) {
      const res = await DownloadService.AddDirectLinks(direct, saveDir.value)
      errors.push(...(res.errors ?? []))
      if ((res.added ?? []).length > 0) showToast(`已添加 ${res.added!.length} 个下载`)
    }
    shareQueue.value.push(...shares)
    addErrors.value = errors
    if (errors.length === 0) linkText.value = ''
  } catch (e) {
    addErrors.value = [errText(e)]
  } finally {
    adding.value = false
  }
}

function onShareAdded(count: number, errors: string[]) {
  if (count > 0) showToast(`已添加 ${count} 个下载`)
  if (errors.length > 0) addErrors.value = errors
}

function closeShareDialog() {
  shareQueue.value.shift()
  shareDialogKey.value++ // 连续两条相同链接也应各自重新解析
}

async function pasteFromClipboard() {
  try {
    const text = await Clipboard.Text()
    if (text) linkText.value = linkText.value ? linkText.value + '\n' + text : text
  } catch (e) {
    showToast('读取剪贴板失败：' + errText(e))
  }
}

async function chooseDir() {
  await call(async () => {
    const d = await DownloadService.ChooseDirectory(saveDir.value)
    if (d) saveDir.value = d
  })
}

const pauseTask = (id: string) => call(() => DownloadService.Pause(id))
const resumeTask = (id: string) => call(() => DownloadService.Resume(id))
const openFolder = (id: string) => call(() => DownloadService.OpenFolder(id))
const openFile = (id: string) => call(() => DownloadService.OpenFile(id))
const resumeAll = () => call(() => DownloadService.ResumeAll())
const pauseAll = () => call(() => DownloadService.PauseAll())
const clearCompleted = () => call(() => DownloadService.ClearCompleted())
const retryFailed = () =>
  call(async () => {
    const n = await DownloadService.RetryFailed()
    if (n > 0) showToast(`已重试 ${n} 个失败的任务`)
  })

// 取走剪贴板里识别到的新分享链接，逐个弹出解析窗口
async function takeClipboardLinks() {
  try {
    const links = (await DownloadService.TakeClipboardLinks()) ?? []
    const fresh = links.filter((l) => !shareQueue.value.some((q) => q.provider === l.provider && q.id === l.id))
    if (fresh.length === 0) return
    shareQueue.value.push(...fresh)
    showToast(`从剪贴板识别到 ${fresh.length} 个分享链接`)
  } catch {
    /* 忽略 */
  }
}

// 手机上：切回软件时看一次剪贴板（不在后台轮询），并检查存储权限
const storageWarning = ref('')

async function checkStorage() {
  try {
    storageWarning.value = await DownloadService.StorageStatus()
  } catch {
    /* 忽略 */
  }
}

async function onVisible() {
  if (document.visibilityState !== 'visible' || !isMobile.value) return
  checkStorage()
  try {
    const links = (await DownloadService.CheckClipboard()) ?? []
    const fresh = links.filter((l) => !shareQueue.value.some((q) => q.provider === l.provider && q.id === l.id))
    if (fresh.length > 0) {
      shareQueue.value.push(...fresh)
      showToast(`从剪贴板识别到 ${fresh.length} 个分享链接`)
    }
  } catch {
    /* 忽略 */
  }
}

// 关闭窗口时的选择
async function chooseClose(action: 'tray' | 'quit') {
  const remember = closeRemember.value
  closeAsk.value = null
  if (remember && settings.value) {
    try {
      settings.value = await DownloadService.SaveSettings({ ...settings.value, closeAction: action })
    } catch (e) {
      showToast(errText(e))
    }
  }
  await call(() => (action === 'tray' ? DownloadService.HideToTray() : DownloadService.Quit()))
}

function askRemove(t: TaskView) {
  removing.value = t
  removeFileToo.value = false
}

async function confirmRemove() {
  const t = removing.value
  removing.value = null
  if (t) await call(() => DownloadService.Remove(t.id, removeFileToo.value))
}

// 顶栏的太阳 / 月亮按钮：在浅色和深色之间切换（设置里还可以选“跟随系统”）
async function toggleTheme() {
  if (!settings.value) return
  const next = resolvedTheme.value === 'dark' ? 'light' : 'dark'
  applyTheme(next)
  try {
    settings.value = await DownloadService.SaveSettings({ ...settings.value, theme: next })
  } catch (e) {
    showToast(errText(e))
  }
}

function onSettingsSaved(s: Settings) {
  applyTheme(s.theme)
  if (settings.value && saveDir.value === settings.value.downloadDir) saveDir.value = s.downloadDir
  settings.value = s
  showSettings.value = false
  showToast('设置已保存')
}

const offs: Array<() => void> = []
let clock: ReturnType<typeof setInterval> | undefined

onMounted(async () => {
  offs.push(
    Events.On(Ev.TasksChanged, (e) => applyChanges(e.data)),
    Events.On(Ev.Progress, (e) => {
      const p = e.data
      totalSpeed.value = p.totalSpeed
      running.value = p.running
      for (const it of p.items ?? []) {
        const i = index.get(it.id)
        const t = i === undefined ? undefined : tasks.value[i]
        if (t && t.status === 'running') {
          t.downloaded = it.downloaded
          t.size = it.size
          t.speed = it.speed
          t.eta = it.eta
          t.conns = it.conns
          t.phase = it.phase
        }
      }
    }),
    Events.On(Ev.ClipboardLinks, () => takeClipboardLinks()),
    Events.On(Ev.WindowCloseRequested, (e) => {
      closeRemember.value = false
      closeAsk.value = { unfinished: e.data }
    }),
  )
  clock = setInterval(() => (now.value = Date.now()), 1000)
  loadAccounts()
  await call(async () => {
    settings.value = await DownloadService.GetSettings()
    applyTheme(settings.value.theme)
    saveDir.value = settings.value.downloadDir
    tasks.value = (await DownloadService.ListTasks()) ?? []
    rebuildIndex()
  })
  takeClipboardLinks() // 打开软件前就复制好的链接
  await loadPlatform()
  if (isMobile.value) {
    document.addEventListener('visibilitychange', onVisible)
    onVisible()
  }
})

onUnmounted(() => {
  offs.forEach((off) => off())
  clearInterval(clock)
  document.removeEventListener('visibilitychange', onVisible)
})
</script>

<template>
  <div class="app">
    <CaptchaDialog />
    <header class="topbar">
      <div class="brand">
        <img class="logo" src="/logo.png" alt="" />
        <span class="brand-name">PanDL</span>
        <span class="brand-sub">网盘下载器</span>
      </div>
      <div class="top-actions">
        <div class="speed" :class="{ active: running > 0 }" :title="`正在下载 ${running} 个任务`">
          <Icon name="download" :size="15" />
          <span class="num">{{ formatSpeed(totalSpeed) }}</span>
          <span v-if="running > 0" class="badge">{{ running }}</span>
        </div>
        <button class="accounts-btn" title="账号" @click="openAccounts()">
          <span
            v-for="a in loginAccounts"
            :key="a.provider"
            class="acct"
            :class="{ on: a.loggedIn }"
            :title="`${a.providerName}：${a.loggedIn ? '已登录' : '未登录'}`"
          >
            <i class="dot"></i><span class="acct-name">{{ providerName(a.provider) }}</span>
          </span>
          <Icon v-if="loginAccounts.length === 0" name="user" :size="17" />
        </button>
        <button
          class="icon"
          :title="resolvedTheme === 'dark' ? '切换到浅色' : '切换到深色'"
          :disabled="!settings"
          @click="toggleTheme"
        >
          <Icon :name="resolvedTheme === 'dark' ? 'sun' : 'moon'" />
        </button>
        <button class="icon" title="设置" :disabled="!settings" @click="showSettings = true">
          <Icon name="settings" />
        </button>
      </div>
    </header>

    <section class="composer glass">
      <textarea
        v-model="linkText"
        rows="3"
        placeholder="粘贴分享链接或整段分享文案，自动识别链接和提取码"
        @keydown.ctrl.enter="addLinks"
      ></textarea>
      <div class="composer-bar">
        <label class="dir-field" :title="saveDir">
          <Icon name="folder" :size="16" />
          <input v-model="saveDir" spellcheck="false" aria-label="保存到" />
          <button v-if="!isMobile" class="ghost small" @click="chooseDir">更改</button>
        </label>
        <span class="spacer"></span>
        <button @click="pasteFromClipboard"><Icon name="clipboard" :size="16" />粘贴</button>
        <button class="primary" :disabled="adding || !linkText.trim()" @click="addLinks">
          <Icon name="download" :size="16" />解析下载
        </button>
      </div>
      <p v-if="!isMobile" class="hint">支持百度网盘、夸克网盘、123云盘、Mega 和普通直链 · 复制链接会自动弹出解析 · Ctrl+Enter 解析</p>
      <div v-if="addErrors.length" class="notice danger">
        <Icon name="alert" :size="16" />
        <div>
          <div v-for="(e, i) in addErrors" :key="i">{{ e }}</div>
        </div>
      </div>
      <div v-if="storageWarning" class="notice"><Icon name="alert" :size="16" /><span>{{ storageWarning }}</span></div>
    </section>

    <section class="tasks glass">
      <div class="toolbar">
        <div class="segmented">
          <button :class="{ on: filter === 'all' }" @click="filter = 'all'">全部 <span class="count">{{ counts.all }}</span></button>
          <button :class="{ on: filter === 'active' }" @click="filter = 'active'">进行中 <span class="count">{{ counts.active }}</span></button>
          <button :class="{ on: filter === 'done' }" @click="filter = 'done'">已完成 <span class="count">{{ counts.done }}</span></button>
          <button v-if="counts.failed > 0" :class="{ on: filter === 'failed' }" @click="filter = 'failed'">
            失败 <span class="count">{{ counts.failed }}</span>
          </button>
        </div>
        <span class="spacer"></span>
        <div class="tool-actions">
          <button v-if="counts.failed > 0" class="ghost small" title="重试失败的任务" @click="retryFailed">
            <Icon name="retry" :size="16" /><span class="label">重试失败</span>
          </button>
          <button class="ghost small" title="全部开始" @click="resumeAll"><Icon name="play" :size="15" /><span class="label">全部开始</span></button>
          <button class="ghost small" title="全部暂停" @click="pauseAll"><Icon name="pause" :size="16" /><span class="label">全部暂停</span></button>
          <button class="ghost small" title="清除已完成（不删除文件）" @click="clearCompleted">
            <Icon name="done" :size="16" /><span class="label">清除已完成</span>
          </button>
        </div>
      </div>
      <div class="rows">
        <TaskRow
          v-for="t in shown"
          :key="t.id"
          :task="t"
          :now="t.retryAt ? now : 0"
          :mobile="isMobile"
          @pause="pauseTask"
          @resume="resumeTask"
          @remove="askRemove"
          @open-folder="openFolder"
          @open-file="openFile"
        />
        <div v-if="shown.length === 0" class="empty">
          <img class="empty-logo" src="/logo.png" alt="" />
          <p class="empty-title">{{ tasks.length === 0 ? '还没有下载任务' : '这里没有任务' }}</p>
          <p class="faint small">复制网盘分享链接，PanDL 会自动识别并弹出解析窗口</p>
        </div>
      </div>
    </section>

    <SettingsDialog v-if="showSettings && settings" :settings="settings" @close="showSettings = false" @saved="onSettingsSaved" />

    <ShareDialog
      v-if="shareQueue.length > 0"
      :key="shareDialogKey"
      :link="shareQueue[0]"
      :default-save-dir="saveDir"
      :remaining="shareQueue.length - 1"
      :can-login="canLogin(shareQueue[0].provider)"
      :account-version="accountVersion"
      @added="onShareAdded"
      @login="openAccounts"
      @close="closeShareDialog"
    />

    <AccountsDialog
      v-if="showAccounts"
      :focus="accountsFocus"
      @changed="onAccountsChanged"
      @close="showAccounts = false"
    />

    <div v-if="removing" class="mask" @click.self="removing = null">
      <div class="dialog">
        <div class="dialog-head"><h3>删除任务</h3></div>
        <p class="break">{{ removing.name }}</p>
        <p v-if="removing.status !== 'completed'" class="muted small">未下载完的临时文件会一起删除。</p>
        <label v-else class="check"><input type="checkbox" v-model="removeFileToo" /> 同时删除已下载的文件</label>
        <div class="dialog-foot">
          <button @click="removing = null">取消</button>
          <button class="danger-solid" @click="confirmRemove"><Icon name="trash" :size="16" />删除</button>
        </div>
      </div>
    </div>

    <div v-if="closeAsk" class="mask" @click.self="closeAsk = null">
      <div class="dialog">
        <div class="dialog-head"><h3>关闭 PanDL</h3></div>
        <p v-if="closeAsk.unfinished > 0">还有 {{ closeAsk.unfinished }} 个任务没下载完。</p>
        <p class="muted small">最小化到托盘（屏幕右下角）后会继续下载；退出后，没下完的任务下次打开时自动继续。</p>
        <label class="check remember"><input type="checkbox" v-model="closeRemember" /> 记住我的选择，不再询问（可在设置里修改）</label>
        <div class="dialog-foot">
          <button @click="closeAsk = null">取消</button>
          <button @click="chooseClose('quit')">退出程序</button>
          <button class="primary" @click="chooseClose('tray')">最小化到托盘</button>
        </div>
      </div>
    </div>

    <div v-if="toast" class="toast">{{ toast }}</div>
  </div>
</template>

<style scoped>
.app {
  display: flex;
  flex-direction: column;
  height: 100%;
  max-width: 1440px;
  margin: 0 auto;
  padding: calc(14px + var(--safe-top)) 18px calc(18px + var(--safe-bottom));
  gap: 14px;
}

/* 顶栏 */
.topbar {
  display: flex;
  align-items: center;
  gap: 12px;
}
.brand {
  display: flex;
  align-items: center;
  gap: 9px;
  min-width: 0;
}
.logo {
  width: 30px;
  height: 30px;
  border-radius: 9px;
  box-shadow: 0 6px 14px -6px rgba(47, 107, 255, 0.7);
}
.brand-name {
  font-size: 18px;
  font-weight: 700;
  letter-spacing: -0.01em;
}
.brand-sub {
  color: var(--muted);
  font-size: 13px;
  margin-top: 2px;
}
.top-actions {
  margin-left: auto;
  display: flex;
  align-items: center;
  gap: 8px;
}
.speed {
  display: inline-flex;
  align-items: center;
  gap: 6px;
  height: 34px;
  padding: 0 12px;
  border-radius: var(--radius-sm);
  background: var(--field);
  border: 1px solid var(--line);
  color: var(--muted);
  font-size: 13px;
  font-variant-numeric: tabular-nums;
  white-space: nowrap;
  transition: background 0.2s, color 0.2s;
}
.speed.active {
  color: var(--primary);
  background: var(--primary-soft);
  border-color: transparent;
  font-weight: 600;
}
.speed .badge {
  min-width: 18px;
  height: 18px;
  padding: 0 5px;
  border-radius: 9px;
  background: var(--primary);
  color: #fff;
  font-size: 11px;
  display: inline-flex;
  align-items: center;
  justify-content: center;
}
.accounts-btn {
  gap: 12px;
}
.acct {
  display: inline-flex;
  align-items: center;
  gap: 5px;
  font-size: 12.5px;
  color: var(--faint);
}
.acct .dot {
  width: 7px;
  height: 7px;
  border-radius: 50%;
  background: var(--faint);
  opacity: 0.6;
}
.acct.on {
  color: var(--text);
}
.acct.on .dot {
  background: var(--ok);
  opacity: 1;
  box-shadow: 0 0 0 3px var(--ok-soft);
}

/* 输入区 */
.composer {
  padding: 12px 12px 10px;
}
.composer textarea {
  border: none;
  background: transparent;
  padding: 4px 6px;
  font-size: 14.5px;
  box-shadow: none;
}
.composer textarea:focus {
  background: transparent;
  box-shadow: none;
}
.composer-bar {
  display: flex;
  align-items: center;
  gap: 8px;
  margin-top: 6px;
  flex-wrap: wrap;
}
.dir-field {
  display: flex;
  align-items: center;
  gap: 6px;
  height: 34px;
  padding: 0 3px 0 10px;
  border-radius: var(--radius-sm);
  background: var(--field);
  border: 1px solid var(--line);
  color: var(--muted);
  flex: 0 1 440px;
  min-width: 0;
  cursor: text;
}
.dir-field:focus-within {
  border-color: var(--primary);
  box-shadow: 0 0 0 3px var(--primary-soft);
}
.dir-field input {
  flex: 1;
  min-width: 0;
  height: 30px;
  padding: 0 2px;
  border: none;
  background: transparent;
  font-size: 13px;
  box-shadow: none;
}
.dir-field input:focus {
  background: transparent;
  box-shadow: none;
}
.hint {
  margin: 8px 6px 0;
  font-size: 12px;
  color: var(--faint);
}

/* 任务列表 */
.tasks {
  flex: 1;
  min-height: 0;
  display: flex;
  flex-direction: column;
  overflow: hidden;
}
.toolbar {
  display: flex;
  align-items: center;
  gap: 8px;
  padding: 10px 12px;
  border-bottom: 1px solid var(--line);
}
.tool-actions {
  display: flex;
  gap: 2px;
  flex-shrink: 0;
}
.rows {
  flex: 1;
  overflow: auto;
}
.empty {
  display: flex;
  flex-direction: column;
  align-items: center;
  justify-content: center;
  min-height: 100%;
  padding: 32px 24px;
  text-align: center;
}
.empty-logo {
  width: 54px;
  height: 54px;
  border-radius: 16px;
  margin-bottom: 12px;
  opacity: 0.85;
  box-shadow: 0 14px 30px -14px rgba(47, 107, 255, 0.7);
}
.empty-title {
  margin: 0 0 4px;
  font-size: 15px;
  font-weight: 600;
}
.empty p {
  margin: 0;
}
.remember {
  margin-top: 12px;
  font-size: 13px;
}

/* 手机竖屏 */
@media (max-width: 600px) {
  .app {
    padding: calc(10px + var(--safe-top)) 10px calc(10px + var(--safe-bottom));
    gap: 10px;
  }
  .brand-sub,
  .acct-name,
  .tool-actions .label {
    display: none;
  }
  .top-actions {
    gap: 6px;
  }
  .accounts-btn {
    gap: 8px;
    padding: 0 12px;
  }
  .speed {
    height: 38px;
  }
  .composer {
    padding: 10px;
  }
  .composer-bar .dir-field {
    flex: 1 1 100%;
    height: 38px;
  }
  .composer-bar > button {
    flex: 1;
  }
  .composer-bar .spacer {
    display: none;
  }
  .composer textarea {
    height: 60px;
  }
  .toolbar {
    padding: 8px;
    flex-wrap: wrap;
    row-gap: 4px;
  }
  .segmented {
    flex: 1 1 100%;
  }
  .segmented button {
    flex: 1;
    padding: 0 6px;
  }
  .tool-actions {
    margin-left: auto;
  }
  .tool-actions button {
    width: 36px;
    padding: 0;
  }
}
/* 很窄的手机：顶栏只留 Logo 图标 */
@media (max-width: 420px) {
  .brand-name {
    display: none;
  }
}
</style>
