import { zipSync, strToU8 } from 'fflate'
import type { SkillFiles, SkillMetadata } from './api'

export async function copyText(text: string): Promise<void> {
  if (navigator.clipboard?.writeText) {
    try {
      await navigator.clipboard.writeText(text)
      return
    } catch {
      /* HTTP fallback below. */
    }
  }
  const previous = document.activeElement
  const field = document.createElement('textarea')
  field.value = text
  field.setAttribute('readonly', '')
  field.style.cssText = 'position:fixed;left:-9999px;top:0;opacity:0'
  document.body.append(field)
  try {
    field.select()
    if (!document.execCommand?.('copy')) throw new Error('复制失败，请手动选择并复制内容')
  } finally {
    field.value = ''
    field.remove()
    if (previous instanceof HTMLElement) previous.focus()
  }
}

export function makeSkillDocument(metadata: SkillMetadata, body: string) {
  const frontmatter = { ...metadata.frontmatter, name: metadata.name, description: metadata.description }
  return `---\n${JSON.stringify(frontmatter, null, 2)}\n---\n\n${body.trim()}\n`
}
export function newSkillFiles(name = 'my-team-skill'): SkillFiles {
  return {
    'SKILL.md': `---\nname: ${name}\ndescription: 根据真实材料整理工作项，并在用户确认后提交。\n---\n\n## 输入\n原始材料与目标项目。\n\n## 执行步骤\n1. 读取项目上下文和指定资料，核对信息缺口。\n2. 按模板生成候选内容，缺少依据时标为待确认。\n3. 校验和预览，用户确认后提交，返回真实编号和链接。\n`,
    'assets/template.md':
      '## 目标\n说明具体问题与来源。\n\n## 范围\n说明实施范围。\n\n## 验收标准\n列出可观察、可验证的结果。\n',
    'assets/output.schema.json': JSON.stringify(
      {
        type: 'object',
        required: ['type', 'title', 'description', 'acceptanceCriteria'],
        properties: {
          title: { type: 'string', minLength: 6 },
          description: { type: 'string', minLength: 20 },
          acceptanceCriteria: { type: 'string', minLength: 12 },
        },
      },
      null,
      2,
    ),
    'references/examples.md': '示例应使用虚构教学内容，并明确标注；实际工作项需要真实来源。\n',
  }
}
export function downloadSkillDraft(name: string, files: SkillFiles) {
  if (!/^[a-z0-9]+(?:-[a-z0-9]+)*$/.test(name)) throw new Error('请先填写有效 Skill 标识')
  const archive: Record<string, Uint8Array> = {}
  for (const [path, text] of Object.entries(files)) {
    if (
      path.startsWith('/') ||
      path.includes('\\') ||
      path.split('/').some((part) => part === '..' || part === '.' || !part)
    )
      throw new Error('文件路径不正确')
    archive[`${name}/${path}`] = strToU8(text)
  }
  const data = zipSync(archive)
  const link = document.createElement('a')
  const url = URL.createObjectURL(new Blob([new Uint8Array(data).buffer], { type: 'application/zip' }))
  link.href = url
  link.download = `${name}-draft.zip`
  link.click()
  globalThis.setTimeout(() => URL.revokeObjectURL(url), 1000)
}
export async function readSkillImport(file: File): Promise<{ files: SkillFiles } | { archive: string }> {
  if (file.size > 832 * 1024) throw new Error('导入文件不能超过 832 KiB；解压文本最多 768 KiB')
  if (file.name.toLowerCase().endsWith('.md')) return { files: { 'SKILL.md': await file.text() } }
  if (!file.name.toLowerCase().endsWith('.zip')) throw new Error('请选择 SKILL.md 或 Skill ZIP 包')
  const bytes = new Uint8Array(await file.arrayBuffer())
  let binary = ''
  for (let i = 0; i < bytes.length; i += 8192) binary += String.fromCharCode(...bytes.subarray(i, i + 8192))
  return { archive: btoa(binary) }
}
