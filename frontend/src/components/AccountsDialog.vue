<script setup lang="ts">
import { onMounted, onUnmounted, ref } from 'vue'
import { DownloadService } from '../../bindings/pandl'
import type { AccountView, QRView } from '../../bindings/pandl/internal/core'
import { errText, providerColor, providerName } from '../format'
import { isMobile } from '../platform'
import Icon from './Icon.vue'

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
const reveal = ref(false) // 账号名（123 是手机号）默认不显示，点眼睛图标才临时显示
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
  message.value = reveal.value && nickname ? `登录成功：${nickname}` : '登录成功'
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
    <div class="dialog accounts">
      <div class="dialog-head">
        <h3>账号</h3>
        <button
          v-if="accounts.some((x) => x.loggedIn && x.nickname)"
          class="ghost icon"
          :title="reveal ? '隐藏账号名' : '显示账号名'"
          @click="reveal = !reveal"
        >
          <Icon :name="reveal ? 'eyeOff' : 'eye'" />
        </button>
        <button class="ghost icon" title="关闭" @click="emit('close')"><Icon name="close" /></button>
      </div>
      <p class="faint small intro">
        {{
          isMobile
            ? '登录凭证只加密保存在这台手机上（密钥由系统的安全存储保管），不会上传到任何地方。'
            : '登录凭证只加密保存在这台电脑上（绑定当前 Windows 用户），不会上传到任何地方。'
        }}
      </p>

      <div v-for="a in accounts" :key="a.provider" class="acc" :style="{ '--c': providerColor(a.provider) }">
        <div class="line">
          <span class="pico">{{ providerName(a.provider).slice(0, 1) }}</span>
          <div class="who">
            <div class="pname">{{ a.providerName }}</div>
            <div class="sub">
              <template v-if="a.loggedIn">
                <span class="nick"><i class="dot"></i>{{ reveal && a.nickname ? a.nickname : '已登录' }}</span>
                <span v-if="a.vip" class="chip warn">{{ a.vip }}</span>
                <span v-else class="faint">非会员</span>
                <span v-if="a.expiresAt" class="faint">有效期至 {{ expiry(a.expiresAt) }}</span>
              </template>
              <span v-else-if="a.canLogin" class="faint">未登录</span>
              <span v-else class="faint">{{ a.note }}</span>
            </div>
          </div>
          <div class="acts">
            <template v-if="a.loggedIn">
              <button class="ghost icon" title="刷新账号信息" :disabled="busy" @click="refresh(a.provider)"><Icon name="retry" /></button>
              <button class="ghost icon del" title="退出登录" @click="logout(a)"><Icon name="logout" /></button>
            </template>
            <template v-else-if="a.canLogin">
              <button class="ghost small" title="粘贴登录凭证" @click="showToken(a.provider)"><Icon name="key" :size="15" />凭证</button>
              <button class="primary small" @click="startQR(a.provider)"><Icon name="scan" :size="15" />扫码登录</button>
            </template>
          </div>
        </div>

        <div v-if="active === a.provider && mode === 'qr'" class="login">
          <div class="qr">
            <img v-if="qr" :src="qr.image" alt="登录二维码" :class="{ dim: qrState === 'expired' || qrState === 'rejected' }" />
            <div v-else class="qr-placeholder"><span class="spinner"></span></div>
          </div>
          <div class="qr-info">
            <p class="qr-hint">{{ qr?.hint || '请扫码登录' }}</p>
            <p v-if="isMobile" class="faint small">在本机登录：先截屏保存二维码，再打开网盘 App 的「扫一扫」，从相册里选这张截图。</p>
            <p class="qr-state" :class="{ ok: qrState === 'scanned' }">{{ stateText[qrState] || '' }}</p>
            <div class="row-btns">
              <button v-if="qrState === 'expired' || qrState === 'rejected' || error" class="primary small" @click="startQR(a.provider)">
                <Icon name="retry" :size="15" />刷新二维码
              </button>
              <button class="small" @click="cancelLogin">取消</button>
            </div>
          </div>
        </div>

        <div v-if="active === a.provider && mode === 'token'" class="login token">
          <p class="faint small">{{ tokenHelp[a.provider]?.text || '粘贴登录凭证' }}</p>
          <textarea v-model="tokenInput" rows="3" :placeholder="tokenHelp[a.provider]?.placeholder || ''"></textarea>
          <div class="row-btns">
            <button class="primary small" :disabled="busy || !tokenInput.trim()" @click="submitToken">登录</button>
            <button class="small" @click="cancelLogin">取消</button>
          </div>
        </div>
      </div>

      <p v-if="message" class="ok small">{{ message }}</p>
      <p v-if="error" class="error small">{{ error }}</p>
    </div>
  </div>
</template>

<style scoped>
.accounts {
  width: 620px;
}
.intro {
  margin: -6px 0 12px;
}
.acc {
  padding: 12px 14px;
  margin-bottom: 10px;
  border-radius: 16px;
  background: var(--field);
  border: 1px solid var(--line);
}
.line {
  display: flex;
  align-items: center;
  gap: 12px;
}
.pico {
  width: 36px;
  height: 36px;
  border-radius: 11px;
  flex-shrink: 0;
  display: flex;
  align-items: center;
  justify-content: center;
  font-weight: 700;
  font-size: 15px;
  color: var(--c);
  background: color-mix(in srgb, var(--c) 14%, transparent);
}
.who {
  flex: 1;
  min-width: 0;
}
.pname {
  font-weight: 600;
}
.sub {
  display: flex;
  align-items: center;
  gap: 8px;
  flex-wrap: wrap;
  margin-top: 2px;
  font-size: 12.5px;
}
.nick {
  display: inline-flex;
  align-items: center;
  gap: 6px;
  color: var(--text);
}
.nick .dot {
  width: 7px;
  height: 7px;
  border-radius: 50%;
  background: var(--ok);
  box-shadow: 0 0 0 3px var(--ok-soft);
}
.acts {
  display: flex;
  align-items: center;
  gap: 6px;
  flex-shrink: 0;
}
.acts .del:hover:not(:disabled) {
  color: var(--danger);
  background: var(--danger-soft);
}
.login {
  display: flex;
  gap: 16px;
  margin-top: 12px;
  padding-top: 12px;
  border-top: 1px solid var(--line);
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
  width: 176px;
  height: 176px;
  border-radius: 14px;
  background: #fff;
  border: 1px solid var(--line);
  display: block;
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
  margin: 4px 0;
}
.qr-hint {
  font-weight: 550;
}
.qr-state {
  color: var(--muted);
  font-size: 13px;
}
.qr-state.ok {
  color: var(--ok);
}
.row-btns {
  display: flex;
  gap: 8px;
  margin-top: 10px;
}
@media (max-width: 600px) {
  .line {
    flex-wrap: wrap;
  }
  .acts {
    width: 100%;
    justify-content: flex-end;
  }
  .acts:empty {
    display: none;
  }
  .login {
    flex-direction: column;
    align-items: center;
    text-align: center;
  }
  .login.token {
    align-items: stretch;
    text-align: left;
  }
  .row-btns {
    justify-content: center;
  }
  .qr img,
  .qr-placeholder {
    width: 200px;
    height: 200px;
  }
}
</style>
