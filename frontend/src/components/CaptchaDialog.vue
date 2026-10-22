<script setup lang="ts">
import { computed, nextTick, onMounted, onUnmounted, reactive, ref, watch } from 'vue'
import { DownloadService } from '../../bindings/pandl'
import { CaptchaInbox, type CaptchaState } from '../captcha'
import { errText } from '../format'

const state = reactive<CaptchaState>({ pending: [], code: '', error: '', busy: false })
const inbox = new CaptchaInbox({
  PendingCaptchas: async () => (await DownloadService.PendingCaptchas()) ?? [],
  SubmitCaptcha: async (id, code) => { await DownloadService.SubmitCaptcha(id, code) },
  CancelCaptcha: async (id) => { await DownloadService.CancelCaptcha(id) },
}, state, errText)
const current = computed(() => state.pending[0])
const input = ref<HTMLInputElement | null>(null)
let timer: ReturnType<typeof setInterval> | undefined
watch(() => current.value?.id, async () => { await nextTick(); input.value?.focus() })
onMounted(() => {
  inbox.poll()
  timer = setInterval(() => inbox.poll(), 500)
})
onUnmounted(() => { clearInterval(timer); inbox.stop() })
</script>

<template>
  <div v-if="current" class="captcha-mask">
    <form class="captcha-dialog" role="dialog" aria-modal="true" aria-labelledby="captcha-title" @submit.prevent="inbox.answer()">
      <h3 id="captcha-title">百度网盘验证码</h3>
      <p class="prompt">{{ current.prompt }}</p>
      <img :src="current.image" alt="百度网盘验证码" />
      <label for="captcha-code">图片中的字符</label>
      <input id="captcha-code" ref="input" v-model="state.code" maxlength="32" autocomplete="off" spellcheck="false" :disabled="state.busy" />
      <p v-if="state.error" class="error" role="alert">{{ state.error }}</p>
      <p class="hint">{{ state.pending.length > 1 ? `另有 ${state.pending.length - 1} 个请求等待输入。` : '' }}验证码最多等待 3 分钟；取消后可以重新解析或重试任务。</p>
      <div class="buttons">
        <button type="button" :disabled="state.busy" @click="inbox.answer(true)">取消此次验证</button>
        <button class="primary" type="submit" :disabled="state.busy || !state.code.trim()">{{ state.busy ? '正在提交…' : '提交验证码' }}</button>
      </div>
    </form>
  </div>
</template>

<style scoped>
.captcha-mask { position: fixed; inset: 0; z-index: 50; display: flex; align-items: center; justify-content: center; padding: 16px; background: rgba(0, 0, 0, .4); }
.captcha-dialog { width: 420px; max-width: 100%; padding: 22px; border-radius: 10px; background: var(--panel); }
h3 { margin: 0 0 12px; }
.prompt { overflow-wrap: anywhere; }
img { display: block; max-width: 100%; max-height: 200px; margin: 12px 0; background: white; }
label { display: block; margin: 8px 0; }
input { width: 100%; }
.error { color: var(--danger); }
.hint { color: var(--muted); font-size: 12px; }
.buttons { display: flex; justify-content: flex-end; gap: 8px; margin-top: 16px; }
</style>
