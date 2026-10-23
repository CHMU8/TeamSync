<script setup lang="ts">
import { computed, onBeforeUnmount, ref } from 'vue'
import { onBeforeRouteLeave, onBeforeRouteUpdate } from 'vue-router'
import {
  ElAlert,
  ElButton,
  ElDialog,
  ElForm,
  ElFormItem,
  ElInput,
  ElMessage,
  ElMessageBox,
  ElTag,
} from 'element-plus'
import PlanTableSelect from './PlanTableSelect.vue'
import { ApiError, errorMessage } from '../../shared/http'
import { randomUuid } from '../../shared/uuid'
import { registerContextLeaveCheck } from '../../shared/navigation-guards'
import { activateProjectPlan, createProjectPlan, renameProjectPlan } from './project-gantt-api'
import type { ProjectGanttPlan } from './project-gantt-api'

const props = defineProps<{
  projectId: string
  plan: ProjectGanttPlan
  disabled?: boolean
  prepare: () => Promise<boolean>
}>()
const emit = defineEmits<{
  select: [id: string]
  changed: [plan: ProjectGanttPlan]
  busy: [value: boolean]
}>()
const dialog = ref(false),
  mode = ref<'create' | 'copy' | 'rename'>('create')
const name = ref(''),
  baseline = ref(''),
  error = ref(''),
  saving = ref(false)
const pending = ref<{ id: string; name: string; sourcePlanId?: string; sourceRevision?: number } | null>(null)
const blocked = computed(() => props.disabled || saving.value)
const title = computed(
  () => ({ create: '新建计划表', copy: '复制计划表', rename: '重命名计划表' })[mode.value],
)
const dirty = computed(() => dialog.value && (name.value !== baseline.value || !!pending.value))

function setBusy(value: boolean) {
  saving.value = value
  emit('busy', value)
}
async function open(action: typeof mode.value) {
  if (blocked.value || !props.plan.canEdit || !(await props.prepare())) return
  mode.value = action
  name.value = action === 'create' ? '' : `${props.plan.name}${action === 'copy' ? '（副本）' : ''}`
  baseline.value = name.value
  pending.value = null
  error.value = ''
  dialog.value = true
}
async function submit() {
  if (saving.value || !props.plan.canEdit) return
  const value = name.value.trim()
  if (!value || Array.from(value).length > 200) {
    error.value = '请填写计划表名称，最多 200 字'
    return
  }
  setBusy(true)
  error.value = ''
  try {
    let result: ProjectGanttPlan
    if (mode.value === 'rename') {
      result = await renameProjectPlan(props.projectId, props.plan.id!, value, props.plan.revision)
    } else {
      pending.value ||= {
        id: randomUuid(),
        name: value,
        ...(mode.value === 'copy'
          ? { sourcePlanId: props.plan.id!, sourceRevision: props.plan.revision }
          : {}),
      }
      result = await createProjectPlan(props.projectId, pending.value)
    }
    dialog.value = false
    pending.value = null
    setBusy(false)
    emit('changed', result)
  } catch (cause) {
    error.value = errorMessage(cause)
    if (cause instanceof ApiError && cause.status < 500 && cause.status !== 408) pending.value = null
  } finally {
    setBusy(false)
  }
}
async function activate() {
  if (
    blocked.value ||
    !props.plan.id ||
    !props.plan.canEdit ||
    props.plan.status === 'ACTIVE' ||
    !(await props.prepare())
  )
    return
  const current = props.plan.plans.find((plan) => plan.id === props.plan.activePlanId)
  try {
    await ElMessageBox.confirm(
      current
        ? `“${props.plan.name}”将成为使用中的计划表，“${current.name}”转为未使用。两张计划表的任务、日期和依赖都会保留。`
        : `将“${props.plan.name}”设为使用中的计划表。`,
      '切换使用中的计划表',
      { confirmButtonText: '设为使用中', cancelButtonText: '取消', type: 'warning' },
    )
  } catch {
    return
  }
  setBusy(true)
  try {
    const result = await activateProjectPlan(
      props.projectId,
      props.plan.id,
      props.plan.revision,
      props.plan.activePlanId,
    )
    setBusy(false)
    emit('changed', result)
    ElMessage.success('已切换使用中的计划表')
  } catch (cause) {
    ElMessage.error(errorMessage(cause))
  } finally {
    setBusy(false)
  }
}
async function leave() {
  if (saving.value) return false
  if (!dirty.value) return true
  try {
    await ElMessageBox.confirm('计划表设置尚未完成，是否离开？', '尚未完成', {
      confirmButtonText: '离开',
      cancelButtonText: '继续填写',
      type: 'warning',
    })
    return true
  } catch {
    return false
  }
}
async function close(done: () => void) {
  if (await leave()) done()
}
function beforeUnload(event: BeforeUnloadEvent) {
  if (dirty.value || saving.value) {
    event.preventDefault()
    event.returnValue = ''
  }
}
const unregister = registerContextLeaveCheck(leave)
onBeforeRouteLeave(leave)
onBeforeRouteUpdate(leave)
globalThis.addEventListener('beforeunload', beforeUnload)
onBeforeUnmount(() => {
  unregister()
  globalThis.removeEventListener('beforeunload', beforeUnload)
})
</script>

<template>
  <div class="plan-table-toolbar" aria-label="计划表管理">
    <div class="plan-table-selection">
      <span class="plan-table-label">计划表</span>
      <PlanTableSelect
        v-if="plan.plans.length"
        :plans="plan.plans"
        :model-value="plan.id"
        :disabled="blocked"
        aria-label="选择计划表"
        @change="emit('select', $event)"
      />
      <span v-else class="muted">尚未创建计划表</span>
      <ElTag v-if="plan.id" :type="plan.status === 'ACTIVE' ? 'success' : 'info'">{{
        plan.status === 'ACTIVE' ? '使用中' : '未使用'
      }}</ElTag>
    </div>
    <div v-if="plan.canEdit" class="plan-table-actions">
      <ElButton :disabled="blocked" @click="open('create')">新建计划表</ElButton>
      <ElButton v-if="plan.id" :disabled="blocked" @click="open('copy')">复制计划表</ElButton>
      <ElButton v-if="plan.id" :disabled="blocked" @click="open('rename')">重命名</ElButton>
      <ElButton
        v-if="plan.id && plan.status !== 'ACTIVE'"
        type="primary"
        :disabled="blocked"
        @click="activate"
        >设为使用中</ElButton
      >
    </div>
    <p v-if="plan.status === 'INACTIVE'" class="plan-table-hint">
      正在查看未使用的计划表，可独立编辑；设为使用中后会成为项目默认计划。
    </p>
    <ElDialog
      v-model="dialog"
      :title="title"
      width="480px"
      :before-close="close"
      :close-on-click-modal="false"
    >
      <ElAlert v-if="error" :title="error" type="error" :closable="false" show-icon />
      <ElForm label-position="top" @submit.prevent="submit">
        <ElFormItem label="计划表名称" required>
          <ElInput
            v-model="name"
            aria-label="计划表名称"
            maxlength="200"
            :disabled="saving || !!pending"
            placeholder="例如：一期交付计划、调整方案"
          />
        </ElFormItem>
        <p class="muted" v-if="mode === 'copy'">
          复制当前可见的任务、层级、日期和依赖，保存为未使用的计划表。副本可独立调整。
        </p>
        <p class="muted" v-else-if="mode === 'create'">
          {{
            plan.plans.length
              ? '新计划表以未使用状态保存，准备完成后可设为使用中。'
              : '第一张计划表会自动设为使用中。'
          }}
        </p>
      </ElForm>
      <template #footer>
        <ElButton :disabled="saving" @click="close(() => (dialog = false))">取消</ElButton>
        <ElButton type="primary" :loading="saving" @click="submit">{{
          pending && error ? '重试' : '保存计划表'
        }}</ElButton>
      </template>
    </ElDialog>
  </div>
</template>

<style scoped>
.plan-table-toolbar {
  display: flex;
  flex-wrap: wrap;
  align-items: center;
  gap: 12px 20px;
  padding: 14px 16px;
  margin-bottom: 16px;
  border: 1px solid var(--border, #dfe3eb);
  border-radius: 14px;
  background: var(--surface, #fff);
}
.plan-table-selection {
  display: flex;
  align-items: center;
  flex: 1 1 320px;
  min-width: 0;
  gap: 10px;
}
.plan-table-label {
  flex-shrink: 0;
  font-weight: 600;
}
.plan-table-selection :deep(.plan-table-select) {
  width: 320px;
  min-width: 0;
  max-width: 100%;
}
.plan-table-actions {
  display: flex;
  flex-wrap: wrap;
  gap: 8px;
}
.plan-table-actions :deep(.el-button + .el-button) {
  margin-left: 0;
}
.plan-table-hint {
  flex-basis: 100%;
  margin: 0;
  color: var(--text-muted, #667085);
  font-size: 13px;
}
@media (max-width: 600px) {
  .plan-table-selection {
    flex-basis: 100%;
  }
  .plan-table-selection :deep(.plan-table-select) {
    flex: 1;
    width: auto;
  }
}
</style>
