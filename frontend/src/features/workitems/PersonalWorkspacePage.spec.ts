import { afterEach, describe, expect, it, vi } from 'vitest'
import { flushPromises, mount } from '@vue/test-utils'
import { createMemoryHistory, createRouter } from 'vue-router'
import PersonalWorkspacePage from './PersonalWorkspacePage.vue'
import InboxPage from '../inbox/InboxPage.vue'

vi.mock('./MyWorkPage.vue', () => ({ default: { props: ['embedded'], template: '<p>工作项视图</p>' } }))
vi.mock('../inbox/api', () => ({
  getInboxCounts: vi.fn().mockResolvedValue({
    openTodos: 0,
    unreadNotifications: 0,
    unreadWorkNotifications: 0,
    unreadScheduleNotifications: 0,
  }),
}))
vi.mock('../inbox/InboxPage.vue', () => ({
  default: { props: { embedded: Boolean, section: String, channel: String }, template: '<p>消息视图</p>' },
}))
const wrappers: ReturnType<typeof mount>[] = []
afterEach(() => wrappers.splice(0).forEach((wrapper) => wrapper.unmount()))
async function render(path: string) {
  const router = createRouter({
    history: createMemoryHistory(),
    routes: [{ path: '/my-work', component: PersonalWorkspacePage }],
  })
  await router.push(path)
  await router.isReady()
  const wrapper = mount(PersonalWorkspacePage, { global: { plugins: [router] } })
  wrappers.push(wrapper)
  await flushPromises()
  return { wrapper, router }
}
describe('个人工作区视图', () => {
  it('视图切换写入地址，资料待办与通知使用不同模式', async () => {
    const { wrapper, router } = await render('/my-work?tab=work')
    expect(wrapper.text()).toContain('工作项视图')
    await wrapper.findAll('.segmented-control button')[1]!.trigger('click')
    await flushPromises()
    expect(router.currentRoute.value.query.tab).toBe('todos')
    expect(wrapper.getComponent(InboxPage).props('section')).toBe('todos')
    await wrapper.findAll('.segmented-control button')[2]!.trigger('click')
    await flushPromises()
    expect(wrapper.getComponent(InboxPage).props('section')).toBe('updates')
  })
  it('直接打开消息分类和页码时不回到默认工作项页', async () => {
    const { wrapper } = await render('/my-work?tab=updates&channel=schedule&page=2')
    expect(wrapper.getComponent(InboxPage).props()).toMatchObject({
      section: 'updates',
      channel: 'schedule',
      embedded: true,
    })
  })
  it('往返三个视图时分别保留工作筛选、待办状态、通知分类和页码', async () => {
    const { wrapper, router } = await render(
      '/my-work?tab=work&projectId=p1&type=BUG&mode=owned&state=active&q=登录&page=3',
    )
    const tabs = () => wrapper.findAll('.segmented-control button')
    await tabs()[1]!.trigger('click')
    await flushPromises()
    await router.push('/my-work?tab=todos&status=DONE&page=2')
    await tabs()[2]!.trigger('click')
    await flushPromises()
    await router.push('/my-work?tab=updates&channel=schedule&projectId=p1&readState=unread&page=4')
    await tabs()[0]!.trigger('click')
    await flushPromises()
    expect(router.currentRoute.value.query).toMatchObject({
      tab: 'work',
      projectId: 'p1',
      type: 'BUG',
      mode: 'owned',
      state: 'active',
      q: '登录',
      page: '3',
    })
    await tabs()[1]!.trigger('click')
    await flushPromises()
    expect(router.currentRoute.value.query).toEqual({ tab: 'todos', status: 'DONE', page: '2' })
    await tabs()[2]!.trigger('click')
    await flushPromises()
    expect(router.currentRoute.value.query).toEqual({
      tab: 'updates',
      channel: 'schedule',
      projectId: 'p1',
      readState: 'unread',
      page: '4',
    })
  })
})
