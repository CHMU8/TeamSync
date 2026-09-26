import { defineStore } from 'pinia'
import { ref } from 'vue'
import { ApiError, clearCsrf, get, post } from '../../shared/http'

export interface Account {
  id: string
  username: string
  displayName: string
  platformAdmin: boolean
}

export const useAuthStore = defineStore('auth', () => {
  const user = ref<Account | null>(null)
  const initialized = ref(false)
  let pending: Promise<void> | undefined
  async function refresh(): Promise<void> {
    try {
      user.value = await get<Account>('/auth/me')
      initialized.value = true
    } catch (error) {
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
    clearCsrf()
    await refresh()
  }
  async function logout(): Promise<void> {
    await post<void>('/auth/logout')
    clearCsrf()
    user.value = null
    initialized.value = true
  }
  function invalidate(): void {
    clearCsrf()
    user.value = null
    initialized.value = true
  }
  return { user, initialized, ensure, refresh, login, logout, invalidate }
})
