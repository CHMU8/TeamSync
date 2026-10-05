import { afterEach, describe, expect, it, vi } from 'vitest'
import { flushPromises, mount } from '@vue/test-utils'
import { createMemoryHistory, createRouter } from 'vue-router'
import ProjectSummaryPanel from './ProjectSummaryPanel.vue'
import { getProjectSummary } from './api'
vi.mock('../../shared/useVisibleErrors', () => ({ useVisibleErrors: () => {} }))
vi.mock('./api', async () => ({ ...(await vi.importActual('./api')), getProjectSummary: vi.fn() }))
const wrappers: ReturnType<typeof mount>[] = []
afterEach(() => wrappers.splice(0).forEach((wrapper) => wrapper.unmount()))
describe('项目风险直达', () => {
  it('汇总风险先按项目定位，进入后可返回原范围', async () => {
    vi.mocked(getProjectSummary).mockResolvedValue({
      completedLeafTasks: 0,
      effectiveLeafTasks: 1,
      openBugs: 1,
      blockedItems: 0,
      overdueItems: 0,
      projectCount: 2,
      projects: [
        { projectId: 'parent', projectName: '父项目', openBugs: 0, blockedItems: 0, overdueItems: 0 },
        { projectId: 'child', projectName: '子项目', openBugs: 1, blockedItems: 0, overdueItems: 0 },
      ],
    } as never)
    const router = createRouter({
      history: createMemoryHistory(),
      routes: [
        { path: '/projects/:id', component: { template: '<p>项目</p>' } },
        { path: '/projects/:id/work-items', component: { template: '<p>风险明细</p>' } },
      ],
    })
    await router.push('/projects/parent')
    const wrapper = mount(ProjectSummaryPanel, {
      props: { projectId: 'parent' },
      global: { plugins: [router] },
    })
    wrappers.push(wrapper)
    await flushPromises()
    await wrapper.get('.metric-bugs').trigger('click')
    await flushPromises()
    expect(wrapper.get('details').attributes()).toHaveProperty('open')
    expect(wrapper.findAll('.summary-project-row')).toHaveLength(1)
    const link = wrapper.findAll('.summary-project-row a').find((link) => link.text() === 'BUG 1')!
    await link.trigger('click')
    await flushPromises()
    expect(router.currentRoute.value.path).toBe('/projects/child/work-items')
    expect(router.currentRoute.value.query.type).toBe('BUG')
    expect(router.currentRoute.value.query.summaryFrom).toBe('/projects/parent?summaryScope=descendants')
  })
})
