<script setup lang="ts">
import { computed, onBeforeUnmount, reactive, ref, watch } from 'vue'
import { onBeforeRouteLeave, onBeforeRouteUpdate } from 'vue-router'
import {
  ElAlert,
  ElButton,
  ElDialog,
  ElFormItem,
  ElInput,
  ElMessageBox,
  ElSkeleton,
  ElTag,
} from 'element-plus'
import { errorMessage } from '../../shared/http'
import PlanTableSelect from '../planning/PlanTableSelect.vue'
import { registerContextLeaveCheck } from '../../shared/navigation-guards'
import { randomUuid } from '../../shared/uuid'
import type { WorkSummary } from './api'
import { getProjectGantt, saveProjectGantt } from '../planning/project-gantt-api'
import type { ProjectGanttPlan } from '../planning/project-gantt-api'
import { planRows, validatePlan } from '../planning/project-gantt'
import { planTaskTitle } from '../planning/plan-source'
import { PlanSaveQueue } from '../planning/project-gantt-save'
import type { PlanSaveState } from '../planning/project-gantt-save'
import { availableWorkPlanTasks, changeWorkPlan, workPlanTaskUrl } from './work-plan'

const props = defineProps<{ item: WorkSummary }>()
const emit = defineEmits<{ busy: [value: boolean] }>()
const plan = ref<ProjectGanttPlan | null>(null)
const selectedPlanId = ref<string | null>(null)
const loading = ref(false)
const error = ref('')
const formError = ref('')
const dialog = ref(false)
const mode = ref<'link' | 'create' | 'unlink'>('link')
const submitted = ref(false)
const taskQuery = ref('')
const form = reactive({ taskId: '', startDate: '', endDate: '', notes: '' })
const snapshot = () => JSON.stringify({ mode: mode.value, ...form })
const baseline = ref('')
const state = ref<PlanSaveState>({ dirty: false, saving: false, blocked: false, error: '' })
const dirty = computed(() => state.value.dirty || (dialog.value && snapshot() !== baseline.value))
const canEdit = computed(() => !!plan.value?.canEdit)
const linked = computed(() =>
  plan.value ? planRows(plan.value.tasks).filter((row) => row.task.sourceWorkId === props.item.id) : [],
)
const candidates = computed(() => (plan.value ? availableWorkPlanTasks(plan.value, props.item) : []))
const filteredCandidates = computed(() => {
  const text = taskQuery.value.trim().toLocaleLowerCase()
  return candidates.value.filter((row) =>
    `${row.task.title} ${row.task.notes}`.toLocaleLowerCase().includes(text),
  )
})
const chosen = computed(() => candidates.value.find((row) => row.task.id === form.taskId))
const heading = computed(
  () => ({ link: '关联已有计划任务', create: '添加到计划', unlink: '解除计划关联' })[mode.value],
)
const parentName = (parentId: string | null) => {
  const parent = plan.value?.tasks.find((task) => task.id === parentId)
  return parent ? planTaskTitle(parent) : '项目计划'
}
const span = (start: string | null, end: string | null) => (start && end ? `${start} — ${end}` : '未排期')
let queue: PlanSaveQueue | null = null
let loadVersion = 0
let disposed = false

async function load() {
  const ticket = ++loadVersion
  const projectId = props.item.projectId
  loading.value = true
  error.value = ''
  try {
    const data = await getProjectGantt(projectId, selectedPlanId.value)
    if (disposed || ticket !== loadVersion) return false
    const validation = validatePlan(data)
    if (validation) throw new Error(validation)
    queue?.dispose()
    plan.value = data
    selectedPlanId.value = data.id
    state.value = { dirty: false, saving: false, blocked: false, error: '' }
    queue = new PlanSaveQueue(
      data,
      (input) => saveProjectGantt(projectId, input),
      (saved) => {
        if (disposed || ticket !== loadVersion) return
        plan.value = saved
        selectedPlanId.value = saved.id
        dialog.value = false
        submitted.value = false
      },
      (next) => {
        if (disposed || ticket !== loadVersion) return
        state.value = next
        emit('busy', next.saving)
      },
    )
    return true
  } catch (cause) {
    if (!disposed && ticket === loadVersion) error.value = errorMessage(cause)
    return false
  } finally {
    if (!disposed && ticket === loadVersion) loading.value = false
  }
}

async function confirmDiscard() {
  if (state.value.saving) return false
  if (!dirty.value) return true
  try {
    await ElMessageBox.confirm('当前计划关联尚未提交，离开会丢弃这些输入。', '关联尚未保存', {
      confirmButtonText: '放弃输入',
      cancelButtonText: '继续填写',
      type: 'warning',
    })
    return true
  } catch {
    return false
  }
}
async function close(done: () => void) {
  if (!(await confirmDiscard())) return
  done()
  if (state.value.dirty) await load()
}
async function reload() {
  if (!(await confirmDiscard())) return
  dialog.value = false
  submitted.value = false
  formError.value = ''
  await load()
}
async function selectPlan(planId: string) {
  if (loading.value || state.value.saving || !(await confirmDiscard())) return
  dialog.value = false
  submitted.value = false
  selectedPlanId.value = planId
  await load()
}
async function open(action: typeof mode.value, taskId = '') {
  if (loading.value || state.value.saving || !(await load()) || !canEdit.value) return
  if (action === 'unlink' && !linked.value.some((row) => row.task.id === taskId)) {
    error.value = '该计划关联已变化，请查看最新关联'
    return
  }
  mode.value = action
  Object.assign(form, { taskId, startDate: '', endDate: '', notes: '' })
  formError.value = ''
  submitted.value = false
  taskQuery.value = ''
  baseline.value = snapshot()
  dialog.value = true
}
async function submit() {
  if (!dialog.value || !plan.value || !queue || !canEdit.value || state.value.saving || state.value.blocked)
    return
  if (!submitted.value) {
    formError.value = ''
    try {
      if (mode.value !== 'create' && !form.taskId) throw new Error('请选择计划任务')
      const action =
        mode.value === 'create'
          ? {
              type: 'create' as const,
              taskId: randomUuid(),
              startDate: form.startDate,
              endDate: form.endDate,
              notes: form.notes,
            }
          : { type: mode.value, taskId: form.taskId }
      queue.update(changeWorkPlan(plan.value, props.item, action))
      submitted.value = true
    } catch (cause) {
      formError.value = errorMessage(cause)
      return
    }
  }
  await queue.flush()
}
const unregister = registerContextLeaveCheck(confirmDiscard)
onBeforeRouteLeave(confirmDiscard)
onBeforeRouteUpdate(async (to, from) => {
  if (
    to.params.id === from.params.id &&
    to.params.itemId === from.params.itemId &&
    to.params.reference === from.params.reference
  )
    return
  return confirmDiscard()
})
function beforeUnload(event: BeforeUnloadEvent) {
  if (dirty.value || state.value.saving) {
    event.preventDefault()
    event.returnValue = ''
  }
}
globalThis.addEventListener('beforeunload', beforeUnload)
onBeforeUnmount(() => {
  disposed = true
  loadVersion++
  queue?.dispose()
  unregister()
  globalThis.removeEventListener('beforeunload', beforeUnload)
})
watch(
  () => [props.item.projectId, props.item.id],
  () => {
    dialog.value = false
    submitted.value = false
    plan.value = null
    selectedPlanId.value = null
    void load()
  },
  { immediate: true },
)
</script>

<template>
  <article class="detail-panel section-panel work-plan-panel" aria-label="关联计划">
    <div class="section-title">
      <div>
        <h2>关联计划</h2>
        <p class="muted">名称、负责人和工作状态来自当前任务；排期与计划进度在计划中维护。</p>
      </div>
      <div v-if="canEdit" class="heading-actions">
        <ElButton :disabled="loading || state.saving" @click="open('link')">关联已有任务</ElButton>
        <ElButton :disabled="loading || state.saving" @click="open('create')">添加到计划</ElButton>
      </div>
    </div>
    <ElFormItem v-if="plan?.plans.length" label="计划表">
      <PlanTableSelect
        :plans="plan.plans"
        :model-value="plan.id"
        :disabled="loading || state.saving"
        aria-label="关联计划表"
        @change="selectPlan"
      />
    </ElFormItem>
    <ElAlert v-if="error" :title="error" type="error" :closable="false" show-icon class="form-alert" />
    <ElButton v-if="error" :loading="loading" @click="reload">刷新关联计划</ElButton>
    <ElSkeleton v-if="loading && !plan" :rows="2" animated />
    <p v-else-if="plan && !linked.length" class="muted">尚未关联计划任务。</p>
    <ul v-else-if="linked.length" class="work-plan-list">
      <li v-for="row in linked" :key="row.task.id" class="work-plan-card">
        <div class="work-plan-card-heading">
          <RouterLink :to="workPlanTaskUrl(item.projectId, row.task, plan?.id)"
            >{{ parentName(row.task.parentId) }} · {{ item.title }}</RouterLink
          >
          <ElTag v-if="row.summary" size="small" effect="plain">汇总任务</ElTag>
          <ElTag v-else-if="row.task.milestone" size="small" effect="plain">里程碑</ElTag>
        </div>
        <div class="work-plan-card-footer">
          <span>计划日期：{{ span(row.startDate, row.endDate) }}</span>
          <span>计划进度：{{ row.progress }}%</span>
          <div class="heading-actions">
            <RouterLink :to="workPlanTaskUrl(item.projectId, row.task, plan?.id)">在计划中查看 ↗</RouterLink>
            <ElButton
              v-if="canEdit"
              link
              :disabled="loading || state.saving"
              @click="open('unlink', row.task.id)"
              >解除关联</ElButton
            >
          </div>
        </div>
        <p v-if="row.task.notes" class="work-plan-notes">{{ row.task.notes }}</p>
        <p
          v-if="row.endDate && item.targetDate && row.endDate !== item.targetDate"
          class="work-plan-date-warning"
        >
          计划完成日期与任务目标日期 {{ item.targetDate }} 不同，请核对交付安排。
        </p>
      </li>
    </ul>
    <p v-if="plan && !canEdit" class="field-help">当前计划只读，仍可查看已关联任务。</p>
    <ElDialog
      v-model="dialog"
      :title="heading"
      width="min(600px, 92vw)"
      append-to-body
      :close-on-click-modal="false"
      :before-close="close"
    >
      <ElAlert
        v-if="formError || state.error"
        :title="formError || state.error"
        type="error"
        :closable="false"
        show-icon
        class="form-alert"
      />
      <template v-if="dialog && mode === 'link'">
        <p class="muted">选择同一范围内尚未关联工作项的计划任务。原有日期、计划进度、备注和依赖会保留。</p>
        <ElFormItem v-if="!submitted" label="计划任务">
          <div class="work-plan-select">
            <ElInput
              v-model="taskQuery"
              aria-label="搜索计划任务"
              placeholder="搜索计划任务名称或备注"
              clearable
            />
            <div class="work-plan-options" role="radiogroup" aria-label="选择计划任务">
              <label
                v-for="row in filteredCandidates"
                :key="row.task.id"
                class="work-plan-option"
                :class="{ selected: form.taskId === row.task.id }"
              >
                <input v-model="form.taskId" type="radio" name="work-plan-task" :value="row.task.id" />
                <span
                  ><strong>{{ row.task.title }}</strong
                  ><small
                    >{{ parentName(row.task.parentId) }} · {{ span(row.startDate, row.endDate) }} ·
                    {{ row.progress }}%</small
                  ></span
                >
              </label>
            </div>
            <p v-if="candidates.length && !filteredCandidates.length" class="field-help">
              没有匹配的计划任务，请调整搜索内容。
            </p>
          </div>
        </ElFormItem>
        <p v-else class="field-help">已选择：{{ chosen?.task.title || '计划任务' }}</p>
        <p v-if="!candidates.length" class="field-help">当前范围没有可关联的独立计划任务，可先添加到计划。</p>
        <p v-if="chosen" class="field-help">关联后，计划中的名称、负责人和工作状态将使用当前工作项的值。</p>
      </template>
      <template v-else-if="mode === 'create'">
        <p class="muted">为当前任务新建一个计划条目。一个工作项可关联多个计划阶段。</p>
        <div class="work-plan-dates">
          <ElFormItem label="计划开始日期"
            ><ElInput
              v-model="form.startDate"
              type="date"
              :disabled="submitted"
              aria-label="计划开始日期"
              min="2000-01-01"
              max="2099-12-31"
          /></ElFormItem>
          <ElFormItem label="计划完成日期"
            ><ElInput
              v-model="form.endDate"
              type="date"
              :disabled="submitted"
              aria-label="计划完成日期"
              min="2000-01-01"
              max="2099-12-31"
          /></ElFormItem>
        </div>
        <p class="field-help">
          两项可同时留空，稍后在计划中排期。{{
            item.targetDate ? `任务目标日期：${item.targetDate}。` : ''
          }}计划进度初始为 0%，不会自动改动业务状态。
        </p>
        <ElFormItem label="计划备注"
          ><ElInput
            v-model="form.notes"
            type="textarea"
            :rows="3"
            maxlength="2000"
            :disabled="submitted"
            aria-label="新建计划备注"
            placeholder="例如：第一阶段开发、第二阶段联调"
        /></ElFormItem>
      </template>
      <p v-else>解除后保留计划任务及其日期、计划进度、备注和依赖；工作项本身也会保留。</p>
      <template #footer>
        <ElButton :disabled="state.saving" @click="close(() => (dialog = false))">取消</ElButton>
        <ElButton v-if="state.error" :disabled="state.saving" @click="reload">重新加载</ElButton>
        <ElButton
          :type="mode === 'unlink' ? 'warning' : 'primary'"
          :loading="state.saving"
          :disabled="state.blocked || (mode === 'link' && !form.taskId)"
          @click="submit"
        >
          {{
            state.error && !state.blocked
              ? '重试保存'
              : mode === 'unlink'
                ? '确认解除'
                : mode === 'create'
                  ? '添加并关联'
                  : '确认关联'
          }}
        </ElButton>
      </template>
    </ElDialog>
  </article>
</template>

<style scoped>
.work-plan-list {
  list-style: none;
  padding: 0;
  display: grid;
  gap: 12px;
}
.work-plan-card {
  padding: 14px 16px;
  border: 1px solid #e4e9f3;
  border-radius: 10px;
}
.work-plan-card-heading,
.work-plan-card-footer {
  display: flex;
  align-items: center;
  flex-wrap: wrap;
  gap: 12px;
}
.work-plan-card-heading a {
  font-weight: 600;
  overflow-wrap: anywhere;
}
.work-plan-card-footer {
  margin-top: 10px;
  font-size: 13px;
  color: #778198;
}
.work-plan-card-footer .heading-actions {
  margin-left: auto;
}
.work-plan-notes {
  margin: 10px 0 0;
  white-space: pre-wrap;
  overflow-wrap: anywhere;
  font-size: 13px;
}
.work-plan-date-warning {
  margin: 10px 0 0;
  font-size: 13px;
  color: var(--el-color-warning-dark-2);
}
.work-plan-select {
  width: 100%;
}
.work-plan-options {
  display: grid;
  gap: 8px;
  margin-top: 10px;
  max-height: 280px;
  overflow-y: auto;
}
.work-plan-option {
  display: flex;
  align-items: flex-start;
  gap: 10px;
  padding: 10px 12px;
  border: 1px solid #e4e9f3;
  border-radius: 8px;
  cursor: pointer;
}
.work-plan-option.selected {
  border-color: #425fd0;
  background: #f5f7ff;
}
.work-plan-option input {
  margin: 5px 0 0;
  accent-color: #425fd0;
}
.work-plan-option span {
  min-width: 0;
  overflow-wrap: anywhere;
}
.work-plan-option strong {
  display: block;
  font-size: 14px;
}
.work-plan-option small {
  display: block;
  margin-top: 4px;
  color: #778198;
  line-height: 1.6;
}
.work-plan-dates {
  display: grid;
  grid-template-columns: 1fr 1fr;
  gap: 16px;
}
@media (max-width: 600px) {
  .work-plan-dates {
    grid-template-columns: 1fr;
    gap: 0;
  }
  .work-plan-card-footer .heading-actions {
    margin-left: 0;
    width: 100%;
  }
}
</style>
