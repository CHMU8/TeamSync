<script setup lang="ts">
import StatusBadge from '../../shared/StatusBadge.vue'
import ActionMenu from '../../shared/ActionMenu.vue'
import AppIcon from '../../shared/AppIcon.vue'
import SegmentedControl from '../../shared/SegmentedControl.vue'
import { useVisibleErrors } from '../../shared/useVisibleErrors'
import { onMounted, reactive, ref, watch } from 'vue'
import {
  ElAlert,
  ElButton,
  ElDialog,
  ElEmpty,
  ElOption,
  ElPagination,
  ElProgress,
  ElSelect,
  ElSkeleton,
} from 'element-plus'
import { errorMessage } from '../../shared/http'
import { priorityLabel, updateProject } from '../projects/api'
import { getPortfolio } from './board-api'
import type { PortfolioCard } from './board-api'

const scope = ref<'self' | 'descendants'>('self')
const cards = ref<PortfolioCard[]>([])
const total = ref(0)
const page = ref(1)
const busy = ref(true)
const saving = ref(false)
const error = ref('')
const dialogError = ref('')
useVisibleErrors(error, dialogError)
const editing = ref<PortfolioCard | null>(null)
const editDialog = ref(false)
const editForm = reactive({ priority: 2, targetDate: '' })
let requestId = 0
async function load() {
  const current = ++requestId
  busy.value = true
  error.value = ''
  try {
    const result = await getPortfolio(page.value, scope.value)
    if (current === requestId) {
      cards.value = result.items
      total.value = result.total
    }
  } catch (cause) {
    if (current === requestId) error.value = errorMessage(cause)
  } finally {
    if (current === requestId) busy.value = false
  }
}
function openEdit(card: PortfolioCard) {
  editing.value = card
  editDialog.value = true
  editForm.priority = card.project.priority
  editForm.targetDate = card.project.targetDate || ''
  dialogError.value = ''
}
async function saveEdit() {
  if (!editing.value) return
  saving.value = true
  dialogError.value = ''
  const project = editing.value.project
  try {
    await updateProject(project.id, {
      name: project.name,
      description: project.description,
      status: project.status,
      ownerId: project.ownerId,
      priority: editForm.priority,
      targetDate: editForm.targetDate || null,
      revision: project.revision,
    })
    editing.value = null
    editDialog.value = false
    await load()
  } catch (cause) {
    dialogError.value = errorMessage(cause)
  } finally {
    saving.value = false
  }
}
onMounted(load)
function riskTarget(projectId: string, risk: string) {
  return scope.value === 'descendants'
    ? { path: `/projects/${projectId}`, query: { summaryScope: scope.value, summaryRisk: risk } }
    : {
        path: `/projects/${projectId}/work-items`,
        query: {
          state: 'active',
          summaryFrom: `/projects/${projectId}?summaryScope=self`,
          ...(risk === 'bugs' ? { type: 'BUG' } : { risk }),
        },
      }
}
watch(scope, () => {
  page.value = 1
  void load()
})
</script>

<template>
  <section>
    <div class="page-heading">
      <div>
        <span class="eyebrow">PROJECT PORTFOLIO</span>
        <h1>项目优先级看板</h1>
        <p class="muted">按项目优先级排序。进度与风险只统计我当前有权访问的工作项。</p>
      </div>
    </div>
    <SegmentedControl
      v-model="scope"
      label="看板汇总范围"
      :options="[
        { value: 'self', label: '各项目自身' },
        { value: 'descendants', label: '包含子项目' },
      ]"
      class="section-tabs"
    />
    <div v-if="error" class="state-card">
      <ElAlert :title="error" type="error" :closable="false" show-icon />
      <ElButton @click="load">重试</ElButton>
    </div>
    <ElSkeleton v-else-if="busy" :rows="6" animated class="state-card" />
    <div v-else-if="!cards.length" class="state-card empty-card">
      <ElEmpty description="暂无可访问的项目" />
    </div>
    <div v-else class="portfolio-list">
      <article v-for="card in cards" :key="card.project.id" class="detail-panel section-panel portfolio-card">
        <div class="section-title">
          <div>
            <span class="eyebrow">{{ card.project.projectKey }}</span>
            <h2>{{ card.project.name }}</h2>
          </div>
          <div class="heading-actions">
            <StatusBadge kind="priority" :value="card.project.priority" />
            <StatusBadge
              kind="project-status"
              :value="card.project.status"
              class="`project-status--${card.project.status.toLowerCase()}`"
            />
          </div>
        </div>
        <p class="muted">
          负责人：{{ card.ownerName }} · 目标：{{ card.project.targetDate || '未设置' }} ·
          {{ card.scheduled ? '已排期' : '未排期' }}
        </p>
        <div class="portfolio-progress">
          <div>
            <strong>{{
              scope === 'descendants' ? `含 ${card.projectCount} 个可访问项目的进度` : '叶子任务进度'
            }}</strong>
            <span>{{ card.completedLeafTasks }} / {{ card.effectiveLeafTasks }}</span>
          </div>
          <ElProgress
            v-if="card.effectiveLeafTasks"
            :percentage="Math.round((card.completedLeafTasks / card.effectiveLeafTasks) * 100)"
            :stroke-width="9"
          />
          <p v-else class="muted">暂无可计算的叶子任务</p>
        </div>
        <div class="portfolio-risks">
          <RouterLink :to="riskTarget(card.project.id, 'bugs')" :class="{ 'metric-bugs': card.openBugs > 0 }"
            >未关闭 BUG <strong>{{ card.openBugs }}</strong></RouterLink
          >
          <RouterLink
            :to="riskTarget(card.project.id, 'blocked')"
            :class="{ 'metric-blocked': card.blockedItems > 0 }"
            >已阻塞 <strong>{{ card.blockedItems }}</strong></RouterLink
          >
          <RouterLink
            :to="riskTarget(card.project.id, 'overdue')"
            :class="{ 'metric-overdue': card.overdueItems > 0 }"
            >已逾期 <strong>{{ card.overdueItems }}</strong></RouterLink
          >
        </div>
        <div class="portfolio-actions">
          <RouterLink :to="`/projects/${card.project.id}/board`" class="inline-navigation"
            ><AppIcon name="portfolio" />工作看板</RouterLink
          >
          <RouterLink :to="`/projects/${card.project.id}/plan/workload`" class="inline-navigation"
            ><AppIcon name="calendar" />人员负荷</RouterLink
          >
          <RouterLink :to="`/projects/${card.project.id}`" class="inline-navigation"
            >项目详情 <AppIcon name="next"
          /></RouterLink>
          <ActionMenu
            v-if="card.canManage && card.project.status !== 'ARCHIVED'"
            label="项目优先级设置"
            icon="settings"
            :actions="[{ key: 'priority', label: '调整优先级与目标', icon: 'edit' }]"
            @select="openEdit(card)"
          />
        </div>
      </article>
    </div>
    <ElPagination
      v-if="total > 20"
      v-model:current-page="page"
      :page-size="20"
      :total="total"
      layout="prev, pager, next"
      class="pagination"
      @current-change="load"
    />
    <ElDialog
      v-model="editDialog"
      title="项目优先级与目标日期"
      width="min(460px, 94vw)"
      :close-on-click-modal="!saving"
    >
      <ElAlert
        v-if="dialogError"
        :title="dialogError"
        type="error"
        :closable="false"
        show-icon
        class="form-alert"
      />
      <label class="planning-field"
        >项目优先级
        <ElSelect v-model="editForm.priority" :disabled="saving">
          <ElOption v-for="value in [0, 1, 2, 3]" :key="value" :value="value" :label="priorityLabel(value)" />
        </ElSelect>
      </label>
      <label class="planning-field"
        >项目目标日期
        <input v-model="editForm.targetDate" type="date" class="plain-input" :disabled="saving" />
      </label>
      <template #footer>
        <ElButton :disabled="saving" @click="editDialog = false">取消</ElButton>
        <ElButton type="primary" :loading="saving" @click="saveEdit">保存</ElButton>
      </template>
    </ElDialog>
  </section>
</template>
