import { describe, expect, it, vi } from 'vitest'
import { createPinia } from 'pinia'
import { createMemoryHistory } from 'vue-router'
import { createAppRouter } from '../router'
import { legacyInboxPath, personalPath, personalReturnPath, workspacePage } from './workspace-navigation'

vi.mock('../features/auth/store', () => ({
  useAuthStore: () => ({
    refresh: vi.fn().mockResolvedValue(undefined),
    user: { id: 'member', platformAdmin: false },
  }),
}))

describe('合并工作区的链接兼容', () => {
  it('原计划链接保留项目、查询条件和锚点并进入正确视图', async () => {
    const router = createAppRouter(createPinia(), createMemoryHistory())
    await router.push('/projects/project-1/gantt?column=owner#task')
    expect(router.currentRoute.value.fullPath).toBe('/projects/project-1/plan/timeline?column=owner#task')
    await router.push('/projects/project-1/schedule?weekStart=2026-10-05')
    expect(router.currentRoute.value.fullPath).toBe('/projects/project-1/plan/workload?weekStart=2026-10-05')
    await router.push('/projects/project-1/plan')
    expect(router.currentRoute.value.path).toBe('/projects/project-1/plan/timeline')
  })

  it('旧个人工作与通知链接定位相应视图和页码', async () => {
    const router = createAppRouter(createPinia(), createMemoryHistory())
    await router.push('/work-items/mine?page=3')
    expect(router.currentRoute.value.fullPath).toBe('/my-work?tab=work&page=3')
    await router.push('/inbox?tab=schedule&page=2')
    expect(router.currentRoute.value.fullPath).toBe('/my-work?tab=updates&channel=schedule&page=2')
    expect(legacyInboxPath()).toBe('/my-work?tab=todos')
  })

  it('详情返回只接受工作台站内地址并保留受控视图状态', () => {
    expect(personalReturnPath('/my-work?tab=updates&channel=work&page=2&redirect=https://evil.test')).toBe(
      '/my-work?tab=updates&channel=work&page=2',
    )
    expect(personalReturnPath('//evil.test/my-work')).toBeNull()
    expect(personalReturnPath('/my-work-other?tab=work')).toBeNull()
    expect(personalReturnPath('https://evil.test/my-work')).toBeNull()
    expect(personalReturnPath('/work-items/mine')).toBe('/my-work?tab=work')
  })

  it('非法页码和通知类型恢复有效默认值', () => {
    for (const value of ['-1', '2.2', 'Infinity', '1000001', ['2'], null])
      expect(workspacePage(value)).toBe(1)
    expect(personalPath('updates', { channel: 'unknown', page: '0' })).toBe(
      '/my-work?tab=updates&channel=notifications',
    )
  })
})
