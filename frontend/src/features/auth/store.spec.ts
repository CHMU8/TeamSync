import { beforeEach, describe, expect, it, vi } from 'vitest'
import { createPinia, setActivePinia } from 'pinia'
import { clearCsrf } from '../../shared/http'
import { useAuthStore } from './store'
import type { Account } from './store'

const fetchMock = vi.fn()
const response = (data: unknown, status = 200) =>
  new Response(JSON.stringify(data), { status, headers: { 'Content-Type': 'application/json' } })
const administrator: Account = {
  id: 'admin-id',
  username: 'admin',
  displayName: '管理员',
  platformAdmin: true,
  canSwitchRole: true,
  activeRole: 'ALL',
  roleAccountName: 'admin',
}

beforeEach(() => {
  setActivePinia(createPinia())
  clearCsrf()
  fetchMock.mockReset()
  vi.stubGlobal('fetch', fetchMock)
})

describe('管理员会话角色', () => {
  it('切换后保留真实账号，并为下次切换获取新 CSRF', async () => {
    const auth = useAuthStore()
    auth.user = { ...administrator }
    const ui: Account = {
      ...administrator,
      platformAdmin: false,
      activeRole: 'DESIGN',
      roleAccountName: 'admin_ui',
    }
    fetchMock
      .mockResolvedValueOnce(response({ data: { headerName: 'X-CSRF-TOKEN', token: 'old-csrf' } }))
      .mockResolvedValueOnce(response({ data: ui }))
      .mockResolvedValueOnce(response({ data: { headerName: 'X-CSRF-TOKEN', token: 'new-csrf' } }))
      .mockResolvedValueOnce(response({ data: administrator }))

    await auth.switchRole('DESIGN')
    expect(auth.user).toMatchObject({
      id: 'admin-id',
      username: 'admin',
      activeRole: 'DESIGN',
      platformAdmin: false,
      canSwitchRole: true,
    })
    expect(fetchMock.mock.calls[1]?.[0]).toBe('/api/v1/auth/role')
    expect(fetchMock.mock.calls[1]?.[1]).toMatchObject({
      method: 'POST',
      body: JSON.stringify({ role: 'DESIGN' }),
      headers: { 'X-CSRF-TOKEN': 'old-csrf' },
    })
    await auth.switchRole('ALL')
    expect(fetchMock.mock.calls[3]?.[1]?.headers).toMatchObject({ 'X-CSRF-TOKEN': 'new-csrf' })
    expect(auth.user?.platformAdmin).toBe(true)
  })

  it('切换失败时保留当前角色', async () => {
    const auth = useAuthStore()
    auth.user = { ...administrator }
    fetchMock
      .mockResolvedValueOnce(response({ data: { headerName: 'X-CSRF-TOKEN', token: 'csrf' } }))
      .mockResolvedValueOnce(response({ code: 'ACCESS_DENIED', message: '切换失败' }, 403))
    await expect(auth.switchRole('DESIGN')).rejects.toMatchObject({ status: 403 })
    expect(auth.user?.activeRole).toBe('ALL')
    expect(auth.user?.platformAdmin).toBe(true)
  })

  it('普通账号不会发起角色切换请求', async () => {
    const auth = useAuthStore()
    auth.user = { id: 'ordinary', username: 'designer', displayName: '设计师', platformAdmin: false }
    await expect(auth.switchRole('ALL')).rejects.toMatchObject({ status: 403 })
    expect(fetchMock).not.toHaveBeenCalled()
  })

  it('刷新后仍采用服务端确认的角色', async () => {
    const auth = useAuthStore()
    fetchMock.mockResolvedValueOnce(
      response({ data: { ...administrator, activeRole: 'TEST', platformAdmin: false } }),
    )
    await auth.refresh()
    expect(auth.user?.activeRole).toBe('TEST')
    expect(auth.user?.canSwitchRole).toBe(true)
    expect(auth.initialized).toBe(true)
  })

  it('切换前发起的迟到账号响应不能覆盖新角色', async () => {
    const auth = useAuthStore()
    auth.user = { ...administrator }
    let finish!: (value: Response) => void
    const delayed = new Promise<Response>((resolve) => {
      finish = resolve
    })
    fetchMock
      .mockReturnValueOnce(delayed)
      .mockResolvedValueOnce(response({ data: { headerName: 'X-CSRF-TOKEN', token: 'csrf' } }))
      .mockResolvedValueOnce(
        response({ data: { ...administrator, activeRole: 'DESIGN', platformAdmin: false } }),
      )
    const refresh = auth.refresh()
    await auth.switchRole('DESIGN')
    finish(response({ data: administrator }))
    await refresh
    expect(auth.user?.activeRole).toBe('DESIGN')
    expect(auth.user?.platformAdmin).toBe(false)
  })
})
