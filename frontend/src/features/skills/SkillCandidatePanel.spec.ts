import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { flushPromises, mount } from '@vue/test-utils'
import { ElMessageBox, ElSelect } from 'element-plus'
import SkillCandidatePanel from './SkillCandidatePanel.vue'
import { applyCandidates, previewCandidates } from './api'
import type { CandidatePreview, VersionDetail } from './api'
vi.mock('./api', () => ({ applyCandidates: vi.fn(), previewCandidates: vi.fn() }))
vi.mock('../projects/api', () => ({ listSubsystems: vi.fn().mockResolvedValue([]) }))
const version: VersionDetail = {
  skill: {
    id: 'skill',
    title: '任务模板',
    workType: 'TASK',
    ownerId: 'owner',
    ownerName: '作者',
    slug: 'test-skill',
    description: '任务规范',
    visibility: 'INSTANCE',
    projectId: null,
    sourceVersionId: null,
    builtin: false,
    revision: 1,
    canEdit: false,
    latestVersion: null,
    adoptedVersionId: null,
    updatedAt: '2026-10-13T00:00:00Z',
  },
  version: {
    id: 'fixed-version',
    skillId: 'skill',
    versionLabel: '1.0.0',
    contentHash: 'hash',
    releaseNotes: '',
    withdrawn: false,
    createdAt: '2026-10-13T00:00:00Z',
    files: { 'SKILL.md': 'rules' },
  },
}
const candidate = {
  type: 'TASK',
  title: '具体任务标题',
  description: '依据真实材料实施这个任务',
  acceptanceCriteria: '输入正确与异常数据后分别展示约定结果',
}
const preview: CandidatePreview = {
  valid: true,
  count: 1,
  previewHash: 'preview-for-original-input',
  note: '只读预览',
  issues: [],
  items: [{ index: 0, input: candidate, normalized: candidate, skillVersions: [] }],
}
const wrappers: ReturnType<typeof mount>[] = []
beforeEach(() => {
  vi.mocked(previewCandidates).mockReset().mockResolvedValue(preview)
  vi.mocked(applyCandidates)
    .mockReset()
    .mockResolvedValue({
      count: 1,
      items: [
        { id: 'created', title: '具体任务标题', itemKey: 'P-1', sourceUrl: '/projects/p/work-items/created' },
      ],
    })
  vi.spyOn(ElMessageBox, 'confirm').mockResolvedValue('confirm' as never)
})
afterEach(() => {
  wrappers.splice(0).forEach((w) => w.unmount())
  vi.restoreAllMocks()
})
async function open() {
  const wrapper = mount(SkillCandidatePanel, {
    props: {
      version,
      projects: [
        {
          id: 'p',
          name: '测试项目',
          status: 'ACTIVE',
          parentId: null,
          projectKey: 'P',
          description: '',
          priority: 2,
          ownerId: 'owner',
          targetDate: null,
          createdAt: '2026-10-13T00:00:00Z',
          revision: 0,
        },
      ],
    },
    global: { stubs: { RouterLink: { props: ['to'], template: '<a><slot/></a>' } } },
  })
  wrappers.push(wrapper)
  wrapper.findAllComponents(ElSelect)[0]!.vm.$emit('update:modelValue', 'p')
  await flushPromises()
  await wrapper.get('textarea').setValue(JSON.stringify([candidate]))
  await flushPromises()
  return wrapper
}
async function click(wrapper: ReturnType<typeof mount>, label: string) {
  await wrapper
    .findAll('button')
    .find((b) => b.text().includes(label))!
    .trigger('click')
  await flushPromises()
}
describe('Skill 候选内容预览', () => {
  it('固定版本进入预览，输入变化后撤销旧预览', async () => {
    const wrapper = await open()
    await click(wrapper, '校验并预览')
    expect(previewCandidates).toHaveBeenCalledExactlyOnceWith({
      projectId: 'p',
      subsystemId: null,
      skillVersionId: 'fixed-version',
      items: [candidate],
    })
    expect(wrapper.text()).toContain('确认并创建 1 项')
    await wrapper.get('textarea').setValue(JSON.stringify([{ ...candidate, title: '已经更改的新任务标题' }]))
    await flushPromises()
    expect(wrapper.text()).not.toContain('确认并创建 1 项')
    expect(applyCandidates).not.toHaveBeenCalled()
  })
  it('提交失败保留预览与请求编号，重试复用同一操作', async () => {
    vi.mocked(applyCandidates).mockRejectedValueOnce(new Error('暂时无法连接'))
    const wrapper = await open()
    await click(wrapper, '校验并预览')
    await click(wrapper, '确认并创建')
    expect(wrapper.text()).toContain('暂时无法连接')
    await click(wrapper, '确认并创建')
    const calls = vi.mocked(applyCandidates).mock.calls
    expect(calls).toHaveLength(2)
    expect(calls[0]).toEqual(calls[1])
    expect(calls[0]![1]).toBe(preview.previewHash)
    expect(wrapper.text()).toContain('P-1 · 具体任务标题')
  })
  it('格式错误不会发送请求或创建业务数据', async () => {
    const wrapper = await open()
    await wrapper.get('textarea').setValue('broken JSON')
    await click(wrapper, '校验并预览')
    expect(wrapper.text()).toContain('请粘贴候选工作项 JSON')
    expect(previewCandidates).not.toHaveBeenCalled()
    expect(applyCandidates).not.toHaveBeenCalled()
  })
})
