<script setup lang="ts">
import { useVisibleErrors } from '../../shared/useVisibleErrors'
import { computed, onBeforeUnmount, reactive, ref, watch } from 'vue'
import { ElAlert, ElButton, ElForm, ElFormItem, ElInput, ElOption, ElSelect } from 'element-plus'
import RichTextEditor from '../../shared/RichTextEditor.vue'
import type { AccountOption } from '../accounts/api'
import type { Subsystem } from '../projects/api'
import type { WorkInput, WorkSummary } from './api'
import { workTypeLabel } from './api'
import type { PendingWorkFile } from './pending'

const props = defineProps<{
  initial: WorkInput
  members: AccountOption[]
  subsystems: Subsystem[]
  parents: WorkSummary[]
  busy: boolean
  mode: 'create' | 'edit'
}>()
const emit = defineEmits<{
  submit: [input: WorkInput, files: PendingWorkFile[]]
  scopeChanged: [subsystemId: string | null]
}>()
const form = reactive<WorkInput>({ ...props.initial, collaboratorIds: [...props.initial.collaboratorIds] })
const showExtra = ref(props.mode === 'edit' || Boolean(props.initial.parentId))
const taskBasic = computed(() => form.type === 'TASK' && props.mode === 'create' && !showExtra.value)
const dateText = ref(props.initial.targetDate || '')
const estimateText = ref<string | number>(
  props.initial.estimatedHours == null ? '' : String(props.initial.estimatedHours),
)
const error = ref('')
useVisibleErrors(error)
const pendingFiles = ref<PendingWorkFile[]>([])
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
  pendingFiles.value.push({ id: globalThis.crypto.randomUUID(), file, inline: true, previewUrl: url })
  return url
}
function queueAttachments(event: Event) {
  const input = event.target as HTMLInputElement
  for (const file of input.files || []) {
    if (!canQueue(file)) break
    pendingFiles.value.push({ id: globalThis.crypto.randomUUID(), file, inline: false, previewUrl: null })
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
    Object.assign(form, { ...value, collaboratorIds: [...value.collaboratorIds] })
    showExtra.value = props.mode === 'edit' || Boolean(value.parentId)
    dateText.value = value.targetDate || ''
    estimateText.value = value.estimatedHours == null ? '' : String(value.estimatedHours)
  },
  { deep: true },
)
watch(
  () => form.subsystemId,
  (value) => {
    if (props.mode === 'create') {
      form.parentId = null
      form.ownerId = null
      form.reviewerId = null
      form.collaboratorIds = []
    }
    emit('scopeChanged', value || null)
  },
)
watch(
  () => form.type,
  (value) => {
    if (props.mode === 'create') form.severity = value === 'BUG' ? 'MAJOR' : null
  },
)
function submit() {
  error.value = ''
  if (!form.title.trim()) {
    error.value = '请填写标题'
    return
  }
  if (form.type === 'REQUIREMENT' && !form.acceptanceCriteria.trim()) {
    error.value = '需求须填写验收标准'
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
  const hoursText = String(estimateText.value).trim()
  const hours = hoursText ? Number(hoursText) : null
  if (hours != null && (!Number.isFinite(hours) || hours < 0)) {
    error.value = '估算工时不正确'
    return
  }
  emit(
    'submit',
    {
      ...form,
      subsystemId: form.subsystemId || null,
      ownerId: form.ownerId || null,
      reviewerId: form.reviewerId || null,
      parentId: form.parentId || null,
      targetDate: dateText.value || null,
      estimatedHours: hours,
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
              v-for="type in ['REQUIREMENT', 'TASK', 'BUG'] as const"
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
      <ElFormItem label="标题"><ElInput v-model="form.title" maxlength="200" :disabled="busy" /></ElFormItem
      ><ElFormItem label="描述"
        ><RichTextEditor
          v-model="form.description"
          label="描述"
          :disabled="busy"
          :image-upload="queueImage" /></ElFormItem
      ><ElFormItem v-if="form.type === 'REQUIREMENT'" label="验收标准"
        ><RichTextEditor
          v-model="form.acceptanceCriteria"
          label="验收标准"
          compact
          :disabled="busy"
          :image-upload="queueImage"
      /></ElFormItem>
      <ElButton
        v-if="form.type === 'TASK' && mode === 'create'"
        text
        type="primary"
        class="work-more-toggle"
        @click="showExtra = !showExtra"
        >{{ showExtra ? '收起更多设置' : '展开更多设置（验收人、排期等）' }}</ElButton
      >
      <div v-if="!taskBasic" class="work-form-grid">
        <ElFormItem label="子系统"
          ><ElSelect v-model="form.subsystemId" :disabled="busy || mode === 'edit'"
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
      <div class="work-form-grid">
        <ElFormItem label="主负责人"
          ><ElSelect v-model="form.ownerId" filterable clearable :disabled="busy" placeholder="搜索姓名或账号"
            ><ElOption
              v-for="member in members"
              :key="member.id"
              :value="member.id"
              :label="`${member.displayName} (${member.username})`" /></ElSelect></ElFormItem
        ><ElFormItem v-if="!taskBasic" :label="form.type === 'BUG' ? '回归验证人' : '验收人'"
          ><ElSelect
            v-model="form.reviewerId"
            filterable
            clearable
            :disabled="busy"
            placeholder="搜索姓名或账号"
            ><ElOption
              v-for="member in members"
              :key="member.id"
              :value="member.id"
              :label="`${member.displayName} (${member.username})`" /></ElSelect
        ></ElFormItem>
      </div>
      <ElFormItem v-if="!taskBasic" label="协作者"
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
      <div v-if="!taskBasic" class="work-form-grid">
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
      <ElFormItem v-if="!taskBasic" label="目标版本"
        ><ElInput
          v-model="form.targetVersion"
          maxlength="64"
          placeholder="例如：v2.1，可暂不填写"
          :disabled="busy"
      /></ElFormItem>
      <template v-if="form.type === 'BUG'"
        ><div class="work-form-grid">
          <ElFormItem label="严重程度"
            ><ElSelect v-model="form.severity" :disabled="busy"
              ><ElOption value="BLOCKER" label="阻断" /><ElOption value="CRITICAL" label="严重" /><ElOption
                value="MAJOR"
                label="主要" /><ElOption value="MINOR" label="轻微" /></ElSelect></ElFormItem
          ><ElFormItem label="发现版本"
            ><ElInput
              v-model="form.detectedVersion"
              maxlength="64"
              placeholder="未知可填“未知”"
              :disabled="busy"
          /></ElFormItem>
        </div>
        <ElFormItem label="发现环境"
          ><ElInput
            v-model="form.environment"
            maxlength="200"
            placeholder="未知可填“未知”"
            :disabled="busy" /></ElFormItem
        ><ElFormItem label="复现步骤"
          ><RichTextEditor
            v-model="form.stepsToReproduce"
            label="复现步骤"
            compact
            :disabled="busy"
            :image-upload="queueImage"
        /></ElFormItem>
        <ElFormItem label="预期结果"
          ><RichTextEditor
            v-model="form.expectedResult"
            label="预期结果"
            compact
            :disabled="busy"
            :image-upload="queueImage"
        /></ElFormItem>
        <ElFormItem label="实际结果"
          ><RichTextEditor
            v-model="form.actualResult"
            label="实际结果"
            compact
            :disabled="busy"
            :image-upload="queueImage"
        /></ElFormItem>
        ><ElFormItem label="发生频率"
          ><ElInput
            v-model="form.frequency"
            maxlength="24"
            placeholder="例如：每次、偶发、未知"
            :disabled="busy" /></ElFormItem
      ></template>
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
    </ElForm>
  </div>
</template>
