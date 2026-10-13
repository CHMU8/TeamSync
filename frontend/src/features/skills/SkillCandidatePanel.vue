<script setup lang="ts">
import { computed, onBeforeUnmount, ref, watch } from 'vue'
import { ElAlert, ElButton, ElEmpty, ElInput, ElMessageBox, ElOption, ElSelect, ElTag } from 'element-plus'
import { applyCandidates, previewCandidates } from './api'
import type { AppliedCandidates, CandidateBatch, CandidatePreview, VersionDetail } from './api'
import { listSubsystems } from '../projects/api'
import type { Project, Subsystem } from '../projects/api'
import { errorMessage } from '../../shared/http'
import { randomUuid } from '../../shared/uuid'

const props = defineProps<{ version: VersionDetail; projects: Project[] }>()
const projectId = ref('')
const subsystemId = ref('')
const subsystems = ref<Subsystem[]>([])
const text = ref('')
const busy = ref(false)
const error = ref('')
const preview = ref<CandidatePreview | null>(null)
const applied = ref<AppliedCandidates | null>(null)
const requestKey = ref('')
let serial = 0
const fingerprint = computed(() =>
  JSON.stringify([projectId.value, subsystemId.value, props.version.version.id, text.value]),
)
let previewFingerprint = ''
watch(fingerprint, () => {
  serial++
  preview.value = null
  applied.value = null
  requestKey.value = ''
  error.value = ''
})
watch(projectId, async (id) => {
  subsystemId.value = ''
  subsystems.value = []
  if (!id) return
  const current = ++serial
  try {
    const result = await listSubsystems(id)
    if (current === serial) subsystems.value = result
  } catch (cause) {
    if (current === serial) error.value = errorMessage(cause)
  }
})
onBeforeUnmount(() => {
  serial++
})
function batch(): CandidateBatch {
  if (!projectId.value) throw new Error('请选择目标项目')
  let parsed: unknown
  try {
    parsed = JSON.parse(text.value)
  } catch {
    throw new Error('请粘贴候选工作项 JSON 数组，或包含 items 的 JSON 对象')
  }
  const values = Array.isArray(parsed)
    ? parsed
    : typeof parsed === 'object' && parsed !== null && 'items' in parsed
      ? (parsed as { items: unknown }).items
      : undefined
  if (
    !Array.isArray(values) ||
    values.length < 1 ||
    values.length > 20 ||
    values.some((item) => typeof item !== 'object' || item === null || Array.isArray(item))
  )
    throw new Error('每批应包含 1—20 个候选工作项对象')
  if (values.some((item) => item.type !== props.version.skill.workType))
    throw new Error('候选工作项类型须与此 Skill 的适用类型一致')
  return {
    projectId: projectId.value,
    subsystemId: subsystemId.value || null,
    skillVersionId: props.version.version.id,
    items: values,
  }
}
async function check() {
  if (busy.value) return
  error.value = ''
  applied.value = null
  const current = ++serial,
    before = fingerprint.value
  busy.value = true
  try {
    const result = await previewCandidates(batch())
    if (current !== serial || before !== fingerprint.value) return
    preview.value = result
    previewFingerprint = before
    requestKey.value = randomUuid()
  } catch (cause) {
    if (current === serial) error.value = errorMessage(cause)
  } finally {
    busy.value = false
  }
}
async function apply() {
  if (busy.value || !preview.value?.valid || previewFingerprint !== fingerprint.value) return
  try {
    await ElMessageBox.confirm(
      `将向所选项目创建 ${preview.value.count} 个工作项，请确认内容和范围。`,
      '确认提交候选工作项',
      { confirmButtonText: '创建工作项', cancelButtonText: '继续检查', type: 'warning' },
    )
  } catch {
    return
  }
  if (!preview.value?.valid || previewFingerprint !== fingerprint.value) return
  const current = ++serial
  busy.value = true
  error.value = ''
  try {
    const result = await applyCandidates(batch(), preview.value.previewHash, requestKey.value)
    if (current !== serial) return
    applied.value = result
    preview.value = null
  } catch (cause) {
    if (current === serial) error.value = errorMessage(cause)
  } finally {
    busy.value = false
  }
}
</script>
<template>
  <details class="candidate-panel">
    <summary>导入候选工作项，校验后提交</summary>
    <p class="muted">把大模型生成的结构化候选内容粘贴到这里；先检查具体内容，再写入所选项目。</p>
    <div class="candidate-scope">
      <ElSelect
        v-model="projectId"
        filterable
        placeholder="目标项目"
        aria-label="候选目标项目"
        :disabled="busy"
        ><ElOption
          v-for="project in projects.filter((p) => p.status !== 'ARCHIVED')"
          :key="project.id"
          :label="project.name"
          :value="project.id" /></ElSelect
      ><ElSelect
        v-model="subsystemId"
        placeholder="项目公共区"
        aria-label="候选子系统"
        :disabled="busy || !projectId"
        ><ElOption value="" label="项目公共区" /><ElOption
          v-for="sub in subsystems"
          :key="sub.id"
          :value="sub.id"
          :label="sub.name"
      /></ElSelect>
    </div>
    <ElInput
      v-model="text"
      aria-label="候选工作项 JSON"
      type="textarea"
      :rows="8"
      :disabled="busy"
      placeholder='[{"type":"TASK","title":"具体任务标题","description":"目标、范围和真实依据","acceptanceCriteria":"可观察、可验证的验收结果"}]'
    />
    <ElAlert v-if="error" :title="error" type="error" :closable="false" show-icon />
    <div class="candidate-actions">
      <ElButton :loading="busy" :disabled="!projectId || !text.trim()" @click="check">校验并预览</ElButton
      ><ElButton v-if="preview?.valid" type="primary" :loading="busy" @click="apply"
        >确认并创建 {{ preview.count }} 项</ElButton
      >
    </div>
    <template v-if="preview"
      ><p>{{ preview.note }}</p>
      <ElAlert
        v-for="(issue, index) in preview.issues"
        :key="index"
        :title="`第 ${issue.index + 1} 项：${issue.message}`"
        :type="issue.level === 'error' ? 'error' : 'warning'"
        :closable="false"
        show-icon
      /><ElEmpty v-if="!preview.items.length" description="候选内容未通过校验，请先修改上述问题。" />
      <article v-for="item in preview.items" :key="item.index" class="candidate-card">
        <strong>{{ item.normalized.title }}</strong>
        <p>{{ item.normalized.description }}</p>
        <h4>验收标准</h4>
        <p>{{ item.normalized.acceptanceCriteria || '未填写' }}</p>
        <template v-if="item.input.type === 'BUG'"
          ><h4>复现与结果</h4>
          <p>{{ item.normalized.environment }}</p>
          <p>{{ item.normalized.stepsToReproduce }}</p>
          <p>预期：{{ item.normalized.expectedResult }}</p>
          <p>实际：{{ item.normalized.actualResult }}</p></template
        ><ElTag v-for="entry in item.skillVersions" :key="entry.id" size="small"
          >规范 {{ entry.versionLabel }}</ElTag
        >
      </article></template
    >
    <div v-if="applied" class="candidate-results">
      <p>已创建 {{ applied.count }} 个工作项。</p>
      <RouterLink v-for="item in applied.items" :key="item.id" :to="item.sourceUrl"
        >{{ item.workNumber || item.itemKey }} · {{ item.title }}</RouterLink
      >
    </div>
  </details>
</template>
<style scoped>
.candidate-panel {
  margin-top: 20px;
  border-top: 1px solid #dce6f2;
  padding-top: 16px;
}
.candidate-panel summary {
  cursor: pointer;
  font-weight: 600;
}
.candidate-scope {
  display: flex;
  gap: 12px;
  margin: 14px 0;
  flex-wrap: wrap;
}
.candidate-scope .el-select {
  flex: 1;
  min-width: 180px;
}
.candidate-actions {
  display: flex;
  gap: 12px;
  margin: 16px 0;
}
.candidate-card {
  padding: 18px;
  background: white;
  border: 1px solid #e0e7ef;
  border-radius: 8px;
  margin: 14px 0;
}
.candidate-card p {
  white-space: pre-wrap;
  overflow-wrap: anywhere;
  line-height: 1.7;
}
.candidate-card h4 {
  margin: 18px 0 8px;
}
.candidate-card .el-tag {
  margin-right: 6px;
}
.candidate-results {
  display: grid;
  gap: 10px;
}
.candidate-panel .el-alert {
  margin-top: 10px;
}
</style>
