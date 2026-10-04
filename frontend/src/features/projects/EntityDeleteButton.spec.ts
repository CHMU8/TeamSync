import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { flushPromises, mount } from '@vue/test-utils'
import { ElButton, ElInput } from 'element-plus'
import EntityDeleteButton from './EntityDeleteButton.vue'
import { deleteEntity, previewEntityDeletion } from './api'
import { ApiError } from '../../shared/http'
import { h } from 'vue'
import type { DeletionPreview } from './api'

vi.mock('./api', () => ({ deleteEntity: vi.fn(), previewEntityDeletion: vi.fn() }))
const preview: DeletionPreview = {
  id: 'project',
  name: '临时项目',
  kind: 'PROJECT',
  childProjectCount: 2,
  subsystemCount: 3,
  workItemCount: 8,
  documentCount: 4,
  attachmentCount: 5,
  ganttPlanCount: 1,
  ganttTaskCount: 6,
  releaseCount: 2,
  confirmationToken: 'scope-token',
}
const wrappers: ReturnType<typeof mount>[] = []
beforeEach(() => {
  vi.mocked(deleteEntity).mockReset().mockResolvedValue(undefined)
  vi.mocked(previewEntityDeletion)
    .mockReset()
    .mockResolvedValue({ ...preview })
})
afterEach(() => {
  wrappers.splice(0).forEach((wrapper) => wrapper.unmount())
  document.body.innerHTML = ''
})
const button = (wrapper: ReturnType<typeof mount>, label: string) => {
  const result = wrapper.findAllComponents(ElButton).find((item) => item.text() === label)
  expect(result).toBeDefined()
  return result!
}
async function open() {
  const wrapper = mount(EntityDeleteButton, {
    props: { projectId: 'project', kind: '项目' },
    attachTo: document.body,
  })
  wrappers.push(wrapper)
  await button(wrapper, '删除项目').trigger('click')
  await flushPromises()
  return wrapper
}

describe('级联删除二次确认', () => {
  it('从菜单自定义入口打开时仍先读取删除范围，取消不会删除', async () => {
    const wrapper = mount(EntityDeleteButton, {
      props: { projectId: 'project', kind: '项目' },
      attachTo: document.body,
      slots: { trigger: ({ open }: { open: () => void }) => h('button', { onClick: open }, '菜单删除入口') },
    })
    wrappers.push(wrapper)
    expect(wrapper.text()).not.toContain('删除项目')
    await wrapper.get('button').trigger('click')
    await flushPromises()
    expect(previewEntityDeletion).toHaveBeenCalledExactlyOnceWith('project', undefined)
    expect(button(wrapper, '确认删除全部关联内容').props('disabled')).toBe(true)
    await button(wrapper, '取消').trigger('click')
    expect(deleteEntity).not.toHaveBeenCalled()
  })

  it('显示影响范围，名称完整匹配后才提交确认令牌', async () => {
    const wrapper = await open()
    expect(document.body.textContent).toContain('2 个下级项目')
    expect(document.body.textContent).toContain('8 个工作项')
    const confirm = button(wrapper, '确认删除全部关联内容')
    expect(confirm.props('disabled')).toBe(true)
    const input = wrapper.getComponent(ElInput).get('input')
    await input.setValue('临时')
    expect(confirm.props('disabled')).toBe(true)
    expect(deleteEntity).not.toHaveBeenCalled()
    await input.setValue('临时项目')
    await confirm.trigger('click')
    await flushPromises()
    expect(deleteEntity).toHaveBeenCalledExactlyOnceWith('project', undefined, {
      confirmName: '临时项目',
      confirmationToken: 'scope-token',
    })
    expect(wrapper.emitted('deleted')).toHaveLength(1)
  })

  it('取消确认时不发送删除请求', async () => {
    const wrapper = await open()
    await button(wrapper, '取消').trigger('click')
    await flushPromises()
    expect(deleteEntity).not.toHaveBeenCalled()
    expect(wrapper.emitted('deleted')).toBeUndefined()
  })

  it('内容变化时要求重新读取范围和输入名称，不自动重试删除', async () => {
    vi.mocked(deleteEntity).mockRejectedValueOnce(new ApiError(409, 'DELETE_SCOPE_CHANGED', '内容已变化'))
    const wrapper = await open()
    await wrapper.getComponent(ElInput).get('input').setValue('临时项目')
    await button(wrapper, '确认删除全部关联内容').trigger('click')
    await flushPromises()
    expect(button(wrapper, '确认删除全部关联内容').props('disabled')).toBe(true)
    expect(wrapper.emitted('deleted')).toBeUndefined()
    vi.mocked(previewEntityDeletion).mockResolvedValueOnce({
      ...preview,
      workItemCount: 9,
      confirmationToken: 'refreshed-token',
    })
    await button(wrapper, '重新查看删除范围').trigger('click')
    await flushPromises()
    expect(document.body.textContent).toContain('9 个工作项')
    expect(wrapper.getComponent(ElInput).get('input').element.value).toBe('')
    expect(deleteEntity).toHaveBeenCalledTimes(1)
    await wrapper.getComponent(ElInput).get('input').setValue('临时项目')
    await button(wrapper, '确认删除全部关联内容').trigger('click')
    await flushPromises()
    expect(deleteEntity).toHaveBeenLastCalledWith('project', undefined, {
      confirmName: '临时项目',
      confirmationToken: 'refreshed-token',
    })
  })

  it('提交中重复点击不会发出重复删除', async () => {
    let finish!: () => void
    vi.mocked(deleteEntity).mockImplementationOnce(
      () =>
        new Promise<void>((resolve) => {
          finish = resolve
        }),
    )
    const wrapper = await open()
    await wrapper.getComponent(ElInput).get('input').setValue('临时项目')
    await button(wrapper, '确认删除全部关联内容').trigger('click')
    await button(wrapper, '确认删除全部关联内容').trigger('click')
    expect(deleteEntity).toHaveBeenCalledTimes(1)
    finish()
    await flushPromises()
  })
})
