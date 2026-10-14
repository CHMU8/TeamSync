import { describe, expect, it } from 'vitest'
import { mount } from '@vue/test-utils'
import CodeReferenceCards from './CodeReferenceCards.vue'
import type { ManualCodeReference } from './api'

const manual = (input: string, url = ''): ManualCodeReference => ({
  id: input,
  referenceId: input,
  kind: 'MANUAL',
  manualInput: input,
  url,
  verification: 'UNVERIFIED',
  commentId: null,
  linkedBy: 'member',
  linkedByName: '填写人',
  linkSource: 'MANUAL_INPUT',
  linkedAt: '2026-10-14T05:00:00Z',
  sourceUrl: '/tasks/1',
})
describe('手动代码引用展示', () => {
  it('清楚标记未核验，普通文本不生成 Git 作者、分支或可执行链接', () => {
    const wrapper = mount(CodeReferenceCards, {
      props: { items: [manual('javascript:alert(1)'), manual('<script>example</script>')] },
    })
    expect(wrapper.text()).toContain('手动填写 · 未核验')
    expect(wrapper.text()).not.toContain('Git 作者')
    expect(wrapper.findAll('a')).toHaveLength(0)
    expect(wrapper.find('script').exists()).toBe(false)
    wrapper.unmount()
  })
  it('有效链接可打开，并保留关联人的身份与解除入口', async () => {
    const url = 'https://git.example.com/group/repo/commit/abcdef7'
    const entry = manual(url, url)
    const wrapper = mount(CodeReferenceCards, { props: { items: [entry], removable: true } })
    expect(wrapper.get('a').attributes('href')).toBe(url)
    expect(wrapper.get('a').attributes('rel')).toBe('noopener noreferrer')
    expect(wrapper.text()).toContain('关联人：填写人')
    await wrapper.get('button').trigger('click')
    expect(wrapper.emitted('unlink')!.at(-1)).toEqual([entry])
    wrapper.unmount()
  })
})
