import { describe, expect, it } from 'vitest'
import { inScope, projectScope, safeWorkspaceReturn, scopeQuery, projectSummaryReturn } from './project-scope'
import { personalPath, personalReturnPath } from './workspace-navigation'
describe('workspace scope and return links', () => {
  it('风险返回只允许站内项目汇总，并保留统计范围', () => {
    expect(projectSummaryReturn('/projects/parent?summaryScope=self')).toBe(
      '/projects/parent?summaryScope=self',
    )
    expect(projectSummaryReturn('//evil.example/projects/parent')).toBeNull()
    expect(projectSummaryReturn('/users?summaryScope=self')).toBeNull()
  })
  it('keeps whole-project, public and subsystem scopes distinct', () => {
    expect(projectScope({ params: {}, query: {} })).toBeUndefined()
    expect(projectScope({ params: {}, query: { subsystemId: 'PUBLIC' } })).toBeNull()
    expect(projectScope({ params: { subsystemId: 'h5' }, query: {} })).toBe('h5')
    expect(scopeQuery(null)).toEqual({ subsystemId: 'PUBLIC' })
    expect(inScope('other', 'h5')).toBe(false)
    expect(inScope('other', undefined)).toBe(true)
  })
  it('keeps personal filters through detail and pagination returns', () => {
    const path = personalPath('work', {
      mode: 'created',
      projectId: 'p1',
      risk: 'blocked',
      q: '中文',
      page: '2',
    })
    expect(personalReturnPath(path)).toBe(path)
    expect(path).toContain('mode=created')
    expect(path).toContain('risk=blocked')
  })
  it('only returns to local known workspaces in the same project', () => {
    expect(safeWorkspaceReturn('/projects/p1/board?subsystemId=h5', 'p1')).toBe(
      '/projects/p1/board?subsystemId=h5',
    )
    expect(safeWorkspaceReturn('/search?q=x', 'p1')).toBe('/search?q=x')
    expect(safeWorkspaceReturn('//evil.example/projects/p1/board', 'p1')).toBeNull()
    expect(safeWorkspaceReturn('/projects/other/board', 'p1')).toBeNull()
  })
})
