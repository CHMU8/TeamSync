import { afterEach, describe, expect, it, vi } from 'vitest'
import { flushPromises, mount } from '@vue/test-utils'
import { createMemoryHistory, createRouter, RouterLink } from 'vue-router'
import InboxPage from './InboxPage.vue'
import { completeTodo, listWorkNotifications, markNotificationsRead, markWorkNotificationRead } from './api'

vi.mock('../../shared/useVisibleErrors', () => ({ useVisibleErrors: () => {} }))
vi.mock('../projects/api', () => ({
  listProjectTree: vi.fn().mockResolvedValue([{ id: 'project', name: '项目' }]),
}))
vi.mock('./api', () => ({
  getInboxCounts: vi.fn().mockResolvedValue({
    unreadNotifications: 0,
    openTodos: 1,
    unreadWorkNotifications: 1,
    unreadScheduleNotifications: 0,
  }),
  listNotifications: vi.fn().mockResolvedValue({ items: [], total: 0 }),
  listScheduleNotifications: vi.fn().mockResolvedValue({ items: [], total: 0 }),
  listTodos: vi.fn().mockResolvedValue({
    items: [
      {
        id: 'todo',
        projectId: 'project',
        projectKey: 'P',
        documentId: 'doc',
        documentTitle: '设计资料',
        versionId: 'v1',
        versionLabel: 'v1',
        commentId: null,
        kind: 'VERSION_CONFIRM',
        status: 'OPEN',
        createdAt: '2026-10-03T00:00:00Z',
        completedAt: null,
      },
    ],
    total: 1,
  }),
  listProjectNotifications: vi.fn().mockResolvedValue({items:[],total:0}),
  markProjectNotificationRead: vi.fn().mockResolvedValue(undefined),
  listWorkNotifications: vi.fn().mockResolvedValue({
    items: [
      {
        id: 'notice',
        projectId: 'project',
        projectKey: 'P',
        itemId: 'item',
        itemKey: 'P-1',
        itemTitle: '任务',
        itemType: 'TASK',
        eventType: 'VERIFY',
        createdAt: '2026-10-03T00:00:00Z',
        readAt: null,
      },
    ],
    total: 1,
  }),
  markWorkNotificationRead: vi.fn().mockResolvedValue(undefined),
  markNotificationsRead: vi.fn().mockResolvedValue({ updated: 1 }),
  completeTodo: vi.fn().mockResolvedValue(undefined),
  announceInboxChange: vi.fn(),
  markNotificationRead: vi.fn(),
  markScheduleNotificationRead: vi.fn(),
}))
const wrappers: ReturnType<typeof mount>[] = []
afterEach(() => {
  wrappers.splice(0).forEach((wrapper) => wrapper.unmount())
  vi.clearAllMocks()
})
async function render(section: 'todos' | 'updates', query = '') {
  const router = createRouter({
    history: createMemoryHistory(),
    routes: [{ path: '/my-work', component: { template: '<div />' } }],
  })
  await router.push(`/my-work?tab=${section}&channel=work${query}`)
  const wrapper = mount(InboxPage, {
    props: { embedded: true, section, channel: 'work' },
    global: { plugins: [router] },
  })
  wrappers.push(wrapper)
  await flushPromises()
  return wrapper
}
describe('合并工作台中的消息与待办', () => {
  it('批量只提交选中的当前分类通知，并保留筛选返回地址', async () => {
    const wrapper = await render('updates', '&projectId=project&readState=unread')
    expect(listWorkNotifications).toHaveBeenCalledWith(1, { projectId: 'project', readState: 'unread' })
    const link = wrapper
      .findAllComponents(RouterLink)
      .find((node) => node.attributes('href')?.startsWith('/tasks/'))!
    const from = (link.props('to') as { state: { workReturn: string } }).state.workReturn
    expect(from).toContain('projectId=project')
    expect(from).toContain('readState=unread')
    await wrapper.get('.notice-selection').setValue(true)
    await wrapper
      .findAll('button')
      .find((button) => button.text() === '标记选中已读')!
      .trigger('click')
    await flushPromises()
    expect(markNotificationsRead).toHaveBeenCalledExactlyOnceWith('work', ['notice'])
    expect(completeTodo).not.toHaveBeenCalled()
    expect(wrapper.get('.notice-selection').element).toHaveProperty('checked', false)
  })
  it('标记工作项消息已读只调用消息接口，不确认资料待办', async () => {
    const wrapper = await render('updates')
    const read = wrapper.findAll('button').find((button) => button.text() === '标记已读')!
    await read.trigger('click')
    await flushPromises()
    expect(markWorkNotificationRead).toHaveBeenCalledExactlyOnceWith('notice')
    expect(completeTodo).not.toHaveBeenCalled()
    expect(wrapper.text()).not.toContain('确认已阅读此版本')
  })
  it('确认资料只完成资料待办，不改变工作项消息状态', async () => {
    const wrapper = await render('todos')
    const confirm = wrapper.findAll('button').find((button) => button.text() === '确认已阅读此版本')!
    await confirm.trigger('click')
    await flushPromises()
    expect(completeTodo).toHaveBeenCalledExactlyOnceWith('todo')
    expect(markWorkNotificationRead).not.toHaveBeenCalled()
    const href = wrapper.get('a[href*=documents]').attributes('href')!
    expect(new URL(href, 'https://teamsync.test').searchParams.get('from')).toContain('/my-work?tab=todos')
    expect(wrapper.text()).not.toContain('标记已读')
  })
})
