import { afterEach, describe, expect, it, vi } from 'vitest'
import { mount } from '@vue/test-utils'
import { ElMessageBox } from 'element-plus'
import ReleaseEditor from './ReleaseEditor.vue'
import { confirmContextLeave } from '../../shared/navigation-guards'

const wrappers: ReturnType<typeof mount>[] = []
afterEach(() => {
  wrappers.splice(0).forEach((wrapper) => wrapper.unmount())
  vi.restoreAllMocks()
})
const initial = () => ({
  versionLabel: '',
  title: '',
  ownerId: 'manager',
  targetDate: null,
  description: '',
  releaseNotes: '',
  status: 'PLANNED' as const,
})
const members = [
  { id: 'manager', username: 'manager', displayName: '项目经理', enabled: true, roles: ['MANAGER'] },
]
describe('交付版本表单', () => {
  it('切换上下文时保留未保存信息，继续填写不丢失输入', async () => {
    const confirm = vi.spyOn(ElMessageBox, 'confirm').mockRejectedValue('cancel')
    const wrapper = mount(ReleaseEditor, { props: { initial: initial(), members, busy: false } })
    wrappers.push(wrapper)
    await wrapper.get('input[placeholder="例如 v1.0.0"]').setValue('v1.0')
    expect(await confirmContextLeave()).toBe(false)
    expect(confirm).toHaveBeenCalledOnce()
    expect((wrapper.get('input[placeholder="例如 v1.0.0"]').element as HTMLInputElement).value).toBe('v1.0')
    wrapper.vm.markSaved()
    expect(await confirmContextLeave()).toBe(true)
  })
  it('已创建版本号保持固定，保存仍包含负责人和发布说明', async () => {
    const wrapper = mount(ReleaseEditor, {
      props: {
        initial: { ...initial(), versionLabel: 'v1.0', revision: 2, releaseNotes: '交付范围' },
        members,
        busy: false,
        editing: true,
      },
    })
    wrappers.push(wrapper)
    expect(wrapper.get('input[placeholder="例如 v1.0.0"]').attributes('disabled')).toBeDefined()
    await wrapper.get('form').trigger('submit')
    const input = wrapper.emitted('submit')?.[0]?.[0] as Record<string, unknown>
    expect(input).toMatchObject({
      versionLabel: 'v1.0',
      ownerId: 'manager',
      releaseNotes: '交付范围',
      revision: 2,
    })
  })
})
