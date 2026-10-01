import { afterEach, describe, expect, it, vi } from 'vitest'
import { flushPromises, mount } from '@vue/test-utils'
import { defineComponent, h } from 'vue'
import { createPinia } from 'pinia'
import { createMemoryHistory, createRouter } from 'vue-router'
import AppShell from './AppShell.vue'
import { useAuthStore } from '../features/auth/store'
import type { Account, AdminRoleOption } from '../features/auth/store'

vi.mock('../shared/useVisibleErrors', () => ({ useVisibleErrors: () => {} }))
vi.mock('../features/projects/ProjectSidebarTree.vue', () => ({
  default: { template: '<div>项目目录</div>' },
}))
vi.mock('../features/inbox/api', () => ({
  getInboxCounts: vi.fn().mockResolvedValue({}),
  inboxPendingCount: () => 0,
}))

const options: AdminRoleOption[] = [
  { role: 'ALL', label: '管理员 · 全部角色', accountName: 'admin' },
  { role: 'PRODUCT', label: '产品', accountName: 'admin_product' },
  { role: 'DESIGN', label: 'UI 设计', accountName: 'admin_ui' },
  { role: 'DEVELOPMENT', label: '研发', accountName: 'admin_dev' },
  { role: 'TEST', label: '测试', accountName: 'admin_test' },
  { role: 'MANAGER', label: '研发经理', accountName: 'admin_manager' },
]
const administrator: Account = {
  id: 'administrator',
  username: 'admin',
  displayName: '管理员',
  platformAdmin: true,
  canSwitchRole: true,
  activeRole: 'ALL',
  roleLabel: options[0]!.label,
  roleAccountName: 'admin',
  roleOptions: options,
}
const wrappers: ReturnType<typeof mount>[] = []
afterEach(() => {
  wrappers.splice(0).forEach((wrapper) => wrapper.unmount())
  document.body.innerHTML = ''
})

async function render(user: Account = administrator, path = '/projects') {
  const pinia = createPinia()
  const auth = useAuthStore(pinia)
  auth.user = { ...user }
  const mountedRoles: string[] = []
  const page = defineComponent({
    setup() {
      mountedRoles.push(auth.user?.activeRole || 'member')
      return () => h('p', '当前业务页面')
    },
  })
  const router = createRouter({
    history: createMemoryHistory(),
    routes: [
      { path: '/projects', component: page, meta: { title: '项目空间' } },
      { path: '/users', component: page, meta: { title: '成员账号', platformAdmin: true } },
      { path: '/:pathMatch(.*)*', component: page },
    ],
  })
  await router.push(path)
  await router.isReady()
  const wrapper = mount(AppShell, { attachTo: document.body, global: { plugins: [pinia, router] } })
  wrappers.push(wrapper)
  await flushPromises()
  return { wrapper, auth, router, mountedRoles }
}

async function selectUI(wrapper: ReturnType<typeof mount>) {
  await wrapper.get('button[aria-label="切换管理员角色"]').trigger('click')
  await flushPromises()
  const item = [...document.querySelectorAll<HTMLElement>('[role="menuitem"]')].find((element) =>
    element.textContent?.includes('admin_ui'),
  )
  const menuText = [...document.querySelectorAll<HTMLElement>('[role="menuitem"]')]
    .map((element) => element.textContent)
    .join('\n')
  expect(item).toBeDefined()
  item!.click()
  await flushPromises()
  return menuText
}

describe('右上角管理员角色菜单', () => {
  it('提供五类角色和恢复全部角色，并刷新当前业务页面', async () => {
    const { wrapper, auth, mountedRoles } = await render()
    vi.spyOn(auth, 'switchRole').mockImplementation(async (role) => {
      const option = options.find((entry) => entry.role === role)!
      auth.user = {
        ...administrator,
        activeRole: role,
        platformAdmin: role === 'ALL',
        roleAccountName: option.accountName,
        roleLabel: option.label,
      }
    })
    const menuText = await selectUI(wrapper)
    expect(auth.switchRole).toHaveBeenCalledWith('DESIGN')
    expect(wrapper.text()).toContain('admin_ui')
    expect(wrapper.text()).not.toContain('成员账号')
    expect(mountedRoles).toEqual(['ALL', 'DESIGN'])
    for (const option of options.slice(1)) expect(menuText).toContain(option.accountName)
    expect(menuText).toContain('管理员 · 全部角色')
  })

  it('普通成员不显示角色切换入口', async () => {
    const { wrapper } = await render({
      id: 'member',
      username: 'designer',
      displayName: '设计师',
      platformAdmin: false,
    })
    expect(wrapper.find('[aria-label="切换管理员角色"]').exists()).toBe(false)
    expect(wrapper.text()).toContain('设计师')
  })

  it('切换到业务角色后离开平台账号管理页', async () => {
    const { wrapper, auth, router } = await render(administrator, '/users')
    vi.spyOn(auth, 'switchRole').mockImplementation(async () => {
      auth.user = { ...administrator, activeRole: 'DESIGN', platformAdmin: false }
    })
    await selectUI(wrapper)
    expect(router.currentRoute.value.path).toBe('/projects')
    expect(wrapper.find('[aria-label="切换管理员角色"]').exists()).toBe(true)
  })

  it('切换失败时保留当前页面和权限，并允许重试', async () => {
    const { wrapper, auth, mountedRoles } = await render()
    vi.spyOn(auth, 'switchRole').mockRejectedValue(new Error('角色切换失败'))
    await selectUI(wrapper)
    expect(auth.user?.activeRole).toBe('ALL')
    expect(mountedRoles).toEqual(['ALL'])
    expect(wrapper.text()).toContain('角色切换失败')
    expect(wrapper.get('button[aria-label="切换管理员角色"]').attributes('disabled')).toBeUndefined()
  })
})
