import { afterEach, describe, expect, it, vi } from 'vitest'
import { flushPromises, mount } from '@vue/test-utils'
import CodeReferenceInput from './CodeReferenceInput.vue'
import { getCodeSettings, listProjectCode } from './api'
import type { CodeScope } from './api'

vi.mock('./api', () => ({ getCodeSettings: vi.fn(), listProjectCode: vi.fn(), resolveCode: vi.fn() }))
const wrappers: ReturnType<typeof mount>[] = []
afterEach(() => {
  wrappers.splice(0).forEach((wrapper) => wrapper.unmount())
  vi.clearAllMocks()
})
function render(expanded = true, verified: CodeScope[] = []) {
  const wrapper = mount(CodeReferenceInput, {
    props: { projectId: 'p', subsystemId: null, modelValue: verified, manualReferences: [], expanded },
  })
  wrappers.push(wrapper)
  return wrapper
}
describe('直接填写代码引用', () => {
  it('未配置仓库时也提供输入框，输入和换行不读取 Git 配置', async () => {
    const wrapper = render()
    const input = wrapper.get('textarea[aria-label="手动代码引用"]')
    await input.setValue('abcdef7\n')
    const first = wrapper.emitted('update:manualReferences')!.at(-1)![0] as string[]
    await wrapper.setProps({ manualReferences: first })
    expect((input.element as HTMLTextAreaElement).value).toBe('abcdef7\n')
    await input.setValue('abcdef7\nhttps://git.example.com/group/repo/-/merge_requests/3\nabcdef7')
    expect(wrapper.emitted('update:manualReferences')!.at(-1)).toEqual([
      ['abcdef7', 'https://git.example.com/group/repo/-/merge_requests/3'],
    ])
    expect(getCodeSettings).not.toHaveBeenCalled()
    expect(listProjectCode).not.toHaveBeenCalled()
    expect(wrapper.findComponent({ name: 'ElSelect' }).exists()).toBe(false)
  })
  it('限制合计数量，清除或上下文重置后恢复可提交状态', async () => {
    const wrapper = render(true, [{ id: 'verified' } as CodeScope])
    await wrapper.get('textarea').setValue(Array.from({ length: 10 }, (_, i) => `提交说明 ${i}`).join('\n'))
    expect(wrapper.emitted('invalid')!.at(-1)).toEqual([true])
    expect(wrapper.text()).toContain('合计最多 10 条')
    await wrapper.get('textarea').setValue('abcdef7')
    expect(wrapper.emitted('invalid')!.at(-1)).toEqual([false])
    await wrapper.setProps({ projectId: 'next', manualReferences: [], modelValue: [] })
    await flushPromises()
    expect((wrapper.get('textarea').element as HTMLTextAreaElement).value).toBe('')
  })
})
