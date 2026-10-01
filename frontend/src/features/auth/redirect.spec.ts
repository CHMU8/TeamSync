import { describe, expect, it } from 'vitest'
import { loginDestination } from './redirect'

describe('登录后返回原工作上下文', () => {
  it('保留工作项、筛选和资料段落链接', () => {
    const path = '/projects/p1/work-items/w1?from=%2Fprojects%2Fp1%2Fwork-items%3Ftype%3DTASK#feedback'
    expect(loginDestination(path)).toBe(path)
  })
  it.each([
    undefined,
    ['projects'],
    'https://example.com',
    '//example.com',
    '/\\example.com',
    '/%2fexample.com',
    '/%5cexample.com',
    '/login?redirect=/login',
    '/register',
    '/bad%escape',
  ])('无效或外部目标 %s 回到项目空间', (path) => {
    expect(loginDestination(path)).toBe('/projects')
  })
})
