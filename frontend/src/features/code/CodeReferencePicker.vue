<script setup lang="ts">
import { computed, onBeforeUnmount, reactive, ref, watch } from 'vue'
import { ElAlert, ElButton, ElInput, ElOption, ElSelect, ElTag } from 'element-plus'
import { errorMessage } from '../../shared/http'
import { randomUuid } from '../../shared/uuid'
import { getCodeSettings, listProjectCode, resolveCode } from './api'
import type { CodeScope, CodeSettings } from './api'
const props = defineProps<{
  projectId: string
  subsystemId: string | null
  modelValue: CodeScope[]
  disabled?: boolean
  expanded?: boolean
}>()
const emit = defineEmits<{ 'update:modelValue': [CodeScope[]]; busy: [boolean] }>()
const opened = ref(!!props.expanded),
  settings = ref<CodeSettings | null>(null),
  candidates = ref<CodeScope[]>([]),
  error = ref(''),
  loading = ref(false),
  resolving = ref(false)
const form = reactive({ bindingId: '', kind: 'COMMIT', reference: '', branch: '', requestKey: randomUuid() })
const bindings = computed(
  () =>
    settings.value?.bindings.filter(
      (b) =>
        b.enabled &&
        b.subsystemId === props.subsystemId &&
        settings.value?.repositories.some(
          (repo) => repo.id === b.repositoryId && repo.enabled && repo.projectAccess && repo.syncConfigured,
        ),
    ) || [],
)
const binding = computed(() => bindings.value.find((b) => b.id === form.bindingId))
const options = computed(() => [
  ...new Map([...props.modelValue, ...candidates.value].map((item) => [item.id, item])).values(),
])
const selected = computed({
  get: () => props.modelValue.map((item) => item.id),
  set: (ids: string[]) =>
    emit('update:modelValue', ids.map((id) => options.value.find((item) => item.id === id)!).filter(Boolean)),
})
let serial = 0,
  disposed = false
async function load() {
  if (!opened.value) return
  const current = ++serial
  loading.value = true
  error.value = ''
  try {
    const [config, data] = await Promise.all([
      getCodeSettings(props.projectId),
      listProjectCode(props.projectId, { subsystemId: props.subsystemId }),
    ])
    if (disposed || current !== serial) return
    settings.value = config
    candidates.value = data.items
    form.bindingId = bindings.value[0]?.id || ''
  } catch (cause) {
    if (!disposed && current === serial) error.value = errorMessage(cause)
  } finally {
    if (!disposed && current === serial) loading.value = false
  }
}
async function resolve() {
  if (resolving.value || props.disabled || !form.bindingId || !form.reference.trim()) return
  const current = serial
  resolving.value = true
  emit('busy', true)
  error.value = ''
  try {
    const result = await resolveCode(props.projectId, { ...form, reference: form.reference.trim() })
    if (disposed || current !== serial) return
    candidates.value.unshift(result.reference)
    if (!props.modelValue.some((item) => item.id === result.reference.id))
      emit('update:modelValue', [...props.modelValue, result.reference].slice(0, 10))
    form.reference = ''
    form.requestKey = randomUuid()
  } catch (cause) {
    if (!disposed && current === serial) error.value = errorMessage(cause)
  } finally {
    if (!disposed) {
      resolving.value = false
      emit('busy', false)
    }
  }
}
watch(() => [props.projectId, props.subsystemId, opened.value], load, { immediate: true })
watch(
  () => [form.bindingId, form.kind, form.reference, form.branch],
  () => {
    form.requestKey = randomUuid()
  },
)
watch(
  () => form.bindingId,
  () => {
    form.branch =
      binding.value && !binding.value.branchPattern.endsWith('/*') ? binding.value.branchPattern : ''
  },
)
onBeforeUnmount(() => {
  disposed = true
  serial++
  emit('busy', false)
})
</script>
<template>
  <div class="code-picker">
    <ElButton v-if="!expanded" text :disabled="disabled" @click="opened = !opened"
      >{{ opened ? '收起代码关联' : '关联代码（可选）'
      }}{{ modelValue.length ? ` · 已选 ${modelValue.length} 条` : '' }}</ElButton
    >
    <div v-if="opened" class="code-picker-body">
      <ElAlert v-if="error" :title="error" type="error" :closable="false" />
      <label
        >选择已核验的代码<ElSelect
          v-model="selected"
          multiple
          filterable
          :multiple-limit="10"
          :loading="loading"
          :disabled="disabled || resolving"
          placeholder="可留空；选择此项目、此系统的代码记录"
          aria-label="选择代码记录"
          ><ElOption
            v-for="item in options"
            :key="item.id"
            :value="item.id"
            :label="`${item.kind === 'MR' ? `!${item.externalId}` : item.sha.slice(0, 10)} · ${item.title}`" /></ElSelect
      ></label>
      <p v-if="settings && !bindings.length" class="muted">
        此范围尚未配置可同步的仓库映射。<RouterLink :to="`/projects/${projectId}/code`"
          >配置仓库与同步</RouterLink
        >
      </p>
      <template v-else-if="settings?.connectionConfigured">
        <div
          class="code-resolve-fields"
          :class="{ 'with-branch': form.kind === 'COMMIT' && binding?.branchPattern.endsWith('/*') }"
        >
          <label
            >代码范围<ElSelect
              v-model="form.bindingId"
              :disabled="disabled || resolving"
              aria-label="代码范围"
              ><ElOption
                v-for="entry in bindings"
                :key="entry.id"
                :value="entry.id"
                :label="`${entry.name} · ${entry.branchPattern}`" /></ElSelect
          ></label>
          <label
            >类型<ElSelect v-model="form.kind" :disabled="disabled || resolving" aria-label="代码引用类型"
              ><ElOption value="COMMIT" label="提交" /><ElOption value="MR" label="合并请求" /></ElSelect
          ></label>
          <label v-if="form.kind === 'COMMIT' && binding?.branchPattern.endsWith('/*')"
            >实际分支<ElInput
              v-model="form.branch"
              :disabled="disabled || resolving"
              placeholder="例如 release/customer-a"
              aria-label="实际分支"
          /></label>
        </div>
        <div class="code-resolve-input">
          <ElInput
            v-model="form.reference"
            :disabled="disabled || resolving"
            :placeholder="
              form.kind === 'COMMIT' ? '粘贴提交 SHA 或 GitLab 提交链接' : '粘贴 MR 编号或 GitLab MR 链接'
            "
            aria-label="提交或合并请求"
            @keyup.enter="resolve"
          /><ElButton
            :loading="resolving"
            :disabled="disabled || modelValue.length >= 10 || !form.bindingId || !form.reference.trim()"
            @click="resolve"
            >核验并选择</ElButton
          >
        </div>
      </template>
      <p v-else-if="settings" class="muted">GitLab 连接尚未配置，可继续使用已核验记录。</p>
      <p class="muted">代码关联可以留空。每次最多 10 条；合并请求按目标分支匹配。</p>
    </div>
    <div v-else-if="modelValue.length" class="selected-code">
      <ElTag
        v-for="item in modelValue"
        :key="item.id"
        :closable="!disabled"
        @close="
          emit(
            'update:modelValue',
            modelValue.filter((value) => value.id !== item.id),
          )
        "
        >{{ item.kind === 'MR' ? `MR !${item.externalId}` : item.sha.slice(0, 10) }}</ElTag
      >
    </div>
  </div>
</template>
<style scoped>
.code-picker {
  margin: 10px 0;
}
.code-picker-body {
  display: grid;
  gap: 14px;
  padding: 18px;
  background: #f8fafc;
  border: 1px solid #e1e7ef;
  border-radius: 9px;
}
.code-picker label {
  display: grid;
  gap: 7px;
  font-size: 13px;
  color: #526174;
}
.code-picker .el-select {
  width: 100%;
}
.code-resolve-fields {
  display: grid;
  grid-template-columns: minmax(150px, 2fr) minmax(110px, 1fr);
  gap: 12px;
}
.code-resolve-fields.with-branch {
  grid-template-columns: minmax(150px, 2fr) minmax(110px, 1fr) minmax(140px, 1fr);
}
.code-resolve-input {
  display: flex;
  gap: 10px;
}
.code-picker .muted {
  font-size: 12px;
  line-height: 1.7;
  margin: 0;
}
.selected-code {
  display: flex;
  gap: 8px;
  flex-wrap: wrap;
}
@media (max-width: 650px) {
  .code-resolve-fields,
  .code-resolve-fields.with-branch {
    grid-template-columns: 1fr;
  }
  .code-resolve-input {
    flex-direction: column;
  }
}
</style>
