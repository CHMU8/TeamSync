import { get, post, remove } from '../../shared/http'
import type { Page } from './api'
export interface JoinLink {
  revision: number
  enabled: boolean
  expiresAt: string | null
  path?: string
}
export interface JoinInvitation {
  projectId: string
  projectName: string
  projectKey: string
  expiresAt: string
  managers: string[]
  isMember: boolean
  roles: string[]
}
export interface JoinRequest {
  id: string
  projectId: string
  projectName: string
  projectKey: string
  projectStatus: string
  userId: string
  username: string
  displayName: string
  accountEnabled: boolean
  status: 'PENDING' | 'APPROVED' | 'REJECTED' | 'CANCELLED'
  message: string
  requestedRoles: string[]
  decisionNote: string
  revision: number
  roles: string[]
  membershipActive: boolean
  createdAt: string
  updatedAt: string
  history: { id: string; actorName: string; action: string; note: string; createdAt: string }[]
}
const base = (projectId: string) => `/projects/${encodeURIComponent(projectId)}`
export const joinStatusLabel = (status: string) =>
  (
    ({ PENDING: '待经理处理', APPROVED: '已批准', REJECTED: '未通过', CANCELLED: '已撤回' }) as Record<
      string,
      string
    >
  )[status] || status
export function invitationCode(value: string) {
  const input = value.trim()
  if (/^[A-Za-z0-9_-]{43}$/.test(input)) return input
  try {
    const url = new URL(input, globalThis.location?.origin || 'https://teamsync.invalid')
    if (!['http:', 'https:'].includes(url.protocol)) return ''
    return /^\/join\/([A-Za-z0-9_-]{43})\/?$/.exec(url.pathname)?.[1] || ''
  } catch {
    return ''
  }
}
export const getJoinLink = (projectId: string) => get<JoinLink>(`${base(projectId)}/join-link`)
export const createJoinLink = (projectId: string, revision: number) =>
  post<JoinLink>(`${base(projectId)}/join-link`, { revision, validDays: 7 })
export const revokeJoinLink = (projectId: string, revision: number) =>
  remove<void>(`${base(projectId)}/join-link`, { revision })
export const getJoinInvitation = (code: string) =>
  get<JoinInvitation>(`/project-join/invitations/${encodeURIComponent(code)}`)
export const submitJoinRequest = (code: string, message: string, requestedRoles: string[]) =>
  post<JoinRequest>('/project-join/requests', { code, message, requestedRoles })
export const listMyJoinRequests = (page = 1) =>
  get<Page<JoinRequest>>(`/project-join/requests?page=${page}&size=20`)
export const cancelJoinRequest = (id: string, revision: number) =>
  post<JoinRequest>(`/project-join/requests/${encodeURIComponent(id)}/cancel`, { revision })
export const listJoinRequests = (projectId: string, status = 'PENDING', page = 1) =>
  get<Page<JoinRequest>>(`${base(projectId)}/join-requests?status=${status}&page=${page}&size=20`)
export const decideJoinRequest = (
  projectId: string,
  id: string,
  input: { revision: number; approve: boolean; roles: string[]; reason: string },
) => post<JoinRequest>(`${base(projectId)}/join-requests/${encodeURIComponent(id)}/decision`, input)
