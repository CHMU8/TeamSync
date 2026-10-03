import { afterEach, describe, expect, it, vi } from 'vitest'
import { flushPromises, mount } from '@vue/test-utils'
import { ElInput } from 'element-plus'
import DocumentEditor from './DocumentEditor.vue'
import { reuseDocumentAttachments, saveDraft } from './api'
import type { DocumentDetail } from './api'
import { ApiError } from '../../shared/http'

vi.mock('../../shared/useVisibleErrors', () => ({ useVisibleErrors: () => {} }))
vi.mock('../../shared/RichTextEditor.vue', () => ({
  __esModule: true,
  default: { props: ['modelValue'], template: '<textarea :value="modelValue" />' },
}))
vi.mock('./api', () => ({
  reuseDocumentAttachments: vi.fn(),
  attachmentUrl: () => '#',
  attachmentPreviewUrl: () => '#',
  getDocument: vi.fn(),
  listMentionCandidates: vi.fn(),
  publishDocument: vi.fn(),
  removeDraftAttachment: vi.fn(),
  saveDraft: vi.fn(),
  uploadAttachment: vi.fn(),
}))
const draft = {
  title: '资料',
  summary: '摘要',
  body: '正文',
  linkUrl: null,
  linkKind: null,
  openapiJson: null,
  revision: 4,
  attachments: [],
}
const wrappers: ReturnType<typeof mount>[] = []
afterEach(() => {
  wrappers.splice(0).forEach((wrapper) => wrapper.unmount())
  vi.clearAllMocks()
})
async function render() {
  const wrapper = mount(DocumentEditor, {
    global: { stubs: { teleport: true } },
    props: {
      draft,
      type: 'MARKDOWN',
      projectId: 'project',
      documentId: 'document',
      nextVersionNumber: 2,
      draftDirty: false,
      archived: false,
      reusableVersionId: 'version',
      reusableAttachmentCount: 1,
    },
  })
  wrappers.push(wrapper)
  await flushPromises()
  return wrapper
}
const reuseButton = (wrapper: ReturnType<typeof mount>) =>
  wrapper.findAll('button').find((button) => button.text().startsWith('沿用上一版附件'))!
describe('上一版附件沿用', () => {
  it('本地尚未保存时保留编辑内容并阻止沿用', async () => {
    const wrapper = await render()
    await wrapper.findAllComponents(ElInput)[0]!.get('input').setValue('还没保存的标题')
    await reuseButton(wrapper).trigger('click')
    expect(reuseDocumentAttachments).not.toHaveBeenCalled()
    expect(wrapper.text()).toContain('请先保存草稿')
    expect(wrapper.findAllComponents(ElInput)[0]!.props('modelValue')).toBe('还没保存的标题')
  })
  it('以当前修订号沿用并触发重新加载，错误时不覆盖现有草稿', async () => {
    const wrapper = await render()
    vi.mocked(reuseDocumentAttachments).mockRejectedValueOnce(
      new ApiError(409, 'STALE_DOCUMENT', '草稿已变化'),
    )
    await reuseButton(wrapper).trigger('click')
    await flushPromises()
    expect(wrapper.emitted('changed')).toBeUndefined()
    expect(wrapper.text()).toContain('草稿已变化')
    vi.mocked(reuseDocumentAttachments).mockResolvedValueOnce({
      draft: {
        ...draft,
        revision: 5,
        attachments: [
          {
            id: 'new',
            fileName: '图片.png',
            mimeType: 'image/png',
            byteSize: 1,
            sha256: 'hash',
            createdAt: '',
          },
        ],
      },
    } as unknown as DocumentDetail)
    await reuseButton(wrapper).trigger('click')
    await flushPromises()
    expect(reuseDocumentAttachments).toHaveBeenLastCalledWith('project', 'document', 'version', 4)
    expect(wrapper.emitted('changed')).toHaveLength(1)
  })
})
describe('资料草稿离开保护', () => {
  const leave = (wrapper: ReturnType<typeof mount>) =>
    (wrapper.vm as unknown as { confirmLeave: () => Promise<boolean> }).confirmLeave()
  const button = (wrapper: ReturnType<typeof mount>, text: string) =>
    wrapper.findAll('button').find((b) => b.text() === text)!
  it('继续编辑保留输入，放弃修改才恢复已保存值', async () => {
    const wrapper = await render()
    await wrapper.findAllComponents(ElInput)[0]!.get('input').setValue('未保存标题')
    const first = leave(wrapper)
    await flushPromises()
    await button(wrapper, '继续编辑').trigger('click')
    expect(await first).toBe(false)
    expect(wrapper.findAllComponents(ElInput)[0]!.props('modelValue')).toBe('未保存标题')
    const second = leave(wrapper)
    await flushPromises()
    await button(wrapper, '放弃修改').trigger('click')
    expect(await second).toBe(true)
    expect(wrapper.findAllComponents(ElInput)[0]!.props('modelValue')).toBe('资料')
  })
  it('保存冲突时保留输入，成功保存后才允许继续', async () => {
    const wrapper = await render()
    await wrapper.findAllComponents(ElInput)[0]!.get('input').setValue('本地内容')
    const decision = leave(wrapper)
    await flushPromises()
    vi.mocked(saveDraft).mockRejectedValueOnce(new ApiError(409, 'STALE_DOCUMENT', '草稿已变化'))
    await button(wrapper, '保存并继续').trigger('click')
    await flushPromises()
    expect(wrapper.text()).toContain('草稿已变化')
    expect(wrapper.findAllComponents(ElInput)[0]!.props('modelValue')).toBe('本地内容')
    vi.mocked(saveDraft).mockResolvedValueOnce({
      draft: { ...draft, title: '本地内容', revision: 5 },
    } as unknown as DocumentDetail)
    await button(wrapper, '保存并继续').trigger('click')
    await flushPromises()
    expect(await decision).toBe(true)
    expect(saveDraft).toHaveBeenLastCalledWith(
      'project',
      'document',
      expect.objectContaining({ title: '本地内容', revision: 4 }),
    )
  })
  it('刷新保护和迟到重载均不会静默丢失本地编辑', async () => {
    const wrapper = await render()
    await wrapper.findAllComponents(ElInput)[0]!.get('input').setValue('保留内容')
    const event = new Event('beforeunload', { cancelable: true })
    globalThis.dispatchEvent(event)
    expect(event.defaultPrevented).toBe(true)
    await wrapper.setProps({ draft: { ...draft, title: '迟到的服务器内容', revision: 5 } })
    expect(wrapper.findAllComponents(ElInput)[0]!.props('modelValue')).toBe('保留内容')
  })
})
