import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { flushPromises, mount } from '@vue/test-utils'
import RichTextEditor from './RichTextEditor.vue'
import { flushPendingInputs } from './navigation-guards'

const editor = vi.hoisted(() => ({ markdown: '', blur: undefined as undefined | (() => void) }))
vi.mock('@milkdown/crepe', () => ({
  Crepe: class {
    static Feature = { TopBar: 'TopBar', AI: 'AI', Placeholder: 'Placeholder', ImageBlock: 'ImageBlock' }
    editor = { use: vi.fn(), config: vi.fn(), action: vi.fn() }
    create = vi.fn().mockResolvedValue(undefined)
    destroy = vi.fn()
    setReadonly = vi.fn()
    getMarkdown = () => editor.markdown
    on(callback: (listener: { blur: (fn: () => void) => void; markdownUpdated: () => void }) => void) {
      callback({
        blur: (fn) => {
          editor.blur = fn
        },
        markdownUpdated: () => {},
      })
    }
  },
}))
vi.mock('@milkdown/kit/plugin/upload', () => ({ uploadConfig: { key: 'upload' } }))
vi.mock('@milkdown/kit/utils', () => ({ $remark: vi.fn(), replaceAll: vi.fn() }))
vi.mock('./useVisibleErrors', () => ({ useVisibleErrors: () => {} }))

const wrappers: ReturnType<typeof mount>[] = []
beforeEach(() => {
  editor.markdown = ''
  editor.blur = undefined
})
afterEach(() => wrappers.splice(0).forEach((wrapper) => wrapper.unmount()))

describe('富文本提交前同步', () => {
  it('浏览器返回未触发失焦时也能同步正文，卸载后解除同步注册', async () => {
    const update = vi.fn()
    const wrapper = mount(RichTextEditor, { props: { modelValue: '', 'onUpdate:modelValue': update } })
    await flushPromises()
    editor.markdown = '刚输入即按返回的正文'
    flushPendingInputs()
    expect(wrapper.emitted('update:modelValue')).toEqual([['刚输入即按返回的正文']])
    wrapper.unmount()
    editor.markdown = '旧编辑器迟到内容'
    flushPendingInputs()
    expect(update).toHaveBeenCalledExactlyOnceWith('刚输入即按返回的正文')
  })
  it('失焦时立即提交最新正文，无需等待延迟更新回调', async () => {
    const wrapper = mount(RichTextEditor, { props: { modelValue: '' } })
    wrappers.push(wrapper)
    await flushPromises()
    editor.markdown = '刚粘贴的新正文'
    editor.blur!()
    expect(wrapper.emitted('update:modelValue')).toEqual([['刚粘贴的新正文']])
  })
  it('正文已同步时不重复通知，卸载后不覆盖其他表单', async () => {
    editor.markdown = '已保存'
    const wrapper = mount(RichTextEditor, { props: { modelValue: '已保存' } })
    await flushPromises()
    editor.blur!()
    expect(wrapper.emitted('update:modelValue')).toBeUndefined()
    wrapper.unmount()
    editor.markdown = '迟到内容'
    editor.blur!()
    expect(wrapper.emitted('update:modelValue')).toBeUndefined()
  })
})
