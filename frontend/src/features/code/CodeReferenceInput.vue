<script setup lang="ts">
import { computed, onBeforeUnmount, ref, watch } from 'vue'
import { ElAlert, ElButton, ElInput, ElTag } from 'element-plus'
import type { CodeScope } from './api'
import CodeReferencePicker from './CodeReferencePicker.vue'

const props = defineProps<{
  modelValue: CodeScope[]
  manualReferences: string[]
  projectId: string
  subsystemId: string | null
  disabled?: boolean
  expanded?: boolean
}>()
const emit = defineEmits<{
  'update:modelValue': [CodeScope[]]
  'update:manualReferences': [string[]]
  busy: [boolean]
  invalid: [boolean]
}>()
const opened = ref(!!props.expanded)
const advanced = ref(false)
const resolving = ref(false)
const text = ref(props.manualReferences.join('\n'))
const entries = (value: string) => [
  ...new Set(
    value
      .split(/\r?\n/)
      .map((line) => line.trim())
      .filter(Boolean),
  ),
]
const manual = computed(() => entries(text.value))
const count = computed(() => manual.value.length + props.modelValue.length)
const error = computed(() =>
  count.value > 10
    ? '手动引用与已核验记录每次合计最多 10 条，请减少后保存。'
    : manual.value.some((value) => value.length > 2048)
      ? '每条代码引用最多 2048 个字符。'
      : '',
)

watch(text, () => emit('update:manualReferences', manual.value))
watch(
  () => props.manualReferences,
  (values) => {
    if (JSON.stringify(values) !== JSON.stringify(manual.value)) text.value = values.join('\n')
  },
)
watch(error, (value) => emit('invalid', !!value), { immediate: true })
watch(
  () => [props.projectId, props.subsystemId],
  () => {
    advanced.value = false
    text.value = props.manualReferences.join('\n')
  },
)
function setBusy(value: boolean) {
  resolving.value = value
  emit('busy', value)
}
onBeforeUnmount(() => {
  emit('busy', false)
  emit('invalid', false)
})
</script>

<template>
  <div class="code-input">
    <ElButton v-if="!expanded" text :disabled="disabled || resolving" @click="opened = !opened">
      {{ opened ? '收起代码关联' : '关联代码（可选）' }}{{ count ? ` · ${count} 条` : '' }}
    </ElButton>
    <div v-if="opened" class="code-input-body">
      <label>
        代码引用
        <ElInput
          v-model="text"
          type="textarea"
          :rows="3"
          :disabled="disabled || resolving"
          aria-label="手动代码引用"
          placeholder="输入提交链接、SHA、MR 链接或代码说明，一行一条"
        />
      </label>
      <p class="code-input-help">
        无需配置 Git 仓库，可直接填写并保存。手动内容标记为“未核验”，每次最多 10 条。
      </p>
      <ElAlert v-if="error" :title="error" type="error" :closable="false" />
      <ElButton class="verified-toggle" text :disabled="disabled || resolving" @click="advanced = !advanced">
        {{ advanced ? '收起仓库记录' : '从已接入的仓库获取（可选）'
        }}{{ modelValue.length ? ` · ${modelValue.length} 条` : '' }}
      </ElButton>
      <CodeReferencePicker
        v-if="advanced"
        :model-value="modelValue"
        :project-id="projectId"
        :subsystem-id="subsystemId"
        :disabled="disabled"
        expanded
        @update:model-value="emit('update:modelValue', $event)"
        @busy="setBusy"
      />
    </div>
    <div v-else-if="count" class="code-input-summary">
      <ElTag v-for="value in manual" :key="value" type="warning" :title="value">{{
        value.length > 40 ? `${value.slice(0, 40)}…` : value
      }}</ElTag>
      <ElTag v-if="modelValue.length" type="info">已核验 {{ modelValue.length }} 条</ElTag>
    </div>
  </div>
</template>

<style scoped>
.code-input {
  margin: 10px 0;
}
.code-input-body {
  display: grid;
  gap: 12px;
  padding: 18px;
  background: #f8fafc;
  border: 1px solid #e1e7ef;
  border-radius: 9px;
}
.code-input label {
  display: grid;
  gap: 8px;
  font-size: 13px;
  color: #526174;
}
.code-input-help {
  margin: 0;
  font-size: 12px;
  line-height: 1.7;
  color: #64748b;
}
.verified-toggle {
  justify-self: start;
  white-space: normal;
  text-align: left;
  height: auto;
}
.code-input-summary {
  display: flex;
  flex-wrap: wrap;
  gap: 6px;
}
@media (max-width: 560px) {
  .code-input-body {
    padding: 12px;
  }
}
</style>
