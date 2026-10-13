import { get } from '../../shared/http'
import type { Page } from '../projects/api'
export type SearchKind = 'ALL' | 'WORK' | 'DOCUMENT' | 'PROJECT' | 'RELEASE'
export interface SearchHit {
  kind: Exclude<SearchKind, 'ALL'>
  id: string
  projectId: string
  subsystemId: string | null
  workNumber?: number
  itemKey: string
  type: string
  title: string
  summary: string
  status: string
  updatedAt: string
}
export const search = (q: string, kind: SearchKind, projectId: string, page: number) => {
  const query = new URLSearchParams({ q, kind, page: String(page), size: '20' })
  if (projectId) query.set('projectId', projectId)
  return get<Page<SearchHit>>(`/search?${query}`)
}
