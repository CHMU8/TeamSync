import { describe, expect, it } from 'vitest'
import { mount, flushPromises } from '@vue/test-utils'
import { createMemoryHistory, createRouter } from 'vue-router'
import WorkItemList from './WorkItemList.vue'
import type { WorkSummary } from './api'
describe('紧凑工作列表', () => {
  it('勾选与详情跳转分离，全选只包含可编辑工作项', async () => {
    const router = createRouter({
      history: createMemoryHistory(),
      routes: [{ path: '/list', component: { template: '<p/>' } }],
    })
    await router.push('/list')
    const items = [
      { id: 'a', itemKey: 'P-1', title: '可编辑', type: 'TASK', status: 'TODO', canEdit: true },
      { id: 'b', itemKey: 'P-2', title: '已结束', type: 'TASK', status: 'DONE', canEdit: false },
    ] as WorkSummary[]
    const wrapper = mount(WorkItemList, {
      props: { items, selectable: true, selectedIds: [], itemLink: () => '/list?detail=1' },
      global: { plugins: [router] },
    })
    const boxes = wrapper.findAll('input[type=checkbox]')
    expect(boxes[2]!.attributes('disabled')).toBeDefined()
    await boxes[1]!.setValue(true)
    expect(router.currentRoute.value.fullPath).toBe('/list')
    expect(wrapper.emitted('update:selectedIds')?.at(-1)).toEqual([['a']])
    await boxes[0]!.setValue(true)
    expect(wrapper.emitted('update:selectedIds')?.at(-1)).toEqual([['a']])
    wrapper.unmount()
  })
  it('按行展示三种类型，并保留进入详情前的筛选地址', async () => {
    const router = createRouter({
      history: createMemoryHistory(),
      routes: [
        { path: '/my-work', component: { template: '<div />' } },
        { path: '/projects/:id/work-items/:itemId', component: { template: '<div />' } },
      ],
    })
    const from = '/my-work?tab=work&mode=owned&state=active&page=2'
    await router.push(from)
    const items = ['REQUIREMENT', 'TASK', 'BUG'].map(
      (type, index) =>
        ({
          id: String(index),
          projectId: 'project',
          itemKey: `TEST-${index}`,
          title: `工作 ${index}`,
          type,
          status: ['IN_REVIEW', 'IN_PROGRESS', 'VERIFYING'][index],
          priority: 2,
          blocked: false,
          targetDate: null,
          projectName: '测试项目',
          responsibilityReasons: ['我负责'],
        }) as WorkSummary,
    )
    const wrapper = mount(WorkItemList, {
      props: {
        items,
        showProject: true,
        itemLink: (item) => ({ path: `/projects/${item.projectId}/work-items/${item.id}`, query: { from } }),
      },
      global: { plugins: [router] },
    })
    expect(wrapper.findAll('.work-table-row')).toHaveLength(3)
    const types = wrapper.findAll('[data-kind="work-type"]')
    expect(types.map((tag) => tag.text())).toEqual(['需求', '任务', 'BUG'])
    expect(new Set(types.map((tag) => tag.attributes('style'))).size).toBe(3)
    await wrapper.find('.work-table-row').trigger('click')
    await flushPromises()
    expect(router.currentRoute.value.query.from).toBe(from)
    wrapper.unmount()
  })
})
