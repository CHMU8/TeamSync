import { afterEach, describe, it, expect, vi } from 'vitest'
import { flushPromises, mount } from '@vue/test-utils'
import { createMemoryHistory, createRouter } from 'vue-router'
import BugEvidencePanel from './BugEvidencePanel.vue'
import { supplementBugEvidence } from './api'
import type { WorkItem } from './api'
vi.mock('./api', () => ({ supplementBugEvidence: vi.fn() }))
const wrappers: ReturnType<typeof mount>[] = []
afterEach(() => {
  wrappers.splice(0).forEach((w) => w.unmount())
  vi.clearAllMocks()
})
async function render() {
  const router = createRouter({
    history: createMemoryHistory(),
    routes: [{ path: '/', component: { template: '<div />' } }],
  })
  await router.push('/')
  const wrapper = mount(BugEvidencePanel, {
    props: {
      item: {
        id: 'bug',
        projectId: 'p',
        status: 'CLOSED',
        revision: 7,
        fixSummary: '已有证据',
        fixVersion: null,
        verificationNote: null,
      } as WorkItem,
    },
    global: {
      plugins: [router],
      stubs: {
        ElDialog: {
          props: ['modelValue'],
          template: '<div v-if="modelValue"><slot/><slot name="footer"/></div>',
        },
      },
    },
  })
  wrappers.push(wrapper)
  await wrapper.find('button').trigger('click')
  await flushPromises()
  return wrapper
}
describe('历史 BUG 补录', () => {
  it('已有证据只读，缺少依据不提交；冲突后保留输入和打开时的修订号', async () => {
    const wrapper = await render()
    expect(wrapper.get('textarea[aria-label="补录修复说明"]').attributes('disabled')).toBeDefined()
    await wrapper.get('input[aria-label="补录修复版本"]').setValue('build-42')
    await wrapper.get('textarea[aria-label="补录回归记录"]').setValue('真实回归通过')
    const save = () =>
      wrapper
        .findAll('button')
        .find((x) => x.text() === '保存补录')!
        .trigger('click')
    await save()
    expect(supplementBugEvidence).not.toHaveBeenCalled()
    await wrapper.get('textarea[aria-label="补录依据"]').setValue('历史报告 QA-42')
    await wrapper.setProps({ item: { ...wrapper.props('item'), revision: 8 } })
    vi.mocked(supplementBugEvidence).mockRejectedValueOnce(new Error('修订已变化'))
    await save()
    await flushPromises()
    expect(supplementBugEvidence).toHaveBeenCalledWith(
      'p',
      'bug',
      expect.objectContaining({ revision: 7, fixVersion: 'build-42', evidenceSource: '历史报告 QA-42' }),
    )
    expect(wrapper.text()).toContain('修订已变化')
    expect(wrapper.get('input[aria-label="补录修复版本"]').element).toHaveProperty('value', 'build-42')
  })
})
