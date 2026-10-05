<script setup lang="ts">
import { useVisibleErrors } from './useVisibleErrors'
import { computed, onBeforeUnmount, onMounted, ref, watch } from 'vue'
import { ElAlert } from 'element-plus'
import { Crepe } from '@milkdown/crepe'
import { uploadConfig } from '@milkdown/kit/plugin/upload'
import { $remark, replaceAll } from '@milkdown/kit/utils'
import { preferPastedImageFile } from './image-paste'
import { registerInputSynchronizer } from './navigation-guards'
import '@milkdown/crepe/theme/common/style.css'
import '@milkdown/crepe/theme/frame.css'
import 'katex/dist/katex.min.css'

const props = withDefaults(
  defineProps<{
    modelValue: string
    disabled?: boolean
    compact?: boolean
    maxLength?: number
    placeholder?: string
    label?: string
    imageUpload?: (file: File) => Promise<string>
  }>(),
  { disabled: false, compact: false, placeholder: '输入内容，支持 Markdown、图片和公式' },
)
const emit = defineEmits<{ 'update:modelValue': [value: string] }>()
const host = ref<HTMLElement | null>(null)
const error = ref('')
useVisibleErrors(error)
const tooLong = computed(() => !!props.maxLength && props.modelValue.length > props.maxLength)
let crepe: Crepe | null = null
let active = true
let created = false
let toolbarObserver: MutationObserver | null = null
let editorContent: HTMLElement | null = null
const toolbarLabels = [
  '加粗',
  '斜体',
  '删除线',
  '行内代码',
  '无序列表',
  '有序列表',
  '待办列表',
  '插入链接',
  '插入图片',
  '插入表格',
  '代码块',
  '公式',
  '引用',
  '分隔线',
]
type MarkdownNode = { type?: string; title?: string | null; children?: MarkdownNode[] }
const imageTitles = $remark('teamsync-image-titles', () => () => (tree) => {
  const visit = (node: MarkdownNode) => {
    if (node.type === 'image-block' && node.title == null) node.title = ''
    node.children?.forEach(visit)
  }
  visit(tree as MarkdownNode)
})
function labelToolbar() {
  const heading = host.value?.querySelector<HTMLButtonElement>('.top-bar-heading-button')
  if (heading) {
    heading.title = '正文与标题'
    heading.setAttribute('aria-label', '正文与标题')
  }
  host.value?.querySelectorAll<HTMLButtonElement>('.top-bar-item').forEach((button, index) => {
    const label = toolbarLabels[index]
    if (label) {
      button.title = label
      button.setAttribute('aria-label', label)
    }
  })
}
function onPaste(event: ClipboardEvent) {
  if (editorContent && props.imageUpload) preferPastedImageFile(event, editorContent)
}
function syncLatestMarkdown() {
  if (!active || !created || !crepe) return
  const value = crepe.getMarkdown()
  if (value !== props.modelValue) emit('update:modelValue', value)
}
const unregisterInput = registerInputSynchronizer(syncLatestMarkdown)

onMounted(async () => {
  if (!host.value) return
  const instance = new Crepe({
    root: host.value,
    defaultValue: props.modelValue,
    features: { [Crepe.Feature.TopBar]: true, [Crepe.Feature.AI]: false },
    featureConfigs: {
      [Crepe.Feature.Placeholder]: { text: props.placeholder, mode: 'block' },
      [Crepe.Feature.TopBar]: {
        headingOptions: [
          { label: '正文', level: null },
          { label: '一级标题', level: 1 },
          { label: '二级标题', level: 2 },
          { label: '三级标题', level: 3 },
        ],
      },
      [Crepe.Feature.ImageBlock]: {
        inlineUploadButton: '上传图片',
        blockUploadButton: '上传图片',
        onUpload: async (file) => {
          if (props.disabled || !props.imageUpload) throw new Error('当前内容不能上传图片')
          if (
            !['image/png', 'image/jpeg', 'image/webp'].includes(file.type) ||
            file.size > 20 * 1024 * 1024
          ) {
            error.value = '仅支持小于 20 MiB 的 PNG、JPEG、WebP 图片'
            throw new Error(error.value)
          }
          try {
            error.value = ''
            return await props.imageUpload(file)
          } catch (cause) {
            error.value = cause instanceof Error ? cause.message : '图片暂时无法加入'
            throw cause
          }
        },
      },
    },
  })
  crepe = instance
  instance.editor.use(imageTitles)
  instance.editor.config((context) => {
    context.update(uploadConfig.key, (previous) => ({ ...previous, enableHtmlFileUploader: true }))
  })
  instance.on((listener) => {
    // The regular update listener is debounced. Flush before a Save click can
    // validate or submit the previous model value.
    listener.blur(syncLatestMarkdown)
    listener.markdownUpdated((_context, value) => {
      if (value !== props.modelValue) emit('update:modelValue', value)
    })
  })
  try {
    await instance.create()
    if (!active) {
      instance.destroy()
      return
    }
    created = true
    instance.setReadonly(props.disabled)
    const content = host.value?.querySelector<HTMLElement>('.ProseMirror')
    editorContent = content || null
    editorContent?.addEventListener('paste', onPaste, true)
    content?.setAttribute('aria-label', props.label || props.placeholder)
    content?.setAttribute('aria-multiline', 'true')
    if (instance.getMarkdown() !== props.modelValue)
      instance.editor.action(replaceAll(props.modelValue, true))
    labelToolbar()
    toolbarObserver = new MutationObserver(labelToolbar)
    toolbarObserver.observe(host.value!, { childList: true, subtree: true })
  } catch (cause) {
    error.value = cause instanceof Error ? cause.message : '编辑器暂时无法加载'
  }
})

watch(
  () => props.modelValue,
  (value) => {
    if (crepe && created && crepe.getMarkdown() !== value) crepe.editor.action(replaceAll(value, true))
  },
)
watch(
  () => props.disabled,
  (value) => {
    if (created) crepe?.setReadonly(value)
  },
)
onBeforeUnmount(() => {
  unregisterInput()
  active = false
  editorContent?.removeEventListener('paste', onPaste, true)
  editorContent = null
  toolbarObserver?.disconnect()
  if (created) crepe?.destroy()
  crepe = null
})
</script>

<template>
  <div class="rich-editor" :class="{ 'rich-editor-compact': compact, 'rich-editor-no-upload': !imageUpload }">
    <ElAlert v-if="error" :title="error" type="error" :closable="false" show-icon class="form-alert" />
    <ElAlert
      v-if="tooLong"
      :title="`内容不能超过 ${props.maxLength} 个字符，当前 ${props.modelValue.length} 个字符`"
      type="error"
      :closable="false"
      show-icon
      class="form-alert"
    />
    <div ref="host" class="rich-editor-surface"></div>
    <p v-if="imageUpload" class="field-help">
      支持 Markdown、直接粘贴图片、LaTeX 公式（如 $E=mc^2$ 或 $$公式$$）。
    </p>
    <p v-else class="field-help">支持 Markdown 和 LaTeX 公式（如 $E=mc^2$ 或 $$公式$$）。</p>
  </div>
</template>
