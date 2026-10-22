// 显示用的格式化函数

// errText 把调用后端时的错误转成给人看的文字（去掉 “RuntimeError:” 之类的前缀）。
export function errText(e: unknown): string {
  const msg = e instanceof Error ? e.message : String(e)
  return msg.replace(/^\s*(RuntimeError|Error|TypeError)\s*:\s*/i, '')
}

const units = ['B', 'KB', 'MB', 'GB', 'TB']

export function formatBytes(n: number): string {
  if (n < 0 || !Number.isFinite(n)) return '未知'
  let i = 0
  let v = n
  while (v >= 1024 && i < units.length - 1) {
    v /= 1024
    i++
  }
  return `${v.toFixed(i === 0 ? 0 : v < 10 ? 2 : 1)} ${units[i]}`
}

export function formatSpeed(n: number): string {
  if (!n || n <= 0) return '—'
  return formatBytes(n) + '/s'
}

export function formatETA(sec: number): string {
  if (sec < 0 || !Number.isFinite(sec)) return '—'
  if (sec >= 86400) return `${Math.floor(sec / 86400)} 天`
  const h = Math.floor(sec / 3600)
  const m = Math.floor((sec % 3600) / 60)
  const s = Math.floor(sec % 60)
  const pad = (x: number) => String(x).padStart(2, '0')
  return h > 0 ? `${h}:${pad(m)}:${pad(s)}` : `${pad(m)}:${pad(s)}`
}

const providerNames: Record<string, string> = {
  baidu: '百度',
  quark: '夸克',
  pan123: '123',
  mega: 'Mega',
  direct: '直链',
}

export function providerName(id: string): string {
  return providerNames[id] ?? id
}

export function percent(done: number, size: number): number {
  if (size <= 0) return 0
  return Math.min(100, (done / size) * 100)
}

// 各平台的标识色（任务图标、标签用）
const providerColors: Record<string, string> = {
  baidu: '#2f6bff',
  quark: '#7a5cff',
  pan123: '#f08a24',
  mega: '#e5484d',
  direct: '#64748b',
}

export function providerColor(id: string): string {
  return providerColors[id] ?? '#64748b'
}
