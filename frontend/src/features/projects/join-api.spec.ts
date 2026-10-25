import { describe, it, expect } from 'vitest'
import { invitationCode } from './join-api'
describe('项目申请链接', () => {
  it('只提取格式正确的申请码，兼容完整链接与相对路径', () => {
    const code = 'a'.repeat(43)
    expect(invitationCode(code)).toBe(code)
    expect(invitationCode(`https://teamsync.example/join/${code}`)).toBe(code)
    expect(invitationCode(`/join/${code}`)).toBe(code)
    expect(invitationCode(`javascript:/join/${code}`)).toBe('')
    expect(invitationCode('/projects/private')).toBe('')
    expect(invitationCode('x'.repeat(44))).toBe('')
  })
})
