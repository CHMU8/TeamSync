import { afterEach, describe, expect, it, vi } from 'vitest'
import { flushPromises, mount } from '@vue/test-utils'
import { ElInput } from 'element-plus'
import DocumentEditor from './DocumentEditor.vue'
import { reuseDocumentAttachments } from './api'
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
    } as DocumentDetail)
    await reuseButton(wrapper).trigger('click')
    await flushPromises()
    expect(reuseDocumentAttachments).toHaveBeenLastCalledWith('project', 'document', 'version', 4)
    expect(wrapper.emitted('changed')).toHaveLength(1)
  })
})
