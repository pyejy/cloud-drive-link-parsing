<script setup lang="ts">
import { onMounted, onUnmounted, ref } from 'vue'
import { DownloadService } from '../../bindings/pandl'
import type { AccountView, QRView } from '../../bindings/pandl/internal/core'
import { errText } from '../format'
import { isMobile } from '../platform'

const props = defineProps<{ focus?: string }>()
const emit = defineEmits<{ close: []; changed: [] }>()

const accounts = ref<AccountView[]>([])
const active = ref('') // 正在登录的网盘
const mode = ref<'qr' | 'token'>('qr')
const qr = ref<QRView | null>(null)
const qrState = ref('')
const tokenInput = ref('')
const message = ref('')
const error = ref('')
const busy = ref(false)
let pollTimer: ReturnType<typeof setTimeout> | undefined
let alive = true

// 各网盘“粘贴凭证”的说明
const tokenHelp: Record<string, { text: string; placeholder: string }> = {
  pan123: {
    text: '备用方式：在浏览器里登录 123云盘网页版，按 F12 打开开发者工具 → 应用（Application）→ 本地存储（Local Storage）→ 选择 123pan 的网址 → 复制 authorToken 的值，粘贴到下面。',
    placeholder: '粘贴 authorToken',
  },
  baidu: {
    text: '备用方式：在浏览器里登录百度网盘网页版，按 F12 打开开发者工具 → 应用（Application）→ Cookie → https://pan.baidu.com → 复制 BDUSS 和 STOKEN 的值，按「BDUSS=…; STOKEN=…」的格式粘贴（只粘贴 BDUSS 的值也可以）。',
    placeholder: 'BDUSS=…; STOKEN=…',
  },
  quark: {
    text: '备用方式：在浏览器里登录夸克网盘网页版，按 F12 打开开发者工具 → 网络（Network）→ 刷新页面后点任意一个发往 drive-pc.quark.cn 的请求 → 在请求头（Request Headers）里复制整段 Cookie，粘贴到下面。',
    placeholder: '__pus=…; __puus=…; …',
  },
}

const stateText: Record<string, string> = {
  waiting: '等待扫码…',
  scanned: '已扫码，请在手机上点击确认',
  expired: '二维码已过期',
  rejected: '已在手机上取消',
}

async function load() {
  try {
    accounts.value = (await DownloadService.Accounts()) ?? []
  } catch (e) {
    error.value = errText(e)
  }
}

function stopPolling() {
  clearTimeout(pollTimer)
  pollTimer = undefined
}

async function startQR(provider: string) {
  stopPolling()
  active.value = provider
  mode.value = 'qr'
  qr.value = null
  qrState.value = ''
  error.value = ''
  message.value = ''
  try {
    qr.value = await DownloadService.StartQRLogin(provider)
    qrState.value = 'waiting'
    schedulePoll()
  } catch (e) {
    error.value = errText(e)
  }
}

function schedulePoll() {
  pollTimer = setTimeout(poll, 1500)
}

async function poll() {
  if (!alive || !qr.value) return
  try {
    const r = await DownloadService.PollQRLogin(active.value, qr.value.id)
    qrState.value = r.state
    if (r.state === 'confirmed') {
      finishLogin(r.account?.nickname)
      return
    }
    if (r.state === 'expired' || r.state === 'rejected') return
  } catch (e) {
    error.value = errText(e)
  }
  if (alive) schedulePoll()
}

function finishLogin(nickname?: string) {
  stopPolling()
  message.value = `登录成功${nickname ? '：' + nickname : ''}`
  active.value = ''
  qr.value = null
  tokenInput.value = ''
  load()
  emit('changed')
}

function showToken(provider: string) {
  stopPolling()
  active.value = provider
  mode.value = 'token'
  error.value = ''
  message.value = ''
}

async function submitToken() {
  if (!tokenInput.value.trim()) return
  busy.value = true
  error.value = ''
  try {
    const v = await DownloadService.LoginWithToken(active.value, tokenInput.value)
    finishLogin(v.nickname)
  } catch (e) {
    error.value = errText(e)
  } finally {
    busy.value = false
  }
}

async function refresh(provider: string) {
  busy.value = true
  error.value = ''
  message.value = ''
  try {
    await DownloadService.RefreshAccount(provider)
    message.value = '账号信息已刷新，登录有效'
  } catch (e) {
    error.value = errText(e)
  } finally {
    busy.value = false
    load()
    emit('changed')
  }
}

async function logout(a: AccountView) {
  if (!confirm(`退出 ${a.providerName} 的登录？本机保存的登录凭证会被删除。`)) return
  try {
    await DownloadService.Logout(a.provider)
    message.value = '已退出登录'
  } catch (e) {
    error.value = errText(e)
  }
  load()
  emit('changed')
}

function cancelLogin() {
  stopPolling()
  active.value = ''
  qr.value = null
}

function expiry(ts: number) {
  if (!ts) return ''
  const d = new Date(ts * 1000)
  return `${d.getFullYear()}-${String(d.getMonth() + 1).padStart(2, '0')}-${String(d.getDate()).padStart(2, '0')}`
}

onMounted(async () => {
  await load()
  const f = accounts.value.find((a) => a.provider === props.focus)
  if (f && f.canLogin && !f.loggedIn) startQR(f.provider)
})
onUnmounted(() => {
  alive = false
  stopPolling()
})
</script>

<template>
  <div class="mask" @click.self="emit('close')">
    <div class="dialog">
      <h3>账号</h3>
      <p v-if="isMobile" class="muted small">登录凭证只加密保存在这台手机上（密钥由系统的安全存储保管），不会上传到任何地方。</p>
      <p v-else class="muted small">登录凭证只加密保存在这台电脑上（绑定当前 Windows 用户），不会上传到任何地方。</p>

      <div v-for="a in accounts" :key="a.provider" class="account">
        <div class="line">
          <span class="badge">{{ a.providerName }}</span>
          <template v-if="a.loggedIn">
            <span class="name">{{ a.nickname || '已登录' }}</span>
            <span v-if="a.vip" class="vip">{{ a.vip }}</span>
            <span v-else class="muted small">非会员</span>
            <span v-if="a.expiresAt" class="muted small">登录有效期至 {{ expiry(a.expiresAt) }}</span>
            <span class="spacer"></span>
            <button :disabled="busy" @click="refresh(a.provider)">刷新</button>
            <button class="danger" @click="logout(a)">退出登录</button>
          </template>
          <template v-else-if="a.canLogin">
            <span class="muted">未登录</span>
            <span class="spacer"></span>
            <button class="primary" @click="startQR(a.provider)">扫码登录</button>
            <button @click="showToken(a.provider)">粘贴凭证</button>
          </template>
          <template v-else>
            <span class="muted small">{{ a.note }}</span>
          </template>
        </div>

        <div v-if="active === a.provider && mode === 'qr'" class="login">
          <div class="qr">
            <img v-if="qr" :src="qr.image" alt="登录二维码" :class="{ dim: qrState === 'expired' || qrState === 'rejected' }" />
            <div v-else class="qr-placeholder muted">正在生成二维码…</div>
          </div>
          <div class="qr-info">
            <p>{{ qr?.hint || '请扫码登录' }}</p>
            <p v-if="isMobile" class="small">在本机上登录：先截屏保存这个二维码，再打开网盘 App 的「扫一扫」，选择相册里的截图识别。</p>
            <p :class="{ ok: qrState === 'scanned' }">{{ stateText[qrState] || '' }}</p>
            <div class="row-btns">
              <button v-if="qrState === 'expired' || qrState === 'rejected' || error" class="primary" @click="startQR(a.provider)">刷新二维码</button>
              <button @click="cancelLogin">取消</button>
            </div>
          </div>
        </div>

        <div v-if="active === a.provider && mode === 'token'" class="login token">
          <p class="small">{{ tokenHelp[a.provider]?.text || '粘贴登录凭证' }}</p>
          <textarea v-model="tokenInput" rows="3" :placeholder="tokenHelp[a.provider]?.placeholder || ''"></textarea>
          <div class="row-btns">
            <button class="primary" :disabled="busy || !tokenInput.trim()" @click="submitToken">登录</button>
            <button @click="cancelLogin">取消</button>
          </div>
        </div>
      </div>

      <p v-if="message" class="ok">{{ message }}</p>
      <p v-if="error" class="error">{{ error }}</p>
      <div class="buttons">
        <button @click="emit('close')">关闭</button>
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
  z-index: 30;
}
.dialog {
  background: var(--panel);
  border-radius: 10px;
  padding: 20px 22px;
  width: 640px;
  max-width: 100%;
  max-height: 100%;
  overflow: auto;
}
h3 {
  margin: 0 0 6px;
}
.muted {
  color: var(--muted);
}
.small {
  font-size: 12px;
}
.account {
  border: 1px solid var(--border);
  border-radius: 8px;
  padding: 10px 12px;
  margin: 10px 0;
}
.line {
  display: flex;
  align-items: center;
  gap: 8px;
  flex-wrap: wrap;
}
.badge {
  font-size: 12px;
  padding: 2px 8px;
  border-radius: 10px;
  background: var(--primary);
  color: #fff;
}
.name {
  font-weight: 600;
}
.vip {
  font-size: 12px;
  padding: 1px 6px;
  border-radius: 6px;
  background: rgba(217, 119, 6, 0.15);
  color: var(--warn);
}
.spacer {
  flex: 1;
}
.login {
  display: flex;
  gap: 16px;
  margin-top: 12px;
}
.login.token {
  flex-direction: column;
  gap: 8px;
}
.login.token p {
  margin: 0;
}
.qr img,
.qr-placeholder {
  width: 180px;
  height: 180px;
  border: 1px solid var(--border);
  border-radius: 8px;
  background: #fff;
}
.qr-placeholder {
  display: flex;
  align-items: center;
  justify-content: center;
}
.qr img.dim {
  opacity: 0.2;
}
.qr-info p {
  margin: 6px 0;
}
.row-btns {
  display: flex;
  gap: 8px;
  margin-top: 8px;
}
.ok {
  color: var(--ok);
}
.error {
  color: var(--danger);
  word-break: break-all;
}
.buttons {
  display: flex;
  justify-content: flex-end;
  margin-top: 10px;
}
</style>
