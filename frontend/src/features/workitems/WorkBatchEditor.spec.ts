import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { flushPromises, mount } from '@vue/test-utils'
import WorkBatchEditor from './WorkBatchEditor.vue'
import { previewWorkBatch, updateWorkBatch } from './api'
import type { WorkSummary } from './api'

vi.mock('../../shared/useVisibleErrors', () => ({ useVisibleErrors: () => {} }))
vi.mock('./api', async () => ({
  ...(await vi.importActual('./api')),
  eligibleWorkMembers: vi.fn().mockResolvedValue([]),
  previewWorkBatch: vi.fn(),
  updateWorkBatch: vi.fn(),
}))
vi.mock('../releases/api', () => ({ releaseOptions: vi.fn().mockResolvedValue([]) }))
const wrappers: ReturnType<typeof mount>[] = []
afterEach(() => {
  wrappers.splice(0).forEach((w) => w.unmount())
  vi.clearAllMocks()
})
const result = {
  items: [
    {
      id: 'a',
      itemKey: 'P-1',
      title: '任务',
      revision: 7,
      changed: true,
      before: { ownerId: 'owner', targetDate: null, targetVersion: 'v1' },
      after: { ownerId: 'owner', targetDate: '2026-12-01', targetVersion: 'v1' },
    },
  ],
  updated: 1,
  preview: true,
}
beforeEach(() => {
  vi.mocked(previewWorkBatch).mockResolvedValue(result)
  vi.mocked(updateWorkBatch).mockResolvedValue({ ...result, preview: false })
})
async function render() {
  const wrapper = mount(WorkBatchEditor, {
    props: {
      projectId: 'p',
      items: [
        { id: 'a', revision: 7, title: '任务', itemKey: 'P-1', type: 'TASK', subsystemId: null },
      ] as WorkSummary[],
      members: [],
    },
    global: { stubs: { ElDialog: { template: '<section><slot/><slot name="footer"/></section>' } } },
  })
  wrappers.push(wrapper)
  await flushPromises()
  return wrapper
}
const click = async (wrapper: ReturnType<typeof mount>, text: string) => {
  await wrapper
    .findAll('button')
    .find((b) => b.text().startsWith(text))!
    .trigger('click')
  await flushPromises()
}
describe('批量工作项预览', () => {
  it('先预览，再提交原版本号和明确选中的字段', async () => {
    const wrapper = await render()
    await wrapper.findAll('input[type=checkbox]')[1]!.setValue(true)
    await wrapper.get('input[type=date]').setValue('2026-12-01')
    await click(wrapper, '预览变更')
    const input = { items: [{ id: 'a', revision: 7 }], changes: { targetDate: '2026-12-01' } }
    expect(previewWorkBatch).toHaveBeenCalledExactlyOnceWith('p', input)
    expect(updateWorkBatch).not.toHaveBeenCalled()
    expect(wrapper.text()).toContain('未设置 → 2026-12-01')
    await click(wrapper, '确认修改')
    expect(updateWorkBatch).toHaveBeenCalledExactlyOnceWith('p', input)
    expect(wrapper.emitted('saved')).toHaveLength(1)
  })
  it('修改预览后的输入会使旧预览失效，冲突不会当成保存成功', async () => {
    const wrapper = await render()
    await wrapper.findAll('input[type=checkbox]')[1]!.setValue(true)
    await wrapper.get('input[type=date]').setValue('2026-12-01')
    await click(wrapper, '预览变更')
    await wrapper.get('input[type=date]').setValue('2026-12-02')
    expect(wrapper.find('.batch-preview').exists()).toBe(false)
    expect(
      wrapper
        .findAll('button')
        .find((b) => b.text().startsWith('确认修改'))!
        .attributes('disabled'),
    ).toBeDefined()
    await click(wrapper, '预览变更')
    vi.mocked(updateWorkBatch).mockRejectedValueOnce(new Error('工作项已变化，请刷新后重试'))
    await click(wrapper, '确认修改')
    expect(wrapper.emitted('saved')).toBeUndefined()
    expect(wrapper.text()).toContain('工作项已变化，请刷新后重试')
    expect(wrapper.find('.batch-preview').exists()).toBe(false)
  })
})
