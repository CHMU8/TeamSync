import { describe, expect, it } from 'vitest'
import { emptyWorkInput } from './api'
import { prepareWorkUpload } from './pending'

describe('work item attachment preparation', () => {
  it('replaces pasted image previews with upload tokens and skips removed images', () => {
    const id = '123e4567-e89b-42d3-a456-426614174000'
    const previewUrl = 'blob:https://example.test/123e4567-e89b-42d3-a456-426614174000'
    const file = new File(['picture'], 'paste.png', { type: 'image/png' })
    const pending = [{ id, file, inline: true, previewUrl }]
    const input = { ...emptyWorkInput(), description: `![截图](${previewUrl})` }
    const prepared = prepareWorkUpload(input, pending)
    expect(prepared.item.description).toContain(`teamsync-pending:${id}`)
    expect(prepared.uploads).toEqual([file])
    expect(prepared.files).toEqual([{ id, inline: true }])
    expect(prepareWorkUpload({ ...input, description: '已移除图片' }, pending).uploads).toEqual([])
  })

  it('keeps explicit files and refuses unresolved local image links', () => {
    const file = new File(['proof'], 'proof.log', { type: 'text/plain' })
    const pending = [{ id: '123e4567-e89b-42d3-a456-426614174001', file, inline: false, previewUrl: null }]
    expect(prepareWorkUpload(emptyWorkInput(), pending).uploads).toEqual([file])
    expect(() =>
      prepareWorkUpload({ ...emptyWorkInput(), description: '![x](blob:unknown)' }, pending),
    ).toThrow('尚未准备好的图片')
    expect(() =>
      prepareWorkUpload({ ...emptyWorkInput(), description: '![x](data:image/png;base64,abc)' }, pending),
    ).toThrow('尚未准备好的图片')
  })
})
