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
import { errText, formatSpeed } from './format'
import { isMobile, loadPlatform } from './platform'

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

const loginSummary = computed(() =>
  accounts.value
    .filter((a) => a.loggedIn)
    .map((a) => `${a.providerName}：${a.nickname || '已登录'}`)
    .join('　'),
)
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

function onSettingsSaved(s: Settings) {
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
    <header>
      <div class="title">PanDL <span class="muted">网盘下载器</span></div>
      <div class="stats">
        <span v-if="loginSummary" class="muted">{{ loginSummary }}</span>
        <span>总速度 <b>{{ formatSpeed(totalSpeed) }}</b></span>
        <span>下载中 <b>{{ running }}</b></span>
      </div>
    </header>

    <section class="add panel">
      <textarea
        v-model="linkText"
        rows="3"
        placeholder="粘贴网盘分享链接或下载链接，可以直接粘贴整段分享文案（会自动识别链接和提取码），按 Ctrl+Enter 解析。&#10;支持：百度网盘、夸克网盘、123云盘（在「账号」里扫码登录后下载）、Mega 和普通直链（不用登录）。复制了分享链接时会自动弹出解析窗口。"
        @keydown.ctrl.enter="addLinks"
      ></textarea>
      <div class="add-bar">
        <span class="muted">保存到</span>
        <input class="dir" v-model="saveDir" :title="saveDir" />
        <button v-if="!isMobile" @click="chooseDir">更改…</button>
        <span class="spacer"></span>
        <button @click="pasteFromClipboard">从剪贴板粘贴</button>
        <button class="primary" :disabled="adding || !linkText.trim()" @click="addLinks">解析并下载</button>
      </div>
      <ul v-if="addErrors.length" class="errors">
        <li v-for="(e, i) in addErrors" :key="i">{{ e }}</li>
      </ul>
      <p v-if="storageWarning" class="storage-warning">{{ storageWarning }}</p>
    </section>

    <section class="list panel">
      <div class="toolbar">
        <div class="tabs">
          <button :class="{ on: filter === 'all' }" @click="filter = 'all'">全部 {{ counts.all }}</button>
          <button :class="{ on: filter === 'active' }" @click="filter = 'active'">进行中 {{ counts.active }}</button>
          <button :class="{ on: filter === 'done' }" @click="filter = 'done'">已完成 {{ counts.done }}</button>
          <button v-if="counts.failed > 0" :class="{ on: filter === 'failed' }" @click="filter = 'failed'">
            失败 {{ counts.failed }}
          </button>
        </div>
        <span class="spacer"></span>
        <button v-if="counts.failed > 0" @click="retryFailed">重试失败</button>
        <button @click="resumeAll">全部开始</button>
        <button @click="pauseAll">全部暂停</button>
        <button @click="clearCompleted">清除已完成</button>
        <button @click="openAccounts()">账号</button>
        <button @click="showSettings = true" :disabled="!settings">设置</button>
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
        <div v-if="shown.length === 0" class="empty muted">暂无任务</div>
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
        <h3>删除任务</h3>
        <p class="break">{{ removing.name }}</p>
        <p v-if="removing.status !== 'completed'" class="muted">未下载完的临时文件会一起删除。</p>
        <label v-else class="check"><input type="checkbox" v-model="removeFileToo" /> 同时删除已下载的文件</label>
        <div class="buttons">
          <button @click="removing = null">取消</button>
          <button class="primary" @click="confirmRemove">删除</button>
        </div>
      </div>
    </div>

    <div v-if="closeAsk" class="mask" @click.self="closeAsk = null">
      <div class="dialog">
        <h3>关闭 PanDL</h3>
        <p v-if="closeAsk.unfinished > 0">还有 {{ closeAsk.unfinished }} 个任务没下载完。</p>
        <p class="muted">最小化到托盘（屏幕右下角）后会继续下载；退出后，没下完的任务下次打开时自动继续。</p>
        <label class="check"><input type="checkbox" v-model="closeRemember" /> 记住我的选择，不再询问（可在设置里修改）</label>
        <div class="buttons">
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
  padding: 12px 16px 16px;
  gap: 12px;
}
header {
  display: flex;
  align-items: baseline;
  justify-content: space-between;
}
.title {
  font-size: 18px;
  font-weight: 600;
}
.stats {
  display: flex;
  gap: 18px;
  font-variant-numeric: tabular-nums;
}
.muted {
  color: var(--muted);
  font-weight: normal;
}
.panel {
  background: var(--panel);
  border: 1px solid var(--border);
  border-radius: 10px;
}
.add {
  padding: 12px;
}
.add-bar {
  display: flex;
  align-items: center;
  gap: 8px;
  margin-top: 8px;
  flex-wrap: wrap;
}
.dir {
  flex: 0 1 380px;
  min-width: 120px;
}
.spacer {
  flex: 1;
}
.errors {
  margin: 8px 0 0;
  padding-left: 20px;
  color: var(--danger);
  font-size: 13px;
}
.list {
  flex: 1;
  min-height: 0;
  display: flex;
  flex-direction: column;
}
.toolbar {
  display: flex;
  align-items: center;
  gap: 8px;
  padding: 10px 14px;
  border-bottom: 1px solid var(--border);
  flex-wrap: wrap;
}
.tabs {
  display: flex;
  gap: 4px;
}
.tabs button {
  border-color: transparent;
}
.tabs button.on {
  border-color: var(--primary);
  color: var(--primary);
}
.rows {
  flex: 1;
  overflow: auto;
}
.empty {
  text-align: center;
  padding: 40px 0;
}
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
  padding: 20px 22px;
  width: 440px;
  max-width: 100%;
}
.dialog h3 {
  margin: 0 0 10px;
}
.break {
  word-break: break-all;
}
.check {
  display: flex;
  align-items: center;
  gap: 6px;
  margin: 12px 0;
}
.buttons {
  display: flex;
  justify-content: flex-end;
  gap: 8px;
  margin-top: 16px;
}
.toast {
  position: fixed;
  left: 50%;
  bottom: 24px;
  transform: translateX(-50%);
  background: rgba(30, 30, 30, 0.9);
  color: #fff;
  padding: 8px 16px;
  border-radius: 8px;
  max-width: 80%;
  z-index: 20;
}
.storage-warning {
  margin: 8px 0 0;
  padding: 8px 10px;
  border-radius: 6px;
  background: rgba(217, 119, 6, 0.12);
  color: var(--warn);
  font-size: 13px;
}
/* 手机竖屏 */
@media (max-width: 600px) {
  .app {
    padding: 8px 8px 10px;
    gap: 8px;
  }
  header {
    flex-direction: column;
    align-items: flex-start;
    gap: 4px;
  }
  .stats {
    gap: 12px;
    flex-wrap: wrap;
    font-size: 13px;
  }
  .add {
    padding: 8px;
  }
  .dir {
    flex: 1 1 100%;
  }
  .toolbar {
    padding: 8px;
    gap: 6px;
  }
  .toolbar button {
    padding: 4px 8px;
    font-size: 13px;
  }
}
</style>
