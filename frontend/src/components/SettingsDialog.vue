<script setup lang="ts">
import { reactive, ref } from 'vue'
import { DownloadService } from '../../bindings/pandl'
import type { Settings } from '../../bindings/pandl/internal/config'
import { errText } from '../format'
import { isMobile } from '../platform'
import Icon from './Icon.vue'

const props = defineProps<{ settings: Settings }>()
const emit = defineEmits<{ close: []; saved: [s: Settings] }>()

const form = reactive<Settings>({ ...props.settings })
const saving = ref(false)
const error = ref('')

async function browse() {
  try {
    const d = await DownloadService.ChooseDirectory(form.downloadDir)
    if (d) form.downloadDir = d
  } catch (e) {
    error.value = errText(e)
  }
}

async function save() {
  saving.value = true
  error.value = ''
  try {
    const s = await DownloadService.SaveSettings({
      ...form,
      maxConcurrent: Number(form.maxConcurrent),
      connsPerTask: Number(form.connsPerTask),
      speedLimitKB: Number(form.speedLimitKB),
      maxAutoRetries: Number(form.maxAutoRetries),
    })
    emit('saved', s)
  } catch (e) {
    error.value = errText(e)
  } finally {
    saving.value = false
  }
}
</script>

<template>
  <div class="mask" @click.self="emit('close')">
    <div class="dialog settings">
      <div class="dialog-head">
        <h3>设置</h3>
        <button class="ghost icon" title="关闭" @click="emit('close')"><Icon name="close" /></button>
      </div>

      <section class="group">
        <div class="group-title">下载</div>
        <label class="field">
          <span>默认下载目录</span>
          <div class="inline">
            <input v-model="form.downloadDir" spellcheck="false" />
            <button v-if="!isMobile" @click="browse"><Icon name="folder" :size="16" />浏览</button>
          </div>
        </label>
        <div class="grid">
          <label class="field">
            <span>同时下载数</span>
            <input type="number" min="1" max="20" v-model="form.maxConcurrent" />
          </label>
          <label class="field">
            <span>每个任务的连接数</span>
            <input type="number" min="1" max="64" v-model="form.connsPerTask" />
          </label>
          <label class="field">
            <span>全局限速（KB/s）</span>
            <input type="number" min="0" v-model="form.speedLimitKB" />
          </label>
          <label class="field">
            <span>失败后自动重试</span>
            <input type="number" min="0" max="20" v-model="form.maxAutoRetries" />
          </label>
        </div>
        <p class="tip">限速填 0 表示不限速。连接越多通常越快；部分网盘会按会员等级自动减少（例如百度网盘非会员只用 1 个连接，避免被风控）。</p>
      </section>

      <section class="group">
        <div class="group-title">网络</div>
        <label class="field">
          <span>代理地址（重启后生效）</span>
          <input v-model="form.proxy" placeholder="例如 127.0.0.1:7890，留空不使用" spellcheck="false" />
        </label>
      </section>

      <section class="group">
        <div class="group-title">使用习惯</div>
        <label class="field">
          <span>外观</span>
          <select v-model="form.theme">
            <option value="">跟随系统</option>
            <option value="light">浅色</option>
            <option value="dark">深色</option>
          </select>
        </label>
        <label v-if="!isMobile" class="field">
          <span>点窗口右上角的关闭按钮时</span>
          <select v-model="form.closeAction">
            <option value="">每次询问</option>
            <option value="tray">最小化到托盘（继续下载）</option>
            <option value="quit">退出程序（下次打开自动继续下载）</option>
          </select>
        </label>
        <label class="switch-row">
          <span>
            复制分享链接时自动弹出解析窗口
            <small v-if="isMobile">（切回 PanDL 时检查剪贴板）</small>
          </span>
          <input type="checkbox" class="switch" v-model="form.clipboardWatch" />
        </label>
      </section>

      <p v-if="error" class="error small">{{ error }}</p>
      <div class="dialog-foot">
        <button @click="emit('close')">取消</button>
        <button class="primary" :disabled="saving" @click="save">保存</button>
      </div>
    </div>
  </div>
</template>

<style scoped>
.settings {
  width: 540px;
}
.group {
  padding: 14px 0;
  border-top: 1px solid var(--line);
}
.group:first-of-type {
  border-top: none;
  padding-top: 0;
}
.group-title {
  font-size: 12px;
  font-weight: 600;
  letter-spacing: 0.04em;
  color: var(--faint);
  margin-bottom: 10px;
}
.field {
  display: flex;
  flex-direction: column;
  gap: 6px;
  margin-bottom: 10px;
}
.field > span {
  font-size: 13px;
  color: var(--muted);
}
.grid {
  display: grid;
  grid-template-columns: 1fr 1fr;
  column-gap: 12px;
}
.inline {
  display: flex;
  gap: 8px;
}
.inline input {
  flex: 1;
  min-width: 0;
}
.tip {
  margin: 0;
  font-size: 12px;
  color: var(--faint);
}
.switch-row {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 12px;
  padding: 6px 0;
  cursor: pointer;
}
.switch-row small {
  color: var(--faint);
}
</style>
