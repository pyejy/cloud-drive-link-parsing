// 独立于弹窗生命周期的收件箱；版本号阻止旧轮询覆盖提交/取消后的状态。
export interface CaptchaPrompt {
  id: string
  provider: string
  prompt: string
  image: string
  expiresAt: number
}

export interface CaptchaState {
  pending: CaptchaPrompt[]
  code: string
  error: string
  busy: boolean
}

interface CaptchaAPI {
  PendingCaptchas(): Promise<CaptchaPrompt[]>
  SubmitCaptcha(id: string, code: string): Promise<void>
  CancelCaptcha(id: string): Promise<void>
}

export class CaptchaInbox {
  private version = 0
  private polling = false
  private stopped = false

  constructor(private api: CaptchaAPI, private state: CaptchaState, private describeError: (e: unknown) => string) {}

  async poll() {
    if (this.polling || this.stopped || this.state.busy) return
    this.polling = true
    const version = this.version
    try {
      const pending = (await this.api.PendingCaptchas()) ?? []
      if (this.stopped || version !== this.version) return
      const changed = pending[0]?.id !== this.state.pending[0]?.id
      this.state.pending = pending
      if (changed) {
        this.state.code = ''
        this.state.error = ''
      }
    } catch (e) {
      if (!this.stopped && version === this.version && this.state.pending.length) this.state.error = this.describeError(e)
    } finally {
      this.polling = false
    }
  }

  async answer(cancel = false) {
    const challenge = this.state.pending[0]
    if (!challenge || this.state.busy || this.stopped) return
    const code = this.state.code.trim()
    if (!cancel && (!code || [...code].length > 32)) {
      this.state.error = '请输入 1–32 个字符的验证码'
      return
    }
    ++this.version
    this.state.busy = true
    this.state.error = ''
    try {
      if (cancel) await this.api.CancelCaptcha(challenge.id)
      else await this.api.SubmitCaptcha(challenge.id, code)
      if (this.stopped) return
      this.state.pending = this.state.pending.filter((p) => p.id !== challenge.id)
      this.state.code = ''
    } catch (e) {
      if (!this.stopped) this.state.error = this.describeError(e)
    } finally {
      this.state.busy = false
    }
    await this.poll()
  }

  stop() {
    this.stopped = true
    ++this.version
  }
}
