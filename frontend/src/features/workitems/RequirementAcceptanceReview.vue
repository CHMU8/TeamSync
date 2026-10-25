<script setup lang="ts">
import { ElAlert, ElButton, ElInput, ElSkeleton } from 'element-plus'
import type { AcceptancePreview } from './api'
import { workStatusLabel, workUrl, workTypeLabel } from './api'
defineProps<{ preview: AcceptancePreview | null; busy: boolean; error: string; modelValue: string }>()
defineEmits<{ 'update:modelValue': [value: string]; retry: [] }>()
</script>
<template>
  <section class="acceptance-review" aria-label="需求验收检查">
    <h3>先核对子任务与 BUG</h3>
    <ElSkeleton v-if="busy" :rows="2" animated />
    <ElAlert v-else-if="error" :title="error" type="error" :closable="false" />
    <template v-else-if="preview">
      <ElAlert
        v-if="preview.partialAccess"
        title="存在当前无权查看的子项，请由具有完整范围权限的成员验收。"
        type="warning"
        :closable="false"
      />
      <p>
        未完成子项 {{ preview.unfinishedItems }} · 未关闭 BUG {{ preview.openBugs }} · 阻塞
        {{ preview.blockedItems }}
      </p>
      <ul v-if="preview.items.length">
        <li v-for="item in preview.items" :key="item.id">
          <a :href="workUrl(item.projectId, item.id, item.workNumber)" target="_blank" rel="noopener"
            >{{ item.itemKey }} · {{ item.title }}</a
          >
          · {{ workTypeLabel(item.type) }} · {{ workStatusLabel(item.status)
          }}<strong v-if="item.blocked"> · 阻塞</strong>
        </li>
      </ul>
      <p v-else class="field-help">当前可见子项均已结束且没有阻塞。</p>
      <template v-if="preview.requiresException"
        ><label for="acceptance-exception">例外验收原因（必填）</label
        ><ElInput
          id="acceptance-exception"
          :model-value="modelValue"
          type="textarea"
          :rows="3"
          maxlength="2000"
          aria-label="例外验收原因"
          placeholder="说明仍未完成的内容、接受原因及后续安排"
          @update:model-value="$emit('update:modelValue', $event)"
      /></template>
      <p class="field-help">本次只验收父需求，子任务和 BUG 的状态保持原样；例外原因写入操作历史。</p>
    </template>
    <ElButton :disabled="busy" @click="$emit('retry')">刷新子项清单</ElButton>
  </section>
</template>
<style scoped>
.acceptance-review {
  border: 1px solid #e5e7eb;
  border-radius: 10px;
  padding: 14px;
  margin-bottom: 16px;
}
.acceptance-review h3 {
  margin: 0 0 12px;
}
.acceptance-review ul {
  max-height: 220px;
  overflow: auto;
  padding-left: 20px;
}
.acceptance-review li {
  margin: 8px 0;
  line-height: 1.6;
}
.acceptance-review label {
  display: block;
  margin: 12px 0 6px;
}
</style>
