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
import type { AccountView } from '../bindings/pandl/internal/core'
import { errText, formatSpeed } from './format'

const tasks = ref<TaskView[]>([])
const totalSpeed = ref(0)
const running = ref(0)
const settings = ref<Settings | null>(null)
const linkText = ref('')
const saveDir = ref('')
const addErrors = ref<string[]>([])
const adding = ref(false)
const filter = ref<'all' | 'active' | 'done'>('all')
const showSettings = ref(false)
const removing = ref<TaskView | null>(null)
const removeFileToo = ref(false)
const now = ref(Date.now())
const toast = ref('')
const shareQueue = ref<Link[]>([]) // 等待逐个解析的分享链接
const accounts = ref<AccountView[]>([])
const showAccounts = ref(false)
const accountsFocus = ref('') // 打开账号窗口时直接开始登录的网盘
const accountVersion = ref(0) // 每次登录/退出加 1，解析窗口据此重新检查能否下载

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

function upsert(v: TaskView) {
  const i = tasks.value.findIndex((t) => t.id === v.id)
  if (i >= 0) tasks.value[i] = v
  else tasks.value.push(v)
}

const counts = computed(() => {
  let active = 0
  let done = 0
  for (const t of tasks.value) {
    if (t.status === 'completed') done++
    else active++
  }
  return { all: tasks.value.length, active, done }
})

const shown = computed(() => {
  // 最新添加的排在最上面
  const list = [...tasks.value].reverse()
  if (filter.value === 'active') return list.filter((t) => t.status !== 'completed')
  if (filter.value === 'done') return list.filter((t) => t.status === 'completed')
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
    Events.On(Ev.TaskUpdated, (e) => upsert(e.data)),
    Events.On(Ev.TaskRemoved, (e) => {
      tasks.value = tasks.value.filter((t) => t.id !== e.data)
    }),
    Events.On(Ev.Progress, (e) => {
      const p = e.data
      totalSpeed.value = p.totalSpeed
      running.value = p.running
      for (const it of p.items ?? []) {
        const t = tasks.value.find((x) => x.id === it.id)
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
  )
  clock = setInterval(() => (now.value = Date.now()), 1000)
  loadAccounts()
  await call(async () => {
    settings.value = await DownloadService.GetSettings()
    saveDir.value = settings.value.downloadDir
    tasks.value = (await DownloadService.ListTasks()) ?? []
  })
})

onUnmounted(() => {
  offs.forEach((off) => off())
  clearInterval(clock)
})
</script>

<template>
  <div class="app">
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
        placeholder="粘贴网盘分享链接或下载链接，可以直接粘贴整段分享文案（会自动识别链接和提取码），按 Ctrl+Enter 解析。&#10;支持识别：百度网盘、夸克网盘、123云盘、Mega、普通直链。目前可下载 Mega 和普通直链，其他网盘的下载在后续版本加入。"
        @keydown.ctrl.enter="addLinks"
      ></textarea>
      <div class="add-bar">
        <span class="muted">保存到</span>
        <input class="dir" v-model="saveDir" :title="saveDir" />
        <button @click="chooseDir">更改…</button>
        <span class="spacer"></span>
        <button @click="pasteFromClipboard">从剪贴板粘贴</button>
        <button class="primary" :disabled="adding || !linkText.trim()" @click="addLinks">解析并下载</button>
      </div>
      <ul v-if="addErrors.length" class="errors">
        <li v-for="(e, i) in addErrors" :key="i">{{ e }}</li>
      </ul>
    </section>

    <section class="list panel">
      <div class="toolbar">
        <div class="tabs">
          <button :class="{ on: filter === 'all' }" @click="filter = 'all'">全部 {{ counts.all }}</button>
          <button :class="{ on: filter === 'active' }" @click="filter = 'active'">进行中 {{ counts.active }}</button>
          <button :class="{ on: filter === 'done' }" @click="filter = 'done'">已完成 {{ counts.done }}</button>
        </div>
        <span class="spacer"></span>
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
          :now="now"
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
      :key="shareQueue[0].provider + shareQueue[0].id + shareQueue.length"
      :link="shareQueue[0]"
      :default-save-dir="saveDir"
      :remaining="shareQueue.length - 1"
      :can-login="canLogin(shareQueue[0].provider)"
      :account-version="accountVersion"
      @added="onShareAdded"
      @login="openAccounts"
      @close="shareQueue.shift()"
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
</style>
