import { get, post, put } from '../../shared/http'
import type { Page } from '../projects/api'

export interface ManagedAccount {
  projects?: { id: string; name: string; status: string; roles: string[] }[]
  id: string
  username: string
  displayName: string
  enabled: boolean
  platformAdmin: boolean
  createdAt: string
}
export interface AccountOption {
  id: string
  username: string
  displayName: string
}
export const listUsers = (page = 1) => get<Page<ManagedAccount>>(`/users?page=${page}&size=20`)
export const createUser = (body: { username: string; displayName: string; password: string }) =>
  post<ManagedAccount>('/users', body)
export const renameUser = (id: string, displayName: string) =>
  put<ManagedAccount>(`/users/${encodeURIComponent(id)}/name`, { displayName })
export const setUserEnabled = (id: string, enabled: boolean) =>
  put<ManagedAccount>(`/users/${encodeURIComponent(id)}/enabled`, { enabled })
export const setPlatformAdmin = (id: string, platformAdmin: boolean) =>
  put<ManagedAccount>(`/users/${encodeURIComponent(id)}/platform-admin`, { platformAdmin })
export const resetUserPassword = (id: string, password: string) =>
  post<void>(`/users/${encodeURIComponent(id)}/reset-password`, { password })
export const changeMyPassword = (currentPassword: string, newPassword: string) =>
  post<void>('/auth/change-password', { currentPassword, newPassword })
