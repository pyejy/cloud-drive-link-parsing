import assert from 'node:assert/strict'
import { readFileSync } from 'node:fs'
import test from 'node:test'
import { compile } from '@vue/compiler-dom'
import * as Vue from 'vue'

// 在内存渲染器中执行 App.vue 的实际 ShareDialog 模板和关闭处理函数。
// 无需浏览器或网盘账号；关注追加链接时的组件状态，以及同链接切换时的生命周期。
const source = readFileSync(process.env.PANDL_APP_SOURCE || new URL('../src/App.vue', import.meta.url), 'utf8')
const dialogTemplate = source.match(/<ShareDialog\s[\s\S]*?\/>/)?.[0]
assert.ok(dialogTemplate, 'App.vue 应包含分享弹窗')
const render = new Function('Vue', compile(`<div>${dialogTemplate}</div>`, {
  mode: 'function', prefixIdentifiers: true,
}).code)(Vue)

function node(text = '') {
  return { text, children: [], parent: null }
}

const renderer = Vue.createRenderer({
  createElement: () => node(),
  createText: (text) => node(text),
  createComment: () => node(),
  setText: (n, text) => { n.text = text },
  setElementText: (n, text) => { n.text = text },
  parentNode: (n) => n.parent,
  nextSibling: (n) => n.parent?.children[n.parent.children.indexOf(n) + 1] || null,
  patchProp() {},
  insert(n, parent, anchor = null) {
    if (n.parent) n.parent.children.splice(n.parent.children.indexOf(n), 1)
    const index = anchor ? parent.children.indexOf(anchor) : -1
    parent.children.splice(index < 0 ? parent.children.length : index, 0, n)
    n.parent = parent
  },
  remove(n) {
    if (n.parent) n.parent.children.splice(n.parent.children.indexOf(n), 1)
    n.parent = null
  },
})

test('追加链接保留当前选择；关闭后同一分享也重新创建弹窗', async () => {
  const first = { provider: 'pan123', id: 'first', url: 'https://example.invalid/first' }
  const shareQueue = Vue.ref([first, { ...first }])
  const shareDialogKey = Vue.ref(0)
  const instances = []
  const closeSource = source.match(/function closeShareDialog\(\) \{[\s\S]*?\n\}/)?.[0]
  const closeShareDialog = closeSource
    ? new Function('shareQueue', 'shareDialogKey', `return (${closeSource})`)(shareQueue, shareDialogKey)
    : () => {} // 旧模板使用内联 shift，用于在原始基线上复现失败。
  const ShareDialog = Vue.defineComponent({
    props: ['link', 'remaining', 'defaultSaveDir', 'canLogin', 'accountVersion'],
    emits: ['close', 'added', 'login'],
    setup(props, { emit }) {
      const instance = { props, selected: Vue.ref([]), unmounted: false, close: () => emit('close') }
      instances.push(instance)
      Vue.onUnmounted(() => { instance.unmounted = true })
      return () => Vue.h('span', `${props.link.id}:${props.remaining}`)
    },
  })
  const app = renderer.createApp({
    components: { ShareDialog },
    setup: () => ({
      shareQueue, shareDialogKey, closeShareDialog, saveDir: '', accountVersion: 0,
      canLogin: () => true, onShareAdded() {}, openAccounts() {},
    }),
    render,
  })
  app.mount(node())
  try {
    const current = instances[0]
    current.selected.value = ['已勾选文件']
    shareQueue.value.push({ provider: 'mega', id: 'next', url: 'https://example.invalid/next' })
    await Vue.nextTick()
    assert.equal(instances.length, 1, '追加链接不能重新挂载当前弹窗')
    assert.equal(current.unmounted, false)
    assert.deepEqual(current.selected.value, ['已勾选文件'])
    assert.equal(current.props.remaining, 2, '待解析数量仍应实时更新')

    current.close()
    await Vue.nextTick()
    assert.equal(instances.length, 2, '连续两条相同分享也必须重新解析')
    assert.equal(current.unmounted, true)
    assert.equal(instances[1].props.link.id, 'first')
    assert.deepEqual(instances[1].selected.value, [])

    instances[1].close()
    await Vue.nextTick()
    assert.equal(instances.length, 3)
    assert.equal(instances[2].props.link.id, 'next')
    instances[2].close()
    await Vue.nextTick()
    assert.equal(shareQueue.value.length, 0)
    assert.equal(instances[2].unmounted, true)
  } finally {
    app.unmount()
  }
})
