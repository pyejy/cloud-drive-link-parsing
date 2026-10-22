// 运行平台：手机上隐藏用不了的功能（选择文件夹、打开所在文件夹、托盘相关设置），并处理状态栏。
import { computed, ref } from 'vue'
import { DownloadService } from '../bindings/pandl'

export const platform = ref('')
export const isMobile = computed(() => platform.value === 'android' || platform.value === 'ios')

let loading: Promise<void> | null = null

export function loadPlatform(): Promise<void> {
  if (!loading) {
    loading = DownloadService.Platform()
      .then((p) => {
        platform.value = p
        if (isMobile.value) setupMobileChrome()
      })
      .catch(() => {
        /* 旧版后台没有这个方法：当作电脑版 */
      })
  }
  return loading
}

// 手机上界面铺满整个屏幕（包括状态栏下面）：读取状态栏 / 手势条的高度留出空白，
// 并让状态栏图标颜色跟随浅色 / 深色主题。
function setupMobileChrome() {
  const dark = window.matchMedia('(prefers-color-scheme: dark)')
  const apply = async () => {
    try {
      const raw = await DownloadService.SafeArea()
      const sa = raw ? JSON.parse(raw) : {}
      const ratio = window.devicePixelRatio || 1
      const root = document.documentElement.style
      root.setProperty('--safe-top', `${Math.round((sa.top || 0) / ratio)}px`)
      root.setProperty('--safe-bottom', `${Math.round((sa.bottom || 0) / ratio)}px`)
    } catch {
      /* 忽略 */
    }
    DownloadService.SetStatusBarDark(!dark.matches).catch(() => {})
  }
  apply()
  dark.addEventListener('change', apply)
  window.addEventListener('resize', apply)
}
