import { get, post, put } from '../../shared/http'
export type WorkType = 'REQUIREMENT' | 'TASK' | 'BUG'
export type SkillVisibility = 'PRIVATE' | 'PROJECT' | 'INSTANCE'
export type SkillFiles = Record<string, string>
export interface SkillVersion {
  id: string
  skillId: string
  versionLabel: string
  contentHash: string
  releaseNotes: string
  withdrawn: boolean
  createdAt: string
  files?: SkillFiles
}
export interface Skill {
  id: string
  ownerId: string | null
  ownerName: string | null
  slug: string
  title: string
  description: string
  workType: WorkType
  visibility: SkillVisibility
  projectId: string | null
  sourceVersionId: string | null
  builtin: boolean
  revision: number
  canEdit: boolean
  latestVersion: SkillVersion | null
  adoptedVersionId: string | null
  updatedAt: string
}
export interface SkillDetail {
  skill: Skill
  versions: SkillVersion[]
  draftFiles?: SkillFiles
}
export interface VersionDetail {
  skill: Skill
  version: SkillVersion & { files: SkillFiles }
}
export interface SkillMetadata {
  name: string
  description: string
  frontmatter: Record<string, unknown>
  body: string
}
export interface InspectedSkill {
  files: SkillFiles
  metadata: SkillMetadata
  contentHash: string
}
export interface SkillInput {
  slug: string
  title: string
  workType: WorkType
  visibility: SkillVisibility
  projectId: string | null
  files: SkillFiles
  revision?: number
  sourceVersionId?: string
}
export interface ProjectSkillBinding {
  workType: WorkType
  versionId: string | null
  required: boolean
  revision: number
  skill: Skill | null
  version: SkillVersion | null
}
export interface ProjectSkills {
  items: ProjectSkillBinding[]
  canManage: boolean
}
export interface CandidateBatch {
  projectId: string
  subsystemId?: string | null
  skillVersionId?: string
  items: Record<string, unknown>[]
}
export interface CandidatePreview {
  valid: boolean
  count: number
  previewHash: string
  note: string
  items: {
    index: number
    input: Record<string, unknown>
    normalized: Record<string, unknown>
    skillVersions: SkillVersion[]
  }[]
  issues: { index: number; level: 'error' | 'warning'; code: string; message: string }[]
}
export interface AppliedCandidates {
  count: number
  items: { id: string; title: string; itemKey: string; workNumber?: number; sourceUrl: string }[]
}
const enc = encodeURIComponent
export const listSkills = (query: Record<string, string | number>) =>
  get<{ items: Skill[]; total: number; page: number; size: number }>(
    `/skills?${new URLSearchParams(Object.entries(query).map(([k, v]) => [k, String(v)]))}`,
  )
export const getSkill = (id: string) => get<SkillDetail>(`/skills/${enc(id)}`)
export const getSkillVersion = (id: string) => get<VersionDetail>(`/skill-versions/${enc(id)}`)
export const inspectSkill = (input: { files: SkillFiles } | { archive: string }) =>
  post<InspectedSkill>('/skill-packages/inspect', input)
export const saveSkill = (id: string | null, input: SkillInput) =>
  id ? put<SkillDetail>(`/skills/${enc(id)}`, input) : post<SkillDetail>('/skills', input)
export const publishSkill = (
  id: string,
  input: { revision: number; versionLabel: string; releaseNotes: string },
) => post<SkillDetail>(`/skills/${enc(id)}/versions`, input)
export const adoptSkill = (id: string) => post<SkillDetail>(`/skill-versions/${enc(id)}/adopt`, {})
export const withdrawSkill = (id: string) => post<SkillDetail>(`/skill-versions/${enc(id)}/withdraw`, {})
export const getProjectSkills = (id: string) => get<ProjectSkills>(`/projects/${enc(id)}/skills`)
export const setProjectSkill = (id: string, binding: ProjectSkillBinding) =>
  put<ProjectSkills>(`/projects/${enc(id)}/skills/${binding.workType}`, {
    versionId: binding.versionId,
    required: binding.required,
    revision: binding.revision,
  })
export const previewCandidates = (batch: CandidateBatch) => {
  const { projectId, ...body } = batch
  return post<CandidatePreview>(`/projects/${enc(projectId)}/work-items/preview`, body)
}
export const applyCandidates = (batch: CandidateBatch, previewHash: string, requestKey: string) => {
  const { projectId, ...body } = batch
  return post<AppliedCandidates>(`/projects/${enc(projectId)}/work-items/apply`, {
    ...body,
    previewHash,
    requestKey,
  })
}
export const workTypeLabel = (type: WorkType) => ({ REQUIREMENT: '需求', TASK: '任务', BUG: 'BUG' })[type]
export const visibilityLabel = (value: SkillVisibility) =>
  ({ PRIVATE: '仅本人', PROJECT: '项目成员', INSTANCE: '实例共享' })[value]
