<script setup lang="ts">
import { onBeforeUnmount, ref, watch } from 'vue'
import { useRoute, useRouter } from 'vue-router'
import { ElAlert, ElButton, ElSkeleton } from 'element-plus'
import { errorMessage } from '../../shared/http'
import { getWork, getWorkByReference, workLocation, workUrl } from './api'
import type { WorkDetail } from './api'
import WorkDetailPage from './WorkDetailPage.vue'

const route = useRoute(),
  router = useRouter()
const detail = ref<WorkDetail | null>(null)
const busy = ref(true),
  error = ref('')
let version = 0
let disposed = false
async function load() {
  const ticket = ++version
  busy.value = true
  error.value = ''
  detail.value = null
  try {
    const data =
      typeof route.params.reference === 'string'
        ? await getWorkByReference(route.params.reference)
        : await getWork(String(route.params.id), String(route.params.itemId))
    if (disposed || ticket !== version) return
    const { projectId, id, workNumber } = data.item
    const canonical = workUrl(projectId, id, workNumber)
    if (route.path !== canonical || Object.keys(route.query).length > 0) {
      const from =
        typeof route.query.from === 'string' ? route.query.from : router.options.history.state.workReturn
      await router.replace({
        ...workLocation(projectId, id, workNumber, typeof from === 'string' ? from : undefined),
        query: typeof route.query.commentId === 'string' ? { commentId: route.query.commentId } : {},
        hash: route.hash,
        replace: true,
      })
      if (!disposed && ticket === version && router.currentRoute.value.path === canonical) detail.value = data
      return
    }
    detail.value = data
  } catch (cause) {
    if (!disposed && ticket === version) error.value = errorMessage(cause)
  } finally {
    if (!disposed && ticket === version) busy.value = false
  }
}
watch(() => JSON.stringify([route.params.reference, route.params.id, route.params.itemId]), load, {
  immediate: true,
})
onBeforeUnmount(() => {
  disposed = true
  version++
})
</script>

<template>
  <ElSkeleton v-if="busy" :rows="9" animated class="state-card" />
  <div v-else-if="error" class="state-card">
    <ElAlert :title="error" type="error" :closable="false" show-icon />
    <ElButton @click="load">重试</ElButton>
    <RouterLink to="/projects" class="back-link">返回项目空间</RouterLink>
  </div>
  <WorkDetailPage
    v-else-if="detail"
    :key="detail.item.id"
    :context="{ projectId: detail.item.projectId, itemId: detail.item.id }"
    :initial-detail="detail"
  />
</template>
