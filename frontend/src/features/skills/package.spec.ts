import { describe, expect, it } from 'vitest'
import { makeSkillDocument, newSkillFiles, readSkillImport } from './package'
describe('Skill 文件编辑', () => {
  it('表单更新保留扩展元数据与正文', () => {
    const text = makeSkillDocument(
      {
        name: 'team-skill',
        description: '新的用途',
        body: '',
        frontmatter: { name: 'old', description: 'old', license: 'MIT', metadata: { author: '团队' } },
      },
      '读取真实来源，然后预览。',
    )
    expect(text).toContain('"license": "MIT"')
    expect(text).toContain('"author": "团队"')
    expect(text).toContain('读取真实来源，然后预览。')
    expect(text).toContain('"name": "team-skill"')
  })
  it('新建内容提供模板和校验规范，导入不接受任意文件或超限内容', async () => {
    const files = newSkillFiles()
    expect(files['SKILL.md']).toContain('用户确认后提交')
    expect(JSON.parse(files['assets/output.schema.json']!).required).toContain('acceptanceCriteria')
    await expect(readSkillImport(new File(['text'], 'private.exe'))).rejects.toThrow('SKILL.md')
    const large = { size: 900 * 1024, name: 'large.zip' } as File
    await expect(readSkillImport(large)).rejects.toThrow('不能超过')
  })
})
