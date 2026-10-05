<script setup lang="ts">
import { computed, onBeforeUnmount, onMounted, reactive, ref, watch } from 'vue'
import {
  ElAlert,
  ElButton,
  ElDialog,
  ElForm,
  ElFormItem,
  ElMessage,
  ElMessageBox,
  ElOption,
  ElSelect,
} from 'element-plus'
import { errorMessage } from '../../shared/http'
import { registerContextLeaveCheck } from '../../shared/navigation-guards'
import { useVisibleErrors } from '../../shared/useVisibleErrors'
import type { ProjectMember } from '../projects/api'
import { releaseOptions } from '../releases/api'
import type { ReleaseOption } from '../releases/api'
import { eligibleWorkMembers, previewWorkBatch, updateWorkBatch } from './api'
import type { WorkBatchInput, WorkBatchResult, WorkSummary } from './api'
import { canAssignMember } from './workflow'

const props = defineProps<{ projectId: string; items: WorkSummary[]; members: ProjectMember[] }>()
const emit = defineEmits<{ close: []; saved: []; busy: [value: boolean] }>()
const targetProject = props.projectId
const selection = props.items.map((item) => ({ ...item }))
const form = reactive({
  owner: false,
  ownerId: '',
  date: false,
  dateMode: 'set',
  targetDate: '',
  version: false,
  targetVersion: '',
})
const loading = ref(true),
  previewing = ref(false),
  saving = ref(false),
  error = ref('')
const owners = ref<ProjectMember[]>([]),
  releases = ref<ReleaseOption[]>([])
const preview = ref<WorkBatchResult | null>(null)
const prepared = ref<WorkBatchInput | null>(null)
const busy = computed(() => previewing.value || saving.value)
const dirty = computed(() => form.owner || form.date || form.version)
useVisibleErrors(error)
let generation = 0,
  disposed = false
const ownerName = (id: string | null) =>
  props.members.find((member) => member.id === id)?.displayName || (id ? '原负责人' : '未指派')
watch(busy, (value) => emit('busy', value), { immediate: true })
watch(form, () => {
  generation++
  preview.value = null
  prepared.value = null
  error.value = ''
})
async function confirmDiscard() {
  if (busy.value) return false
  if (!dirty.value) return true
  try {
    await ElMessageBox.confirm('批量修改尚未提交，是否放弃本次输入？', '修改尚未提交', {
      confirmButtonText: '放弃修改',
      cancelButtonText: '继续编辑',
      type: 'warning',
    })
    return true
  } catch {
    return false
  }
}
async function close(done?: () => void) {
  if (await confirmDiscard()) {
    done?.()
    emit('close')
  }
}
const unregister = registerContextLeaveCheck(confirmDiscard)
function beforeUnload(event: BeforeUnloadEvent) {
  if (dirty.value || busy.value) {
    event.preventDefault()
    event.returnValue = ''
  }
}
globalThis.addEventListener('beforeunload', beforeUnload)
onBeforeUnmount(() => {
  disposed = true
  generation++
  unregister()
  globalThis.removeEventListener('beforeunload', beforeUnload)
  emit('busy', false)
})
onMounted(async () => {
  try {
    const scopes = [...new Set(selection.map((item) => item.subsystemId))]
    const [membersByScope, versions] = await Promise.all([
      Promise.all(scopes.map((scope) => eligibleWorkMembers(targetProject, scope))),
      releaseOptions(targetProject),
    ])
    if (disposed) return
    owners.value = props.members.filter(
      (member) =>
        membersByScope.every((list) => list.some((person) => person.id === member.id)) &&
        selection.every((item) => canAssignMember(item.type, 'owner', member)),
    )
    releases.value = versions
  } catch (cause) {
    if (!disposed) error.value = errorMessage(cause)
  } finally {
    if (!disposed) loading.value = false
  }
})
function input(): WorkBatchInput | null {
  const changes: WorkBatchInput['changes'] = {}
  if (form.owner) {
    if (!form.ownerId) {
      error.value = '请选择负责人，或明确选择清空负责人'
      return null
    }
    changes.ownerId = form.ownerId === '__clear__' ? null : form.ownerId
  }
  if (form.date) {
    if (form.dateMode === 'set' && !form.targetDate) {
      error.value = '请选择目标日期'
      return null
    }
    changes.targetDate = form.dateMode === 'clear' ? null : form.targetDate
  }
  if (form.version) {
    if (!form.targetVersion.trim()) {
      error.value = '请选择目标版本，或明确选择清空目标版本'
      return null
    }
    changes.targetVersion = form.targetVersion === '__clear__' ? null : form.targetVersion.trim()
  }
  if (!Object.keys(changes).length) {
    error.value = '请勾选至少一个需要修改的字段'
    return null
  }
  return { items: selection.map(({ id, revision }) => ({ id, revision })), changes }
}
async function check() {
  if (busy.value || loading.value) return
  const payload = input()
  if (!payload) return
  previewing.value = true
  error.value = ''
  preview.value = null
  prepared.value = null
  const version = ++generation
  try {
    const result = await previewWorkBatch(targetProject, payload)
    if (disposed || version !== generation) return
    preview.value = result
    prepared.value = payload
  } catch (cause) {
    if (!disposed && version === generation) error.value = errorMessage(cause)
  } finally {
    if (!disposed) previewing.value = false
  }
}
async function save() {
  if (busy.value || !prepared.value || !preview.value?.updated) return
  saving.value = true
  error.value = ''
  try {
    const result = await updateWorkBatch(targetProject, prepared.value)
    if (disposed) return
    ElMessage.success(`已更新 ${result.updated} 个工作项`)
    Object.assign(form, { owner: false, date: false, version: false })
    emit('saved')
  } catch (cause) {
    if (!disposed) {
      error.value = errorMessage(cause)
      preview.value = null
      prepared.value = null
    }
  } finally {
    if (!disposed) saving.value = false
  }
}
defineExpose({ confirmDiscard })
</script>

<template>
  <ElDialog
    :model-value="true"
    title="批量修改工作项"
    width="min(820px, 95vw)"
    :before-close="close"
    :close-on-click-modal="false"
    :close-on-press-escape="!busy"
    :show-close="!busy"
  >
    <p class="muted">
      已选择 {{ selection.length }} 个工作项。勾选需要修改的字段，预览后再提交；未勾选的字段保持原值。
    </p>
    <ElAlert v-if="error" :title="error" type="error" :closable="false" show-icon class="form-alert" />
    <ElForm label-position="top" :disabled="busy || loading">
      <div class="batch-field">
        <label><input v-model="form.owner" type="checkbox" :disabled="busy || loading" />修改负责人</label>
        <ElFormItem v-if="form.owner" label="统一负责人">
          <ElSelect
            v-model="form.ownerId"
            filterable
            aria-label="批量负责人"
            placeholder="选择所选工作项共同可用的负责人"
          >
            <ElOption value="__clear__" label="清空负责人" />
            <ElOption
              v-for="member in owners"
              :key="member.id"
              :value="member.id"
              :label="`${member.displayName} (${member.username})`"
            />
          </ElSelect>
        </ElFormItem>
      </div>
      <div class="batch-field">
        <label><input v-model="form.date" type="checkbox" :disabled="busy || loading" />修改目标日期</label>
        <div v-if="form.date" class="batch-date">
          <ElSelect v-model="form.dateMode" aria-label="批量日期操作"
            ><ElOption value="set" label="设置日期" /><ElOption value="clear" label="清空日期"
          /></ElSelect>
          <input
            v-if="form.dateMode === 'set'"
            v-model="form.targetDate"
            type="date"
            class="plain-input"
            aria-label="批量目标日期"
            :disabled="busy || loading"
          />
        </div>
      </div>
      <div class="batch-field">
        <label
          ><input v-model="form.version" type="checkbox" :disabled="busy || loading" />修改目标版本</label
        >
        <ElFormItem v-if="form.version" label="统一目标版本">
          <ElSelect
            v-model="form.targetVersion"
            filterable
            allow-create
            default-first-option
            aria-label="批量目标版本"
            placeholder="选择或输入目标版本"
          >
            <ElOption value="__clear__" label="清空目标版本" />
            <ElOption
              v-for="release in releases"
              :key="release.id"
              :value="release.versionLabel"
              :label="`${release.versionLabel} · ${release.title}${release.status === 'RELEASED' ? '（已发布）' : ''}`"
              :disabled="release.status === 'RELEASED'"
            />
          </ElSelect>
        </ElFormItem>
      </div>
    </ElForm>
    <div v-if="preview" class="batch-preview" aria-live="polite">
      <h3>变更预览 · {{ preview.updated }} 个工作项有改动</h3>
      <p class="muted">提交时会再次检查权限和版本；任何一项不通过，整批都不会保存。</p>
      <div class="table-scroll">
        <table class="data-table">
          <thead>
            <tr>
              <th>工作项</th>
              <th v-if="form.owner">负责人</th>
              <th v-if="form.date">目标日期</th>
              <th v-if="form.version">目标版本</th>
            </tr>
          </thead>
          <tbody>
            <tr v-for="item in preview.items" :key="item.id">
              <td>
                <strong>{{ item.itemKey }}</strong> {{ item.title
                }}<small v-if="!item.changed">（无变化）</small>
              </td>
              <td v-if="form.owner">
                {{ ownerName(item.before.ownerId) }} → {{ ownerName(item.after.ownerId) }}
              </td>
              <td v-if="form.date">
                {{ item.before.targetDate || '未设置' }} → {{ item.after.targetDate || '未设置' }}
              </td>
              <td v-if="form.version">
                {{ item.before.targetVersion || '未设置' }} → {{ item.after.targetVersion || '未设置' }}
              </td>
            </tr>
          </tbody>
        </table>
      </div>
    </div>
    <div v-else class="batch-selected">
      <span v-for="item in selection" :key="item.id">{{ item.itemKey }} · {{ item.title }}</span>
    </div>
    <template #footer>
      <ElButton :disabled="busy" @click="close()">取消</ElButton>
      <ElButton :loading="previewing" :disabled="busy || loading" @click="check">预览变更</ElButton>
      <ElButton type="primary" :loading="saving" :disabled="busy || !preview?.updated" @click="save"
        >确认修改 {{ preview?.updated || selection.length }} 项</ElButton
      >
    </template>
  </ElDialog>
</template>

<style scoped>
.batch-field {
  margin: 16px 0;
  padding: 14px;
  background: #f8fafc;
  border-radius: 10px;
}
.batch-field > label {
  display: flex;
  align-items: center;
  gap: 8px;
  font-weight: 600;
  cursor: pointer;
}
.batch-field > label input {
  width: 17px;
  height: 17px;
  accent-color: #3977e3;
}
.batch-field .el-form-item {
  margin: 14px 0 0;
}
.batch-date {
  display: flex;
  gap: 12px;
  margin-top: 12px;
}
.batch-date .el-select {
  width: 160px;
  flex-shrink: 0;
}
.batch-date > input {
  min-width: 0;
  flex: 1;
}
.batch-selected {
  display: flex;
  flex-wrap: wrap;
  gap: 8px;
  max-height: 160px;
  overflow: auto;
}
.batch-selected span {
  font-size: 12px;
  background: #f1f5f9;
  padding: 6px 9px;
  border-radius: 6px;
}
.batch-preview .table-scroll {
  max-height: 300px;
}
.batch-preview td {
  min-width: 130px;
}
@media (max-width: 600px) {
  .batch-date {
    flex-direction: column;
  }
  .batch-date .el-select {
    width: 100%;
  }
}
</style>
