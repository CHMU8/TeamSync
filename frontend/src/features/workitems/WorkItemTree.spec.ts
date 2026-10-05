import { afterEach, describe, expect, it } from 'vitest'
import { mount } from '@vue/test-utils'
import WorkItemTree from './WorkItemTree.vue'
import type { WorkTreeNode } from './api'

const node = (id: string, overrides: Partial<WorkTreeNode> = {}): WorkTreeNode => ({
  id,
  projectId: 'project',
  subsystemId: null,
  itemKey: `P-${id}`,
  type: 'TASK',
  title: `工作 ${id}`,
  status: 'TODO',
  priority: 2,
  severity: null,
  ownerId: null,
  reviewerId: null,
  parentId: null,
  blocked: false,
  targetDate: null,
  targetVersion: null,
  revision: 0,
  updatedAt: '',
  canEdit: true,
  matchesFilter: true,
  children: [],
  ...overrides,
})
const wrappers: ReturnType<typeof mount>[] = []
afterEach(() => wrappers.splice(0).forEach((w) => w.unmount()))
function render(nodes: WorkTreeNode[], props = {}) {
  const wrapper = mount(WorkItemTree, {
    props: { nodes, people: [], itemLink: (item) => `/projects/project/work-items/${item.id}`, ...props },
    global: {
      stubs: {
        RouterLink: { props: ['to'], template: '<a :href="to"><slot /></a>' },
        ActionMenu: {
          props: ['label'],
          emits: ['select'],
          template:
            '<div><button class="child-task" :aria-label="label" @click="$emit(\'select\', \'TASK\')">拆分子任务</button><button class="child-bug" @click="$emit(\'select\', \'BUG\')">关联 BUG</button></div>',
        },
      },
    },
  })
  wrappers.push(wrapper)
  return wrapper
}
describe('工作项树的层级与批量操作', () => {
  it('保留真实父子顺序和深度，收起分支不会隐藏其他顶层工作', async () => {
    const bug = node('bug', { type: 'BUG' })
    const task = node('task', { children: [bug] })
    const requirement = node('req', { type: 'REQUIREMENT', children: [task] })
    const wrapper = render([requirement, node('other')])
    expect(wrapper.findAll('.tree-row').map((row) => row.attributes('aria-level'))).toEqual([
      '1',
      '2',
      '3',
      '1',
    ])
    await wrapper.get('button[aria-label="收起 P-req"]').trigger('click')
    expect(wrapper.findAll('.tree-row').map((row) => row.attributes('data-item-id'))).toEqual([
      'req',
      'other',
    ])
    await wrapper.get('button[aria-label="展开 P-req"]').trigger('click')
    expect(wrapper.get('[data-item-id="bug"] a').attributes('href')).toContain('/work-items/bug')
  })
  it('全选包含收起的匹配子项，排除上下文和不可编辑项', async () => {
    const wrapper = render(
      [
        node('context', {
          matchesFilter: false,
          children: [node('match'), node('ended', { canEdit: false })],
        }),
      ],
      { selectable: true },
    )
    expect(wrapper.get('[aria-label="选择 P-context"]').attributes('disabled')).toBeDefined()
    await wrapper.get('button[aria-label="收起 P-context"]').trigger('click')
    await wrapper.get('input[aria-label^="全选"]').setValue(true)
    expect(wrapper.emitted('update:selectedIds')?.at(-1)).toEqual([['match']])
    expect(wrapper.text()).toContain('层级上下文')
  })
  it('超过批量上限禁用全选，已选项仍可取消', async () => {
    const nodes = Array.from({ length: 101 }, (_, i) => node(String(i)))
    const wrapper = render(nodes, {
      selectable: true,
      selectedIds: nodes.slice(0, 100).map((item) => item.id),
    })
    expect(wrapper.get('input[aria-label^="全选"]').attributes('disabled')).toBeDefined()
    expect(wrapper.get('[aria-label="选择 P-100"]').attributes('disabled')).toBeDefined()
    await wrapper.get('[aria-label="选择 P-0"]').setValue(false)
    expect((wrapper.emitted('update:selectedIds')?.at(-1)?.[0] as string[]).length).toBe(99)
  })
  it('需求和任务可创建子项，关联 BUG 保留类型与父项', async () => {
    const wrapper = render([node('req', { type: 'REQUIREMENT', children: [node('bug', { type: 'BUG' })] })], {
      canCreateChildren: true,
    })
    expect(wrapper.find('[data-item-id="bug"] .child-task').exists()).toBe(false)
    await wrapper.get('[data-item-id="req"] .child-bug').trigger('click')
    expect(wrapper.emitted('create')).toEqual([['BUG', 'req']])
    await wrapper.setProps({ canCreateChildren: false })
    expect(wrapper.find('.child-task').exists()).toBe(false)
  })
})
