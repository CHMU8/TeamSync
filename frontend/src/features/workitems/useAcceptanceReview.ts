import { reactive } from 'vue'
import { errorMessage } from '../../shared/http'
import { getAcceptancePreview } from './api'
import type { AcceptancePreview } from './api'
export function useAcceptanceReview() {
  let version = 0
  const state = reactive({
    preview: null as AcceptancePreview | null,
    busy: false,
    error: '',
    exceptionReason: '',
  })
  function reset() {
    version++
    state.preview = null
    state.error = ''
    state.busy = false
    state.exceptionReason = ''
  }
  async function load(projectId: string, itemId: string) {
    const ticket = ++version
    state.busy = true
    state.error = ''
    state.preview = null
    try {
      const data = await getAcceptancePreview(projectId, itemId)
      if (ticket === version) state.preview = data
    } catch (cause) {
      if (ticket === version) state.error = errorMessage(cause)
    } finally {
      if (ticket === version) state.busy = false
    }
  }
  function payload() {
    if (state.busy || !state.preview || state.error) throw new Error('请先成功读取最新子项清单')
    if (state.preview.partialAccess) throw new Error('请由具有完整范围权限的成员验收')
    if (state.preview.requiresException && !state.exceptionReason.trim())
      throw new Error('请填写例外验收原因')
    return {
      acceptanceToken: state.preview.previewToken,
      acceptanceExceptionReason: state.exceptionReason.trim(),
    }
  }
  return { state, reset, load, payload }
}
