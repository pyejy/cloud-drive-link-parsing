// 外观主题：跟随系统 / 浅色 / 深色。实际生效的主题写到 <html data-theme="light|dark">，样式按它切换颜色。
import { ref } from 'vue'

export type ThemePref = '' | 'light' | 'dark' // '' 表示跟随系统

const media = window.matchMedia('(prefers-color-scheme: dark)')
const cacheKey = 'pandl-theme'

// 先用上次记住的选择，避免启动时还没读到设置就先显示另一种颜色
function cached(): ThemePref {
  try {
    const v = localStorage.getItem(cacheKey)
    return v === 'light' || v === 'dark' ? v : ''
  } catch {
    return ''
  }
}
let pref: ThemePref = cached()

// 当前实际生效的主题（手机上用它决定状态栏图标颜色）
export const resolvedTheme = ref<'light' | 'dark'>(media.matches ? 'dark' : 'light')

function resolve() {
  resolvedTheme.value = pref || (media.matches ? 'dark' : 'light')
  document.documentElement.dataset.theme = resolvedTheme.value
}

media.addEventListener('change', resolve)

export function applyTheme(p: string | undefined) {
  pref = p === 'light' || p === 'dark' ? p : ''
  try {
    localStorage.setItem(cacheKey, pref)
  } catch {
    /* 存不了也没关系，设置文件里有 */
  }
  resolve()
}

resolve()
