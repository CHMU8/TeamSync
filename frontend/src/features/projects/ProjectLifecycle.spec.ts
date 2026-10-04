import { afterEach, describe, expect, it, vi } from 'vitest'
import { flushPromises, mount } from '@vue/test-utils'
import { ElMessage, ElMessageBox } from 'element-plus'
import ProjectLifecycle from './ProjectLifecycle.vue'
import { getProjectSummary, updateProject } from './api'
import type { Project } from './api'
vi.mock('./api', async (original) => ({
  ...(await original<typeof import('./api')>()),
  getProjectSummary: vi.fn(),
  updateProject: vi.fn(),
  restoreProject: vi.fn(),
}))
const project: Project = {
  id: 'project',
  parentId: null,
  name: '测试项目',
  projectKey: 'TEST',
  description: '已有范围',
  priority: 2,
  status: 'PLANNING',
  ownerId: 'owner',
  targetDate: '2026-10-30',
  createdAt: '',
  revision: 4,
}
const wrappers: ReturnType<typeof mount>[] = []
afterEach(() => {
  wrappers.splice(0).forEach((w) => w.unmount())
  ElMessage.closeAll()
  vi.restoreAllMocks()
  vi.clearAllMocks()
})
function render(status = 'PLANNING', canChange = true) {
  const wrapper = mount(ProjectLifecycle, {
    props: { project: { ...project, status }, canChange, canSwitchRole: true },
  })
  wrappers.push(wrapper)
  return wrapper
}
describe('项目阶段推进入口', () => {
  it('开始项目保留原信息并携带当前修订号', async () => {
    vi.mocked(updateProject).mockResolvedValue({
      project: { ...project, status: 'ACTIVE' },
      roles: ['MANAGER'],
    })
    const wrapper = render()
    await wrapper.find('button').trigger('click')
    await flushPromises()
    expect(updateProject).toHaveBeenCalledExactlyOnceWith('project', { ...project, status: 'ACTIVE' })
    expect(wrapper.emitted('changed')).toHaveLength(1)
  })
  it('冲突时显示原因，不把页面标记为推进成功', async () => {
    vi.mocked(updateProject).mockRejectedValue(new Error('项目信息已变化，请刷新后重试'))
    const wrapper = render()
    await wrapper.find('button').trigger('click')
    await flushPromises()
    expect(wrapper.text()).toContain('项目信息已变化')
    expect(wrapper.emitted('changed')).toBeUndefined()
    expect(wrapper.find('[data-kind="project-status"]').attributes('data-value')).toBe('PLANNING')
  })
  it('完成前展示未完成事项，取消确认不写入', async () => {
    vi.mocked(getProjectSummary).mockResolvedValue({
      scope: 'descendants',
      projectCount: 1,
      projects: [],
      effectiveLeafTasks: 3,
      completedLeafTasks: 1,
      openBugs: 1,
      blockedItems: 1,
      overdueItems: 0,
    })
    const confirm = vi.spyOn(ElMessageBox, 'confirm').mockRejectedValue('cancel')
    const wrapper = render('ACTIVE')
    await wrapper
      .findAll('button')
      .find((button) => button.text() === '标记完成')!
      .trigger('click')
    await flushPromises()
    expect(confirm.mock.calls[0]?.[0]).toContain('2 个未完成叶子任务')
    expect(updateProject).not.toHaveBeenCalled()
  })
  it('普通成员看到阶段说明和经理角色提示', () => {
    const wrapper = render('PLANNING', false)
    expect(wrapper.findAll('button')).toHaveLength(0)
    expect(wrapper.text()).toContain('由项目经理推进阶段')
    expect(wrapper.text()).toContain('右上角切换')
  })
})
