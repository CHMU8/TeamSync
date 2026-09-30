import { describe, expect, it } from 'vitest'
import { ApiError } from '../../shared/http'
import { parseProjectTree } from './api'

const project = {
  id: 'project-1',
  parentId: null,
  projectKey: 'ZGY',
  name: '浙工业',
  description: '',
  priority: 2,
  status: 'ACTIVE',
  ownerId: 'user-1',
  targetDate: null,
  createdAt: '2026-09-30T00:00:00Z',
  revision: 0,
}

describe('项目树响应', () => {
  it('读取新版节点和创建权限', () => {
    expect(parseProjectTree([{ project, canCreateChild: true }])).toEqual({
      entries: [{ project, canCreateChild: true }],
      legacy: false,
    })
  })

  it('旧版平铺响应仍可展示，但不开放无法确认权限的创建入口', () => {
    expect(parseProjectTree([project])).toEqual({
      entries: [{ project, canCreateChild: false }],
      legacy: true,
    })
    const olderProject = Object.fromEntries(Object.entries(project).filter(([key]) => key !== 'parentId'))
    expect(parseProjectTree([olderProject]).entries[0]?.project.parentId).toBeNull()
  })

  it('格式错误时返回可见错误，而不在页面读取 parentId 时崩溃', () => {
    expect(() => parseProjectTree([{ project: undefined }])).toThrow(ApiError)
    expect(() => parseProjectTree([{ project: undefined }])).toThrow('项目目录数据格式不正确')
  })
})
