<script setup lang="ts">
import { useVisibleErrors } from '../../shared/useVisibleErrors'
import { ref, watch } from 'vue'
import { useRoute, useRouter } from 'vue-router'
import { ElAlert, ElButton, ElEmpty, ElPagination, ElSkeleton, ElTag } from 'element-plus'
import { errorMessage } from '../../shared/http'
import { listMine, workStatusLabel, workStatusType, workTypeLabel, workUrl } from './api'
import type { WorkSummary } from './api'
import { personalPath, workspacePage } from '../../shared/workspace-navigation'

defineProps<{ embedded?: boolean }>()
const emit = defineEmits<{ count: [value: number] }>()
const route = useRoute()
const router = useRouter()

const items = ref<WorkSummary[]>([])
const total = ref(0)
const page = ref(1)
const busy = ref(true)
const error = ref('')
useVisibleErrors(error)
let requestId = 0
async function load() {
  const current = ++requestId
  busy.value = true
  error.value = ''
  try {
    const result = await listMine(page.value)
    if (current === requestId) {
      items.value = result.items
      total.value = result.total
      emit('count', result.total)
    }
  } catch (cause) {
    if (current === requestId) error.value = errorMessage(cause)
  } finally {
    if (current === requestId) busy.value = false
  }
}
watch(
  () => route.query.page,
  (value) => {
    page.value = workspacePage(value)
    void load()
  },
  { immediate: true },
)
function changePage(value: number) {
  void router.push(personalPath('work', { page: String(value) }))
}
</script>
<template>
  <section>
    <div v-if="!embedded" class="page-heading">
      <div>
        <span class="eyebrow">MY WORK ITEMS</span>
        <h1>我的工作项</h1>
        <p class="muted">我负责的工作，以及等待我评审、验收或回归验证的工作项。完成后会自动移出这里。</p>
      </div>
    </div>
    <div v-if="error" class="state-card">
      <ElAlert :title="error" type="error" :closable="false" show-icon /><ElButton @click="load"
        >重试</ElButton
      >
    </div>
    <ElSkeleton v-else-if="busy" :rows="6" animated class="state-card" />
    <div v-else-if="!items.length" class="state-card empty-card">
      <ElEmpty description="暂无需要我跟进的工作项"
        ><RouterLink to="/projects"><ElButton type="primary">查看参与的项目</ElButton></RouterLink></ElEmpty
      >
    </div>
    <div v-else class="work-list">
      <RouterLink
        v-for="item in items"
        :key="item.id"
        :to="{
          path: workUrl(item.projectId, item.id),
          query: { from: personalPath('work', { page: String(page) }) },
        }"
        class="work-card"
        ><div class="work-card-title">
          <span class="project-key">{{ item.itemKey }}</span
          ><ElTag effect="plain">{{ workTypeLabel(item.type) }}</ElTag
          ><ElTag v-if="item.blocked" type="danger" effect="plain">阻塞</ElTag
          ><ElTag
            :type="workStatusType(item.status)"
            :class="`work-status--${item.status.toLowerCase()}`"
            effect="light"
            >{{ workStatusLabel(item.status) }}</ElTag
          >
        </div>
        <h2>{{ item.title }}</h2>
        <div class="work-card-foot">
          <span>{{ item.itemKey.slice(0, item.itemKey.lastIndexOf('-')) }}</span
          ><span v-if="item.targetDate">目标：{{ item.targetDate }}</span
          ><span class="card-arrow">→</span>
        </div></RouterLink
      >
    </div>
    <ElPagination
      v-if="total > 20"
      v-model:current-page="page"
      :page-size="20"
      :total="total"
      layout="prev, pager, next"
      class="pagination"
      @current-change="changePage"
    />
  </section>
</template>
