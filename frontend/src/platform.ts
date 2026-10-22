// 运行平台：手机上隐藏用不了的功能（选择文件夹、打开所在文件夹、托盘相关设置）。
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
      })
      .catch(() => {
        /* 旧版后台没有这个方法：当作电脑版 */
      })
  }
  return loading
}
