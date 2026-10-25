<script setup lang="ts">
import { randomUuid } from '../../shared/uuid'
import { useVisibleErrors } from '../../shared/useVisibleErrors'
import { computed, onBeforeUnmount, onMounted, reactive, ref, watch } from 'vue'
import {
  ElAlert,
  ElButton,
  ElForm,
  ElFormItem,
  ElInput,
  ElMessageBox,
  ElOption,
  ElSelect,
} from 'element-plus'
import RichTextEditor from '../../shared/RichTextEditor.vue'
import type { AccountOption } from '../accounts/api'
import type { ProjectMember, Subsystem } from '../projects/api'
import { releaseOptions } from '../releases/api'
import type { ReleaseOption } from '../releases/api'
import { errorMessage } from '../../shared/http'
import type { WorkInput, WorkSummary, WorkType } from './api'
import { workStatusLabel, workTypeLabel } from './api'
import type { PendingWorkFile } from './pending'
import { canAssignMember, canAssignWork, workStatuses } from './workflow'
import { flushPendingInputs } from '../../shared/navigation-guards'

const props = defineProps<{
  initial: WorkInput
  projectId?: string
  members: AccountOption[]
  subsystems: Subsystem[]
  parents: WorkSummary[]
  projectMembers: ProjectMember[]
  roles?: string[]
  allowedTypes: WorkType[]
  busy: boolean
  mode: 'create' | 'edit'
  currentUserId?: string
  bugReporterId?: string
  fixedSubsystemId?: string | null
}>()
const emit = defineEmits<{
  submit: [input: WorkInput, files: PendingWorkFile[]]
  scopeChanged: [subsystemId: string | null]
  cancel: []
}>()
const form = reactive({
  fixSummary: '',
  fixVersion: '',
  verificationNote: '',
  ...props.initial,
  collaboratorIds: [...props.initial.collaboratorIds],
})
const historicalFix = computed(
  () => form.type === 'BUG' && ['VERIFYING', 'READY_TO_DEPLOY', 'CLOSED'].includes(form.status || ''),
)
const historicalVerification = computed(
  () => form.type === 'BUG' && ['READY_TO_DEPLOY', 'CLOSED'].includes(form.status || ''),
)
if (props.mode === 'create' && form.type === 'BUG' && !form.reviewerId)
  form.reviewerId = props.currentUserId || null
const hasExtraValues = (value: WorkInput) =>
  Boolean(
    value.parentId ||
    value.targetVersion ||
    value.collaboratorIds.length ||
    value.detectedVersion ||
    value.frequency ||
    (props.fixedSubsystemId === undefined && value.subsystemId),
  )
const showExtra = ref(props.mode === 'edit' || hasExtraValues(props.initial))
const compactExtras = computed(
  () => !showExtra.value && (form.type === 'BUG' || (form.type === 'TASK' && props.mode === 'create')),
)
const taskBasic = computed(() => form.type === 'TASK' && props.mode === 'create' && !showExtra.value)
const canAssign = computed(() =>
  canAssignWork(
    form.type,
    props.roles ?? props.projectMembers.find((member) => member.id === props.currentUserId)?.roles ?? [],
  ),
)
const peopleFor = (purpose: 'owner' | 'reviewer') =>
  props.members.filter((person) => {
    const member = props.projectMembers.find((entry) => entry.id === person.id)
    const reporter = props.mode === 'create' ? props.currentUserId : props.bugReporterId
    return (
      member &&
      member.enabled &&
      (canAssignMember(form.type, purpose, member) ||
        (form.type === 'BUG' && purpose === 'reviewer' && person.id === reporter))
    )
  })
const ownerOptions = computed(() => peopleFor('owner'))
const reviewerOptions = computed(() => peopleFor('reviewer'))
const dateText = ref(props.initial.targetDate || '')
const estimateText = ref<string | number>(
  props.initial.estimatedHours == null ? '' : String(props.initial.estimatedHours),
)
const error = ref('')
const versionError = ref(''),
  versionChoices = ref<ReleaseOption[]>([])
useVisibleErrors(error, versionError)
let versionRequestId = 0
async function loadVersionChoices() {
  const pid = props.projectId,
    current = ++versionRequestId
  versionChoices.value = []
  versionError.value = ''
  if (!pid) return
  try {
    const choices = await releaseOptions(pid)
    if (current === versionRequestId && pid === props.projectId) versionChoices.value = choices
  } catch (cause) {
    if (current === versionRequestId) versionError.value = errorMessage(cause)
  }
}
watch(() => props.projectId, loadVersionChoices, { immediate: true })
const pendingFiles = ref<PendingWorkFile[]>([])
const snapshot = () =>
  JSON.stringify({
    ...form,
    description: form.description.trim(),
    acceptanceCriteria: form.acceptanceCriteria.trim(),
    targetDate: dateText.value,
    estimatedHours: estimateText.value,
    files: pendingFiles.value.map((entry) => entry.id),
  })
const savedSnapshot = ref(snapshot())
const dirty = computed(() => snapshot() !== savedSnapshot.value)
function markSaved() {
  savedSnapshot.value = snapshot()
}
async function confirmDiscard() {
  flushPendingInputs()
  if (!dirty.value) return true
  try {
    await ElMessageBox.confirm('已填写的内容和待上传附件尚未保存，离开后会丢失。', '放弃本次编辑？', {
      confirmButtonText: '放弃编辑',
      cancelButtonText: '继续编辑',
      type: 'warning',
    })
    markSaved()
    return true
  } catch {
    return false
  }
}
function beforeUnload(event: BeforeUnloadEvent) {
  flushPendingInputs()
  if (!dirty.value) return
  event.preventDefault()
  event.returnValue = ''
}
onMounted(() => globalThis.addEventListener('beforeunload', beforeUnload))
onBeforeUnmount(() => globalThis.removeEventListener('beforeunload', beforeUnload))
defineExpose({ confirmDiscard, markSaved })
const fileInput = ref<HTMLInputElement | null>(null)
function clearPending() {
  for (const entry of pendingFiles.value) if (entry.previewUrl) URL.revokeObjectURL(entry.previewUrl)
  pendingFiles.value = []
}
function canQueue(file: File): boolean {
  if (!file.size || file.size > 20 * 1024 * 1024) {
    error.value = '单个附件必须小于 20 MiB'
    return false
  }
  if (
    pendingFiles.value.length >= 8 ||
    pendingFiles.value.reduce((size, entry) => size + entry.file.size, file.size) > 20 * 1024 * 1024
  ) {
    error.value = '一次最多选择 8 个文件，合计不能超过 20 MiB'
    return false
  }
  return true
}
async function queueImage(file: File): Promise<string> {
  if (!canQueue(file)) throw new Error(error.value)
  const url = URL.createObjectURL(file)
  pendingFiles.value.push({ id: randomUuid(), file, inline: true, previewUrl: url })
  return url
}
function queueAttachments(event: Event) {
  const input = event.target as HTMLInputElement
  for (const file of input.files || []) {
    if (!canQueue(file)) break
    pendingFiles.value.push({ id: randomUuid(), file, inline: false, previewUrl: null })
  }
  input.value = ''
}
function removeAttachment(id: string) {
  pendingFiles.value = pendingFiles.value.filter((entry) => entry.id !== id)
}
onBeforeUnmount(clearPending)
watch(
  () => props.initial,
  (value) => {
    clearPending()
    Object.assign(form, {
      fixSummary: '',
      fixVersion: '',
      verificationNote: '',
      ...value,
      collaboratorIds: [...value.collaboratorIds],
    })
    if (props.mode === 'create' && form.type === 'BUG' && !form.reviewerId)
      form.reviewerId = props.currentUserId || null
    showExtra.value = props.mode === 'edit' || hasExtraValues(value)
    dateText.value = value.targetDate || ''
    estimateText.value = value.estimatedHours == null ? '' : String(value.estimatedHours)
    markSaved()
  },
  { deep: true },
)
function changeScope(value: string | null) {
  form.subsystemId = props.fixedSubsystemId === undefined ? value || null : props.fixedSubsystemId
  form.parentId = null
  form.ownerId = null
  form.reviewerId = form.type === 'BUG' ? props.currentUserId || null : null
  form.collaboratorIds = []
  emit('scopeChanged', form.subsystemId)
}
watch(
  () => form.type,
  (value) => {
    if (props.mode === 'create') {
      form.severity = value === 'BUG' ? 'MAJOR' : null
      form.status = value === 'BUG' ? 'NEW' : undefined
      if (!ownerOptions.value.some((member) => member.id === form.ownerId)) form.ownerId = null
      if (value === 'BUG') form.reviewerId = props.currentUserId || null
      else if (!reviewerOptions.value.some((member) => member.id === form.reviewerId)) form.reviewerId = null
    }
  },
)
function submit() {
  if (props.busy) return
  error.value = ''
  if (!form.title.trim()) {
    error.value = '请填写标题'
    return
  }
  if (form.type !== 'BUG' && !form.description.trim()) {
    error.value = '请填写工作项说明，让负责人了解要完成的内容'
    return
  }
  if (form.type === 'BUG' && !workStatuses('BUG').includes(form.status || 'NEW')) {
    error.value = '请选择有效的 BUG 状态'
    return
  }
  if (
    form.type === 'BUG' &&
    (!form.environment.trim() ||
      !form.stepsToReproduce.trim() ||
      !form.expectedResult.trim() ||
      !form.actualResult.trim())
  ) {
    error.value = 'BUG 须填写环境、复现步骤、预期和实际结果；未知请明确写“未知”'
    return
  }
  if (
    props.mode === 'create' &&
    historicalFix.value &&
    (!form.fixSummary.trim() || !form.fixVersion.trim())
  ) {
    error.value = '历史阶段需要真实修复说明和可核验的修复版本'
    return
  }
  if (props.mode === 'create' && historicalVerification.value && !form.verificationNote.trim()) {
    error.value = '待部署或已关闭 BUG 必须填写真实回归记录'
    return
  }
  const hoursText = form.type === 'BUG' ? '' : String(estimateText.value).trim()
  const hours = hoursText ? Number(hoursText) : null
  if (
    hours != null &&
    (!Number.isFinite(hours) || hours < 0 || hours > 999999.99 || !/^\d+(\.\d{1,2})?$/.test(hoursText))
  ) {
    error.value = '估算工时应为 0 至 999999.99，最多保留两位小数'
    return
  }
  emit(
    'submit',
    {
      ...form,
      subsystemId: props.fixedSubsystemId === undefined ? form.subsystemId || null : props.fixedSubsystemId,
      ownerId: form.ownerId || null,
      reviewerId: form.reviewerId || null,
      parentId: form.parentId || null,
      description: form.type === 'BUG' && props.mode === 'create' ? '' : form.description,
      targetDate:
        form.type === 'BUG' ? (props.mode === 'edit' ? form.targetDate : null) : dateText.value || null,
      estimatedHours: form.type === 'BUG' ? (props.mode === 'edit' ? form.estimatedHours : null) : hours,
      collaboratorIds: [...form.collaboratorIds],
    },
    [...pendingFiles.value],
  )
}
</script>
<template>
  <div>
    <ElForm label-position="top" @submit.prevent="submit"
      ><div class="work-form-grid">
        <ElFormItem label="类型"
          ><ElSelect v-model="form.type" :disabled="busy || mode === 'edit'"
            ><ElOption
              v-for="type in mode === 'edit' ? [form.type] : allowedTypes"
              :key="type"
              :value="type"
              :label="workTypeLabel(type)" /></ElSelect></ElFormItem
        ><ElFormItem label="优先级"
          ><ElSelect v-model="form.priority" :disabled="busy"
            ><ElOption
              v-for="priority in [0, 1, 2, 3]"
              :key="priority"
              :value="priority"
              :label="`P${priority}`" /></ElSelect
        ></ElFormItem>
      </div>
      <ElFormItem label="标题" required
        ><ElInput
          v-model="form.title"
          maxlength="200"
          :disabled="busy"
          placeholder="例如：完成预约页面的提交与校验"
      /></ElFormItem>
      <template v-if="form.type === 'BUG'">
        <ElFormItem label="复现步骤" required>
          <RichTextEditor
            v-model="form.stepsToReproduce"
            label="复现步骤"
            compact
            :disabled="busy"
            :image-upload="queueImage"
          />
        </ElFormItem>
        <ElFormItem label="预期结果" required>
          <RichTextEditor
            v-model="form.expectedResult"
            label="预期结果"
            compact
            :disabled="busy"
            :image-upload="queueImage"
          />
        </ElFormItem>
        <ElFormItem label="实际结果" required>
          <RichTextEditor
            v-model="form.actualResult"
            label="实际结果"
            compact
            :disabled="busy"
            :image-upload="queueImage"
          />
        </ElFormItem>
        <ElFormItem label="状态" required>
          <ElSelect v-model="form.status" :disabled="busy || mode === 'edit'" aria-label="BUG 状态">
            <ElOption
              v-for="status in workStatuses('BUG')"
              :key="status"
              :value="status"
              :label="workStatusLabel(status)"
            />
          </ElSelect>
          <p v-if="mode === 'edit'" class="field-help">可在详情页通过状态操作进行流转。</p>
        </ElFormItem>
      </template>
      <ElFormItem v-if="form.type !== 'BUG'" label="描述" required
        ><RichTextEditor v-model="form.description" label="描述" :disabled="busy" :image-upload="queueImage"
      /></ElFormItem>
      <div v-if="form.type === 'BUG'" class="work-form-grid">
        <ElFormItem label="发现环境" required
          ><ElInput
            v-model="form.environment"
            maxlength="200"
            placeholder="例如：浏览器、系统和环境；未知可填“未知”"
            :disabled="busy"
        /></ElFormItem>
        <ElFormItem label="严重程度" required
          ><ElSelect v-model="form.severity" :disabled="busy"
            ><ElOption value="BLOCKER" label="阻断" /><ElOption value="CRITICAL" label="严重" /><ElOption
              value="MAJOR"
              label="主要" /><ElOption value="MINOR" label="轻微" /></ElSelect
        ></ElFormItem>
      </div>
      <template v-if="mode === 'create' && historicalFix">
        <ElAlert
          title="正在录入历史阶段，请填写已有的真实证据；不会替你执行修复、测试或部署。"
          type="info"
          :closable="false"
        />
        <ElFormItem label="历史修复说明" required
          ><ElInput v-model="form.fixSummary" type="textarea" :rows="3" maxlength="10000" :disabled="busy"
        /></ElFormItem>
        <ElFormItem label="历史修复版本" required
          ><ElInput
            v-model="form.fixVersion"
            maxlength="64"
            :disabled="busy"
            placeholder="可核验的构建或版本"
        /></ElFormItem>
        <ElFormItem v-if="historicalVerification" label="历史测试回归记录" required
          ><ElInput
            v-model="form.verificationNote"
            type="textarea"
            :rows="3"
            maxlength="10000"
            :disabled="busy"
        /></ElFormItem>
      </template>
      <div class="work-form-grid">
        <ElFormItem label="主负责人"
          ><ElSelect
            v-model="form.ownerId"
            filterable
            clearable
            :disabled="busy || !canAssign"
            placeholder="搜索姓名或账号"
            ><ElOption
              v-for="member in ownerOptions"
              :key="member.id"
              :value="member.id"
              :label="`${member.displayName} (${member.username})`" /></ElSelect></ElFormItem
        ><ElFormItem v-if="!taskBasic" :label="form.type === 'BUG' ? '回归验证人' : '验收人'"
          ><ElSelect
            v-model="form.reviewerId"
            filterable
            clearable
            :disabled="busy || !canAssign"
            placeholder="搜索姓名或账号"
            ><ElOption
              v-for="member in reviewerOptions"
              :key="member.id"
              :value="member.id"
              :label="`${member.displayName} (${member.username})`" /></ElSelect
        ></ElFormItem>
      </div>
      <p v-if="form.type !== 'BUG' || canAssign" class="field-help">
        {{
          form.type === 'TASK'
            ? '未指定验收人时，由项目经理验收。'
            : form.type === 'BUG'
              ? '回归验证人默认本人，也可指定测试或经理；修复负责人为研发或经理。'
              : '需求由产品或项目经理负责、评审和验收。'
        }}
      </p>
      <p v-if="!canAssign && form.type === 'BUG'" class="field-help" role="status">
        当前角色可报告 BUG，修复负责人和回归验证人的调整由研发、测试或项目经理处理；新建时默认由你回归验证。
      </p>
      <ElButton
        v-if="form.type === 'BUG' || (form.type === 'TASK' && mode === 'create')"
        text
        type="primary"
        class="work-more-toggle"
        :aria-expanded="showExtra"
        @click="showExtra = !showExtra"
      >
        {{
          showExtra
            ? '收起更多设置'
            : form.type === 'BUG'
              ? '更多设置（归属、协作者、版本与频率）'
              : '展开更多设置（验收人、排期等）'
        }}
      </ElButton>
      <div v-if="!compactExtras" class="work-form-grid">
        <ElFormItem label="子系统"
          ><ElSelect
            v-model="form.subsystemId"
            placeholder="项目公共区"
            :disabled="busy || mode === 'edit' || fixedSubsystemId !== undefined"
            @change="changeScope"
            ><ElOption value="" label="项目公共区" /><ElOption
              v-for="sub in subsystems"
              :key="sub.id"
              :value="sub.id"
              :label="sub.name" /></ElSelect></ElFormItem
        ><ElFormItem label="父需求或任务"
          ><ElSelect
            v-model="form.parentId"
            clearable
            :disabled="busy || mode === 'edit'"
            placeholder="不关联"
            ><ElOption
              v-for="parent in parents.filter((item) => item.subsystemId === (form.subsystemId || null))"
              :key="parent.id"
              :value="parent.id"
              :label="`${parent.itemKey} · ${parent.title}`" /></ElSelect
        ></ElFormItem>
      </div>
      <ElFormItem v-if="!compactExtras" label="协作者"
        ><ElSelect
          v-model="form.collaboratorIds"
          multiple
          filterable
          clearable
          :disabled="busy"
          placeholder="按需选择"
          ><ElOption
            v-for="member in members"
            :key="member.id"
            :value="member.id"
            :label="`${member.displayName} (${member.username})`" /></ElSelect
      ></ElFormItem>
      <div v-if="!compactExtras && form.type !== 'BUG'" class="work-form-grid">
        <ElFormItem label="目标日期"
          ><input v-model="dateText" type="date" class="plain-input" :disabled="busy" /></ElFormItem
        ><ElFormItem label="估算工时"
          ><input
            v-model="estimateText"
            type="number"
            min="0"
            step="0.5"
            class="plain-input"
            placeholder="可选"
            :disabled="busy"
        /></ElFormItem>
      </div>
      <ElFormItem v-if="!compactExtras" label="目标交付版本">
        <ElSelect
          v-model="form.targetVersion"
          filterable
          allow-create
          clearable
          :disabled="busy"
          placeholder="选择项目版本，也可输入版本号"
        >
          <ElOption
            v-for="release in versionChoices"
            :key="release.id"
            :value="release.versionLabel"
            :label="`${release.versionLabel} · ${release.title}`"
            :disabled="release.status === 'RELEASED'"
          />
        </ElSelect>
        <p v-if="versionError" class="field-help">
          {{ versionError }} <ElButton text type="primary" @click="loadVersionChoices">重试</ElButton>
        </p>
      </ElFormItem>

      <div v-if="form.type === 'BUG' && !compactExtras" class="work-form-grid">
        <ElFormItem label="发现版本"
          ><ElInput
            v-model="form.detectedVersion"
            maxlength="64"
            placeholder="未知可填“未知”"
            :disabled="busy"
        /></ElFormItem>
        <ElFormItem label="发生频率"
          ><ElInput
            v-model="form.frequency"
            maxlength="24"
            placeholder="例如：每次、偶发、未知"
            :disabled="busy"
        /></ElFormItem>
      </div>
      <div class="rich-attachments">
        <input
          ref="fileInput"
          class="visually-hidden"
          type="file"
          multiple
          accept="image/png,image/jpeg,image/webp,application/pdf,video/mp4,.txt,.log"
          @change="queueAttachments"
        />
        <ElButton :disabled="busy" @click="fileInput?.click()">添加附件</ElButton>
        <p class="field-help">可添加图片、PDF、MP4 或 UTF-8 日志；一次最多 8 个文件、合计 20 MiB。</p>
        <div v-if="pendingFiles.some((entry) => !entry.inline)" class="attachment-list">
          <div
            v-for="entry in pendingFiles.filter((item) => !item.inline)"
            :key="entry.id"
            class="attachment-link"
          >
            <span>{{ entry.file.name }}</span>
            <ElButton text type="danger" :disabled="busy" @click="removeAttachment(entry.id)">移除</ElButton>
          </div>
        </div>
      </div>
      <ElAlert
        v-if="error"
        :title="error"
        type="error"
        :closable="false"
        show-icon
        class="work-submit-error"
      />
      <ElButton type="primary" native-type="submit" :loading="busy">{{
        mode === 'create' ? '创建工作项' : '保存修改'
      }}</ElButton>
      <ElButton :disabled="busy" @click="emit('cancel')">取消</ElButton>
    </ElForm>
  </div>
</template>
