import { get, post } from '../../shared/http'
export interface Project {
  id: string
  projectKey: string
  name: string
  description: string
  priority: number
  status: string
  ownerId: string
  createdAt: string
  revision: number
}
export interface Page<T> {
  items: T[]
  total: number
  page: number
  size: number
}
export interface ProjectDetail {
  project: Project
  roles: string[]
}
export interface CreateProject {
  key: string
  name: string
  description: string
  priority: number
}
export const listProjects = (page = 1) => get<Page<Project>>(`/projects?page=${page}&size=12`)
export const getProject = (id: string) => get<ProjectDetail>(`/projects/${encodeURIComponent(id)}`)
export const createProject = (body: CreateProject) => post<ProjectDetail>('/projects', body)
export const priorityLabel = (priority: number) =>
  ['P0 · 最高', 'P1 · 高', 'P2 · 中', 'P3 · 低'][priority] || '未设置'
