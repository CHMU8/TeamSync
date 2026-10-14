<script setup lang="ts">
import { computed, onBeforeUnmount, ref, watch } from 'vue'
import { ElAlert, ElButton, ElMessageBox } from 'element-plus'
import { errorMessage } from '../../shared/http'
import { randomUuid } from '../../shared/uuid'
import { getWorkCode, getCodeHistory, linkWorkCode, unlinkWorkCode } from './api'
import type { CodeScope, CodeReference } from './api'
import CodeReferenceCards from './CodeReferenceCards.vue'
import CodeReferenceInput from './CodeReferenceInput.vue'
const props = defineProps<{
  projectId: string
  itemId: string
  subsystemId: string | null
  readonly?: boolean
  refresh?: number
}>()
const emit = defineEmits<{ changed: []; busy: [boolean]; dirty: [boolean] }>()
const refs = ref<CodeReference[]>([]),
  selected = ref<CodeScope[]>([]),
  manual = ref<string[]>([]),
  invalid = ref(false),
  error = ref(''),
  expanded = ref(false),
  saving = ref(false),
  resolving = ref(false),
  history = ref<Awaited<ReturnType<typeof getCodeHistory>> | null>(null)
const pending = computed(() => saving.value || resolving.value)
let serial = 0,
  key = randomUuid()
async function load() {
  const current = ++serial
  error.value = ''
  try {
    const data = await getWorkCode(props.projectId, props.itemId)
    if (current === serial) refs.value = data.codeReferences
  } catch (cause) {
    if (current === serial) error.value = errorMessage(cause)
  }
}
async function link() {
  if (pending.value || invalid.value || !(selected.value.length + manual.value.length) || props.readonly)
    return
  saving.value = true
  error.value = ''
  try {
    const data = await linkWorkCode(props.projectId, props.itemId, {
      codeReferences: selected.value.map((row) => row.id),
      ...(manual.value.length ? { manualCodeReferences: manual.value } : {}),
      requestKey: key,
    })
    refs.value = data.codeReferences
    selected.value = []
    manual.value = []
    expanded.value = false
    history.value = null
    emit('changed')
  } catch (cause) {
    error.value = errorMessage(cause)
  } finally {
    saving.value = false
  }
}
async function unlink(row: CodeReference) {
  if (pending.value || props.readonly) return
  try {
    const { value } = await ElMessageBox.prompt('请说明解除原因，操作记录将保留。', '解除代码关联', {
      inputValidator: (value) => !!value?.trim() || '请填写原因',
      confirmButtonText: '解除关联',
      cancelButtonText: '取消',
    })
    saving.value = true
    const result = await unlinkWorkCode(props.projectId, props.itemId, row.referenceId, {
      reason: value,
      requestKey: randomUuid(),
    })
    refs.value = result.codeReferences
    history.value = null
    emit('changed')
  } catch (cause) {
    if (cause !== 'cancel' && cause !== 'close') error.value = errorMessage(cause)
  } finally {
    saving.value = false
  }
}
async function showHistory() {
  const current = serial
  try {
    const result = await getCodeHistory(props.projectId, props.itemId)
    if (current === serial) history.value = result
  } catch (cause) {
    if (current === serial) error.value = errorMessage(cause)
  }
}
watch(
  () => [props.projectId, props.itemId],
  () => {
    selected.value = []
    manual.value = []
    expanded.value = false
    history.value = null
  },
)
watch(() => [props.projectId, props.itemId, props.refresh], load, { immediate: true })
watch([selected, manual], () => {
  key = randomUuid()
  emit('dirty', selected.value.length > 0 || manual.value.length > 0)
})
watch(pending, (value) => emit('busy', value))
onBeforeUnmount(() => {
  serial++
  emit('busy', false)
  emit('dirty', false)
})
</script>
<template>
  <article class="detail-panel section-panel work-code-panel">
    <div class="code-panel-heading">
      <h2>
        代码关联 <span v-if="refs.length">· {{ refs.length }}</span>
      </h2>
      <div>
        <ElButton text @click="showHistory">关联记录</ElButton
        ><ElButton v-if="!readonly" :disabled="pending" @click="expanded = !expanded">{{
          expanded ? '收起' : '关联到工作项'
        }}</ElButton>
      </div>
    </div>
    <ElAlert v-if="error" :title="error" type="error" :closable="false" />
    <CodeReferenceCards :items="refs" :removable="!readonly" :disabled="pending" @unlink="unlink" />
    <p v-if="!refs.length" class="muted">暂无代码关联。</p>
    <div v-if="expanded && !readonly">
      <CodeReferenceInput
        v-model="selected"
        v-model:manual-references="manual"
        :project-id="projectId"
        :subsystem-id="subsystemId"
        :disabled="saving"
        expanded
        @busy="resolving = $event"
        @invalid="invalid = $event"
      /><ElButton
        type="primary"
        :disabled="!(selected.length + manual.length) || resolving || invalid"
        :loading="saving"
        @click="link"
        >保存关联</ElButton
      >
    </div>
    <div v-if="history" class="code-history">
      <p v-if="!history.items.length" class="muted">暂无关联操作记录</p>
      <p v-for="entry in history.items" :key="entry.id">
        {{ entry.action === 'LINKED' ? '关联' : '解除' }} ·
        {{ entry.source === 'GITLAB' ? 'GitLab 自动同步' : entry.actor_name || '成员操作' }} ·
        {{ entry.note }}
        <span>{{ new Date(entry.created_at).toLocaleString('zh-CN') }}</span>
      </p>
      <p v-if="history.total > history.items.length" class="muted">
        显示最近 {{ history.items.length }} 条，共 {{ history.total }} 条
      </p>
      <ElButton text @click="history = null">收起记录</ElButton>
    </div>
  </article>
</template>
<style scoped>
.code-panel-heading {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 16px;
  flex-wrap: wrap;
}
.code-panel-heading h2 {
  margin: 0;
}
.work-code-panel > .muted {
  font-size: 13px;
  margin-bottom: 0;
}
.code-history {
  margin-top: 16px;
  border-top: 1px solid #e1e7ef;
  padding-top: 8px;
  font-size: 12px;
  color: #64748b;
}
.code-history span {
  display: inline-block;
  margin-left: 12px;
}
</style>
