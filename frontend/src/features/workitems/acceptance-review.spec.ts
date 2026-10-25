import { describe, it, expect, vi } from 'vitest'
import { useAcceptanceReview } from './useAcceptanceReview'
import { getAcceptancePreview } from './api'
import type { AcceptancePreview } from './api'
vi.mock('./api', () => ({ getAcceptancePreview: vi.fn() }))
const preview = (token = 'current'): AcceptancePreview => ({
  unfinishedItems: 1,
  openBugs: 1,
  blockedItems: 0,
  items: [],
  partialAccess: false,
  requiresException: true,
  previewToken: token,
})
describe('父需求验收检查', () => {
  it('未加载清单不能提交；有风险时必须填写例外原因并带上读取到的令牌', async () => {
    const review = useAcceptanceReview()
    expect(() => review.payload()).toThrow('最新子项清单')
    vi.mocked(getAcceptancePreview).mockResolvedValue(preview())
    await review.load('p', 'requirement')
    expect(() => review.payload()).toThrow('例外验收原因')
    review.state.exceptionReason = '子项在下一交付阶段完成'
    expect(review.payload()).toEqual({
      acceptanceToken: 'current',
      acceptanceExceptionReason: '子项在下一交付阶段完成',
    })
  })
  it('读取失败、范围不完整或过期响应均不能沿用旧清单', async () => {
    const review = useAcceptanceReview()
    let resolve!: (value: AcceptancePreview) => void
    vi.mocked(getAcceptancePreview)
      .mockReturnValueOnce(
        new Promise((r) => {
          resolve = r
        }),
      )
      .mockResolvedValueOnce(preview('new'))
    const first = review.load('p', 'old')
    await review.load('p', 'new')
    resolve(preview('old'))
    await first
    expect(review.state.preview?.previewToken).toBe('new')
    vi.mocked(getAcceptancePreview).mockRejectedValueOnce(new Error('网络失败'))
    await review.load('p', 'new')
    expect(() => review.payload()).toThrow('最新子项清单')
    vi.mocked(getAcceptancePreview).mockResolvedValueOnce({ ...preview(), partialAccess: true })
    await review.load('p', 'new')
    review.state.exceptionReason = '不能绕过权限'
    expect(() => review.payload()).toThrow('完整范围权限')
  })
})
