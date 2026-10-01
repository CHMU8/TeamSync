import { defineStore } from 'pinia'
import { ref } from 'vue'
import { ApiError, clearCsrf, get, post } from '../../shared/http'

export interface Account {
  id: string
  username: string
  displayName: string
  platformAdmin: boolean
  canSwitchRole?: boolean
  activeRole?: AdminRole | ''
  roleLabel?: string
  roleAccountName?: string
  roleOptions?: AdminRoleOption[]
}

export type AdminRole = 'ALL' | 'PRODUCT' | 'DESIGN' | 'DEVELOPMENT' | 'TEST' | 'MANAGER'
export interface AdminRoleOption {
  role: AdminRole
  label: string
  accountName: string
}

export const useAuthStore = defineStore('auth', () => {
  const user = ref<Account | null>(null)
  const initialized = ref(false)
  let pending: Promise<void> | undefined
  let sessionVersion = 0
  let refreshVersion = 0
  async function refresh(): Promise<void> {
    const session = sessionVersion
    const request = ++refreshVersion
    try {
      const next = await get<Account>('/auth/me')
      if (session !== sessionVersion || request !== refreshVersion) return
      user.value = next
      initialized.value = true
    } catch (error) {
      if (session !== sessionVersion || request !== refreshVersion) return
      if (error instanceof ApiError && error.status === 401) {
        user.value = null
        initialized.value = true
        return
      }
      throw error
    }
  }
  async function ensure(): Promise<void> {
    if (initialized.value) return
    if (!pending)
      pending = refresh().finally(() => {
        pending = undefined
      })
    return pending
  }
  async function login(username: string, password: string): Promise<void> {
    await post<void>('/auth/login', new URLSearchParams({ username: username.trim(), password }))
    sessionVersion++
    clearCsrf()
    await refresh()
  }
  async function logout(): Promise<void> {
    await post<void>('/auth/logout')
    sessionVersion++
    clearCsrf()
    user.value = null
    initialized.value = true
  }
  async function switchRole(role: AdminRole): Promise<void> {
    if (!user.value?.canSwitchRole)
      throw new ApiError(403, 'PLATFORM_ADMIN_REQUIRED', '只有平台管理员可以切换角色')
    const next = await post<Account>('/auth/role', { role })
    sessionVersion++
    clearCsrf()
    user.value = next
    initialized.value = true
  }
  function invalidate(): void {
    sessionVersion++
    clearCsrf()
    user.value = null
    initialized.value = true
  }
  return { user, initialized, ensure, refresh, login, logout, switchRole, invalidate }
})
