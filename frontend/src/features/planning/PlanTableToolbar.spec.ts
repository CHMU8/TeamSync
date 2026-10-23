import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { flushPromises, mount } from '@vue/test-utils'
import { createMemoryHistory, createRouter, RouterView } from 'vue-router'
import { ElMessage, ElMessageBox } from 'element-plus'
import PlanTableToolbar from './PlanTableToolbar.vue'
import { activateProjectPlan, createProjectPlan, renameProjectPlan } from './project-gantt-api'
import type { ProjectGanttPlan } from './project-gantt-api'
import { ApiError } from '../../shared/http'

vi.mock('./project-gantt-api', async () => ({
  ...(await vi.importActual('./project-gantt-api')),
  activateProjectPlan: vi.fn(),
  createProjectPlan: vi.fn(),
  renameProjectPlan: vi.fn(),
}))
const plan = (): ProjectGanttPlan => ({
  id: 'alternative',
  name: '备选方案',
  status: 'INACTIVE',
  revision: 3,
  activePlanId: 'current',
  canEdit: true,
  updatedAt: null,
  updatedBy: null,
  tasks: [],
  dependencies: [],
  plans: [
    { id: 'current', name: '一期计划', status: 'ACTIVE', revision: 2, updatedAt: null, updatedBy: null },
    {
      id: 'alternative',
      name: '备选方案',
      status: 'INACTIVE',
      revision: 3,
      updatedAt: null,
      updatedBy: null,
    },
  ],
})
const wrappers: ReturnType<typeof mount>[] = []
beforeEach(() => {
  vi.mocked(createProjectPlan).mockReset()
  vi.mocked(activateProjectPlan).mockReset()
  vi.mocked(renameProjectPlan).mockReset()
  vi.spyOn(ElMessageBox, 'confirm').mockResolvedValue('confirm' as never)
})
afterEach(() => {
  wrappers.splice(0).forEach((wrapper) => wrapper.unmount())
  vi.restoreAllMocks()
  document.body.innerHTML = ''
})
async function render(data = plan(), prepare = vi.fn().mockResolvedValue(true)) {
  const router = createRouter({
    history: createMemoryHistory(),
    routes: [{ path: '/', component: PlanTableToolbar, props: { projectId: 'p', plan: data, prepare } }],
  })
  await router.push('/')
  await router.isReady()
  const wrapper = mount(RouterView, {
    attachTo: document.body,
    global: { plugins: [router], stubs: { teleport: true, transition: false } },
  })
  wrappers.push(wrapper)
  await flushPromises()
  return { wrapper, toolbar: wrapper.findComponent(PlanTableToolbar), prepare }
}
async function click(wrapper: ReturnType<typeof mount>, label: string) {
  const button = wrapper.findAll('button').find((button) => button.text() === label)
  if (!button) throw new Error(`缺少按钮 ${label}`)
  await button.trigger('click')
  await flushPromises()
}
describe('多计划表管理', () => {
  it('启用操作携带当前使用中编号，并在确认前等待编辑保存', async () => {
    vi.mocked(activateProjectPlan).mockResolvedValue({
      ...plan(),
      status: 'ACTIVE',
      activePlanId: 'alternative',
    })
    const { wrapper, toolbar, prepare } = await render()
    await click(wrapper, '设为使用中')
    expect(prepare).toHaveBeenCalledOnce()
    expect(ElMessageBox.confirm).toHaveBeenCalledWith(
      expect.stringContaining('一期计划'),
      '切换使用中的计划表',
      expect.any(Object),
    )
    expect(activateProjectPlan).toHaveBeenCalledWith('p', 'alternative', 3, 'current')
    expect(toolbar.emitted('changed')?.[0]?.[0]).toMatchObject({ id: 'alternative', status: 'ACTIVE' })
    expect(toolbar.emitted('busy')?.at(-1)).toEqual([false])
  })
  it('多人启用冲突只显示错误，不把未成功的计划标为使用中', async () => {
    vi.mocked(activateProjectPlan).mockRejectedValue(
      new ApiError(409, 'GANTT_ACTIVE_CHANGED', '使用中的计划表已变化'),
    )
    const message = vi.spyOn(ElMessage, 'error')
    const { wrapper, toolbar } = await render()
    await click(wrapper, '设为使用中')
    expect(toolbar.emitted('changed')).toBeUndefined()
    expect(message).toHaveBeenCalledWith('使用中的计划表已变化')
    expect(wrapper.text()).toContain('正在查看未使用的计划表')
  })
  it('网络结果未知时重试新建复用同一编号，不产生重复计划表', async () => {
    vi.mocked(createProjectPlan)
      .mockRejectedValueOnce(new Error('连接中断'))
      .mockResolvedValue({ ...plan(), id: 'new' })
    const { wrapper, toolbar } = await render()
    await click(wrapper, '新建计划表')
    await wrapper.get('input[aria-label="计划表名称"]').setValue('二期计划')
    await click(wrapper, '保存计划表')
    expect(wrapper.get('input[aria-label="计划表名称"]').attributes('disabled')).toBeDefined()
    expect(toolbar.emitted('changed')).toBeUndefined()
    await click(wrapper, '重试')
    expect(createProjectPlan).toHaveBeenCalledTimes(2)
    expect(vi.mocked(createProjectPlan).mock.calls[0]).toEqual(vi.mocked(createProjectPlan).mock.calls[1])
    expect(vi.mocked(createProjectPlan).mock.calls[0]?.[1]).toMatchObject({ name: '二期计划' })
    expect(toolbar.emitted('changed')).toHaveLength(1)
  })
  it('复制携带来源计划和修订号，未保存的编辑不允许开始管理操作', async () => {
    vi.mocked(createProjectPlan).mockResolvedValue({ ...plan(), id: 'copy' })
    const { wrapper } = await render()
    await click(wrapper, '复制计划表')
    await click(wrapper, '保存计划表')
    expect(createProjectPlan).toHaveBeenCalledWith(
      'p',
      expect.objectContaining({ sourcePlanId: 'alternative', sourceRevision: 3, name: '备选方案（副本）' }),
    )
    const blocked = await render(plan(), vi.fn().mockResolvedValue(false))
    await click(blocked.wrapper, '新建计划表')
    expect(blocked.wrapper.find('input[aria-label="计划表名称"]').exists()).toBe(false)
  })
  it('只读项目可以选择计划表，管理按钮不显示', async () => {
    const { wrapper } = await render({ ...plan(), canEdit: false })
    expect(wrapper.find('[aria-label="选择计划表"]').exists()).toBe(true)
    expect(wrapper.text()).not.toContain('新建计划表')
    expect(wrapper.text()).not.toContain('复制计划表')
  })
})
