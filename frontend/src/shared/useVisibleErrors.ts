import { watch, type Ref } from 'vue'
import { ElMessage } from 'element-plus'

/**
 * Keep inline error details and also show them in the current viewport.
 * Form dialogs can be taller than the screen, so an alert at their top is easy to miss.
 */
export function useVisibleErrors(...sources: Ref<string>[]) {
  for (const source of sources) {
    watch(source, (value) => {
      const message = value.trim()
      if (!message) return
      ElMessage.error({
        message,
        duration: 6000,
        showClose: true,
        grouping: true,
        offset: 84,
      })
    })
  }
}
