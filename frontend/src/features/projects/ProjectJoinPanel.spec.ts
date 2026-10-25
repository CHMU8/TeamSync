import { afterEach, describe, it, expect, vi } from 'vitest'
import { flushPromises, mount } from '@vue/test-utils'
import { createMemoryHistory, createRouter } from 'vue-router'
import ProjectJoinPanel from './ProjectJoinPanel.vue'
import { decideJoinRequest, listJoinRequests } from './join-api'
vi.mock('./join-api', async () => ({
  ...(await vi.importActual('./join-api')),
  getJoinLink: vi.fn().mockResolvedValue({ enabled: false, revision: 0 }),
  listJoinRequests: vi.fn(),
  decideJoinRequest: vi.fn().mockResolvedValue({}),
}))
vi.mock('../inbox/api', () => ({ announceInboxChange: vi.fn() }))
const wrappers: ReturnType<typeof mount>[] = []
afterEach(() => {
  wrappers.splice(0).forEach((w) => w.unmount())
  vi.clearAllMocks()
})
async function render() {
  vi.mocked(listJoinRequests).mockResolvedValue({
    items: [
      {
        id: 'request',
        username: 'newuser',
        displayName: '新成员',
        status: 'PENDING',
        requestedRoles: ['TEST'],
        message: '参与测试',
        revision: 3,
        accountEnabled: true,
      },
    ],
    total: 1,
  } as never)
  const router = createRouter({
    history: createMemoryHistory(),
    routes: [{ path: '/', component: { template: '<div />' } }],
  })
  await router.push('/')
  const wrapper = mount(ProjectJoinPanel, {
    props: { projectId: 'p', archived: false },
    global: {
      plugins: [router],
      stubs: {
        ElDialog: {
          props: ['modelValue'],
          template: '<div v-if="modelValue"><slot/><slot name="footer"/></div>',
        },
      },
    },
  })
  wrappers.push(wrapper)
  await flushPromises()
  return wrapper
}
const click = async (wrapper: ReturnType<typeof mount>, text: string) => {
  await wrapper
    .findAll('button')
    .find((b) => b.text() === text)!
    .trigger('click')
  await flushPromises()
}
describe('经理处理加入申请', () => {
  it('确认角色后才批准，带当前申请修订号且不默认授予管理员身份', async () => {
    const wrapper = await render()
    await click(wrapper, '确认角色并加入')
    expect(decideJoinRequest).not.toHaveBeenCalled()
    await click(wrapper, '批准并加入')
    expect(decideJoinRequest).toHaveBeenCalledWith('p', 'request', {
      revision: 3,
      approve: true,
      roles: ['TEST'],
      reason: '',
    })
  })
  it('拒绝必须说明原因，归档项目不提供批准入口', async () => {
    const wrapper = await render()
    await click(wrapper, '拒绝申请')
    await click(wrapper, '确认拒绝')
    expect(decideJoinRequest).not.toHaveBeenCalled()
    await wrapper.get('textarea[aria-label="加入申请拒绝原因"]').setValue('请先确认参与范围')
    await click(wrapper, '确认拒绝')
    expect(decideJoinRequest).toHaveBeenCalledWith(
      'p',
      'request',
      expect.objectContaining({ approve: false, reason: '请先确认参与范围' }),
    )
    await wrapper.setProps({ archived: true })
    expect(wrapper.findAll('button').some((b) => b.text() === '确认角色并加入')).toBe(false)
  })
})
