<script setup lang="ts">
import { reactive, ref } from 'vue'
import { DownloadService } from '../../bindings/pandl'
import type { Settings } from '../../bindings/pandl/internal/config'
import { errText } from '../format'
import { isMobile } from '../platform'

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
    <div class="dialog">
      <h3>设置</h3>
      <label>
        <span>默认下载目录</span>
        <div class="inline">
          <input v-model="form.downloadDir" />
          <button v-if="!isMobile" @click="browse">浏览…</button>
        </div>
      </label>
      <label>
        <span>同时下载的任务数</span>
        <input type="number" min="1" max="20" v-model="form.maxConcurrent" />
      </label>
      <label>
        <span>每个任务的连接数</span>
        <input type="number" min="1" max="64" v-model="form.connsPerTask" />
        <small>连接越多通常越快。部分网盘会按会员等级自动减少（例如百度网盘非会员只用 1 个连接，避免被风控）。</small>
      </label>
      <label>
        <span>全局限速（KB/s，0 表示不限速）</span>
        <input type="number" min="0" v-model="form.speedLimitKB" />
      </label>
      <label>
        <span>失败后自动重试次数</span>
        <input type="number" min="0" max="20" v-model="form.maxAutoRetries" />
      </label>
      <label>
        <span>代理地址（如 127.0.0.1:7890，留空不使用，重启后生效）</span>
        <input v-model="form.proxy" placeholder="不使用代理" />
      </label>
      <label v-if="!isMobile">
        <span>点窗口右上角的关闭按钮时</span>
        <select v-model="form.closeAction">
          <option value="">每次询问</option>
          <option value="tray">最小化到托盘（继续下载）</option>
          <option value="quit">退出程序（下次打开自动继续下载）</option>
        </select>
      </label>
      <label class="check">
        <input type="checkbox" v-model="form.clipboardWatch" />
        <span>复制了网盘分享链接时，自动弹出解析窗口</span>
      </label>
      <p v-if="error" class="error">{{ error }}</p>
      <div class="buttons">
        <button @click="emit('close')">取消</button>
        <button class="primary" :disabled="saving" @click="save">保存</button>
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
  padding: 20px 22px;
  width: 520px;
  max-width: 100%;
  max-height: 100%;
  overflow: auto;
}
h3 {
  margin: 0 0 14px;
}
label {
  display: flex;
  flex-direction: column;
  gap: 6px;
  margin-bottom: 14px;
}
label > span {
  font-size: 13px;
  color: var(--muted);
}
small {
  color: var(--muted);
  font-size: 12px;
}
label.check {
  flex-direction: row;
  align-items: center;
}
label.check > span {
  color: inherit;
  font-size: 14px;
}
.inline {
  display: flex;
  gap: 8px;
}
.inline input {
  flex: 1;
  min-width: 0;
}
.buttons {
  display: flex;
  justify-content: flex-end;
  gap: 8px;
}
.error {
  color: var(--danger);
}
</style>
