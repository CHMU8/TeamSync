import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { flushPromises, mount } from '@vue/test-utils'
import SkillsPage from './SkillsPage.vue'
import { getSkill, getSkillVersion, inspectSkill, listSkills, saveSkill } from './api'
import type { Skill, SkillDetail, SkillFiles, SkillVersion } from './api'
vi.mock('vue-router', () => ({ useRoute: () => ({ query: {} }), onBeforeRouteLeave: vi.fn() }))
vi.mock('./SkillCandidatePanel.vue', () => ({ default: { template: '<div>候选预览入口</div>' } }))

vi.mock('../projects/api', () => ({ listProjectTree: vi.fn().mockResolvedValue([]) }))
vi.mock('./api', async () => ({
  ...(await vi.importActual('./api')),
  listSkills: vi.fn(),
  getSkill: vi.fn(),
  getSkillVersion: vi.fn(),
  inspectSkill: vi.fn(),
  saveSkill: vi.fn(),
}))
const oldVersion: SkillVersion = {
  id: 'version-old',
  skillId: 'shared-skill',
  versionLabel: '1.0.0',
  contentHash: 'old-hash',
  releaseNotes: '稳定版本',
  withdrawn: false,
  createdAt: '2026-10-12T00:00:00Z',
}
const newVersion: SkillVersion = {
  ...oldVersion,
  id: 'version-new',
  versionLabel: '1.1.0',
  contentHash: 'new-hash',
}
const skill: Skill = {
  id: 'shared-skill',
  ownerId: 'other',
  ownerName: '团队成员',
  slug: 'team-task',
  title: '共享任务规范',
  description: '根据实际材料拆解任务',
  workType: 'TASK',
  visibility: 'INSTANCE',
  projectId: null,
  sourceVersionId: null,
  builtin: false,
  revision: 2,
  canEdit: false,
  latestVersion: newVersion,
  adoptedVersionId: oldVersion.id,
  updatedAt: '2026-10-13T00:00:00Z',
}
const files: SkillFiles = {
  'SKILL.md':
    '---\nname: team-task\ndescription: 根据实际材料拆解任务\nlicense: MIT\n---\n\n只读来源，再预览并确认。',
  'assets/template.md': '旧版输出模板',
}
const detail: SkillDetail = { skill, versions: [newVersion, oldVersion] }
const wrappers: ReturnType<typeof mount>[] = []
beforeEach(() => {
  vi.mocked(listSkills)
    .mockReset()
    .mockResolvedValue({ items: [structuredClone(skill)], total: 1, page: 1, size: 12 })
  vi.mocked(getSkill).mockReset().mockResolvedValue(structuredClone(detail))
  vi.mocked(getSkillVersion)
    .mockReset()
    .mockImplementation(async (id) => ({
      skill: structuredClone(skill),
      version: { ...(id === oldVersion.id ? oldVersion : newVersion), files: structuredClone(files) },
    }))
  vi.mocked(inspectSkill)
    .mockReset()
    .mockImplementation(async (input) => ({
      files: 'files' in input ? input.files : files,
      contentHash: 'hash',
      metadata: {
        name: 'team-task',
        description: skill.description,
        body: '只读来源，再预览并确认。',
        frontmatter: { name: 'team-task', description: skill.description, license: 'MIT' },
      },
    }))
  vi.mocked(saveSkill)
    .mockReset()
    .mockImplementation(async (_id, input) => ({
      skill: {
        ...skill,
        id: 'my-copy',
        slug: input.slug,
        title: input.title,
        canEdit: true,
        revision: 0,
        latestVersion: null,
        adoptedVersionId: null,
      },
      versions: [],
      draftFiles: input.files,
    }))
})
afterEach(() => {
  wrappers.splice(0).forEach((w) => w.unmount())
  document.body.innerHTML = ''
  vi.restoreAllMocks()
})
async function open() {
  const wrapper = mount(SkillsPage, {
    attachTo: document.body,
    global: { stubs: { RouterLink: { template: '<a><slot/></a>' }, teleport: true } },
  })
  wrappers.push(wrapper)
  await flushPromises()
  return wrapper
}
async function click(wrapper: ReturnType<typeof mount>, label: string) {
  await wrapper
    .findAll('button')
    .find((b) => b.text().trim() === label)!
    .trigger('click')
  await flushPromises()
}
describe('Skill 库复用与编辑', () => {
  it('打开本人引用的旧版本，下载链接保持固定版本且不暴露作者草稿', async () => {
    const wrapper = await open()
    await click(wrapper, '查看与使用')
    expect(getSkillVersion).toHaveBeenCalledExactlyOnceWith(oldVersion.id)
    expect(wrapper.text()).toContain('有新版本，引用仍保持原版本')
    expect(wrapper.find(`a[href="/api/v1/skill-versions/${oldVersion.id}/download"]`).exists()).toBe(true)
    expect(wrapper.text()).not.toContain('编辑草稿')
    await click(wrapper, 'assets/template.md')
    expect(wrapper.text()).toContain('旧版输出模板')
  })
  it('复制固定版本后以自己的私有草稿保存，保留来源与元数据', async () => {
    const wrapper = await open()
    await click(wrapper, '查看与使用')
    await click(wrapper, '复制后修改')
    await click(wrapper, '保存草稿')
    expect(saveSkill).toHaveBeenCalledOnce()
    const [id, input] = vi.mocked(saveSkill).mock.calls[0]!
    expect(id).toBeNull()
    expect(input.visibility).toBe('PRIVATE')
    expect(input.sourceVersionId).toBe(oldVersion.id)
    expect(input.files['SKILL.md']).toContain('"license": "MIT"')
    expect(input.slug).toBe('team-task-copy')
  })
})
