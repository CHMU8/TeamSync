<script setup lang="ts">
import { useVisibleErrors } from '../../shared/useVisibleErrors'
import { onMounted, reactive, ref, watch } from 'vue'
import SegmentedControl from '../../shared/SegmentedControl.vue'
import { listProjectTree, priorityLabel } from '../projects/api'
import type { Project } from '../projects/api'
import { transitionLabel } from './workflow'
import { useRoute, useRouter } from 'vue-router'
import {
  ElAlert,
  ElButton,
  ElEmpty,
  ElInput,
  ElOption,
  ElSelect,
  ElPagination,
  ElSkeleton,
  ElTag,
} from 'element-plus'
import { errorMessage } from '../../shared/http'
import { listMine, workStatusLabel, workStatusType, workTypeLabel, workUrl } from './api'
import type { WorkSummary } from './api'
import { personalPath, workspacePage } from '../../shared/workspace-navigation'

defineProps<{ embedded?: boolean }>()
const emit = defineEmits<{ count: [value: number] }>()
const route = useRoute()
const router = useRouter()

const projects = ref<Project[]>([])
const filters = reactive({ mode: 'all', state: 'active', projectId: '', type: '', risk: '', q: '' })
const modes = [
  { value: 'all', label: '需要我跟进' },
  { value: 'owned', label: '我负责' },
  { value: 'review', label: '等待我验收' },
  { value: 'created', label: '我创建' },
]
onMounted(async () => {
  try {
    projects.value = await listProjectTree()
  } catch (cause) {
    error.value = errorMessage(cause)
  }
})
function filterChanged() {
  void router.push(personalPath('work', { ...filters }))
}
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
    const result = await listMine(page.value, filters)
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
  () => route.fullPath,
  () => {
    for (const key of Object.keys(filters) as (keyof typeof filters)[])
      filters[key] =
        typeof route.query[key] === 'string'
          ? String(route.query[key])
          : key === 'mode'
            ? 'all'
            : key === 'state'
              ? 'active'
              : ''
    page.value = workspacePage(route.query.page)
    void load()
  },
  { immediate: true },
)
function changePage(value: number) {
  void router.push(personalPath('work', { ...filters, page: String(value) }))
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
    <SegmentedControl
      v-model="filters.mode"
      label="工作责任"
      :options="modes"
      @update:model-value="filterChanged"
    />
    <form class="search-toolbar my-work-filters" @submit.prevent="filterChanged">
      <ElSelect
        v-model="filters.projectId"
        filterable
        clearable
        aria-label="筛选项目"
        placeholder="全部项目"
        @change="filterChanged"
        ><ElOption v-for="p in projects" :key="p.id" :value="p.id" :label="p.name"
      /></ElSelect>
      <ElSelect
        v-model="filters.type"
        clearable
        aria-label="筛选工作类型"
        placeholder="全部类型"
        @change="filterChanged"
        ><ElOption value="REQUIREMENT" label="需求" /><ElOption value="TASK" label="任务" /><ElOption
          value="BUG"
          label="BUG"
      /></ElSelect>
      <ElSelect v-model="filters.state" aria-label="筛选完成情况" @change="filterChanged"
        ><ElOption value="active" label="未完成" /><ElOption value="finished" label="已结束" /><ElOption
          value="all"
          label="全部状态"
      /></ElSelect>
      <ElSelect
        v-model="filters.risk"
        clearable
        aria-label="筛选工作风险"
        placeholder="全部风险"
        @change="filterChanged"
        ><ElOption value="overdue" label="逾期" /><ElOption value="blocked" label="阻塞"
      /></ElSelect>
      <ElInput
        v-model="filters.q"
        aria-label="筛选关键词"
        placeholder="标题或编号"
        maxlength="120"
        clearable
        @clear="filterChanged"
      /><ElButton native-type="submit">查找</ElButton>
    </form>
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
          query: { from: personalPath('work', { ...filters, page: String(page) }) },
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
        <p class="field-help">{{ priorityLabel(item.priority) }}</p>
        <p class="field-help">{{ item.responsibilityReasons?.join(' · ') }}</p>
        <p v-if="item.allowedTransitions?.length" class="field-help">
          下一步：{{ transitionLabel(item.status, item.allowedTransitions[0] || '') }}
        </p>
        <div class="work-card-foot">
          <span>{{ item.projectName || item.itemKey.slice(0, item.itemKey.lastIndexOf('-')) }}</span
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
