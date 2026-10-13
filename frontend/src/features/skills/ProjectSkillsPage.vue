<script setup lang="ts">
import { computed, onBeforeUnmount, ref, watch } from 'vue'
import { onBeforeRouteLeave, onBeforeRouteUpdate, useRoute } from 'vue-router'
import {
  ElAlert,
  ElButton,
  ElMessage,
  ElMessageBox,
  ElOption,
  ElSelect,
  ElSkeleton,
  ElSwitch,
  ElTag,
} from 'element-plus'
import ProjectNavigation from '../../shared/ProjectNavigation.vue'
import { errorMessage } from '../../shared/http'
import { registerContextLeaveCheck } from '../../shared/navigation-guards'
import { getProject } from '../projects/api'
import { getProjectSkills, getSkill, listSkills, setProjectSkill, workTypeLabel } from './api'
import type { ProjectSkillBinding, ProjectSkills, Skill, SkillVersion } from './api'
const route = useRoute()
const projectName = ref('')
const settings = ref<ProjectSkills | null>(null)
const choices = ref<Skill[]>([])
const versions = ref<Record<string, SkillVersion[]>>({})
const selectedSkills = ref<Record<string, string>>({})
const error = ref('')
const loading = ref(true)
const saving = ref('')
const baseline = ref<Record<string, string>>({})
const value = (item: ProjectSkillBinding) => JSON.stringify([item.versionId, item.required])
const dirty = computed(
  () => settings.value?.items.some((item) => baseline.value[item.workType] !== value(item)) || false,
)
async function canLeave() {
  if (saving.value) return false
  if (!dirty.value) return true
  try {
    await ElMessageBox.confirm('项目 Skill 配置尚未保存。', '修改尚未保存', {
      confirmButtonText: '放弃修改',
      cancelButtonText: '继续编辑',
    })
    return true
  } catch {
    return false
  }
}
onBeforeRouteLeave(canLeave)
onBeforeRouteUpdate((to, from) => to.params.id === from.params.id || canLeave())
const unregister = registerContextLeaveCheck(canLeave)
let serial = 0
async function load() {
  const current = ++serial,
    pid = String(route.params.id)
  loading.value = true
  error.value = ''
  settings.value = null
  choices.value = []
  versions.value = {}
  selectedSkills.value = {}
  try {
    const [project, result] = await Promise.all([getProject(pid), getProjectSkills(pid)])
    const all: Skill[] = []
    for (let page = 1; ; page++) {
      const list = await listSkills({ scope: 'all', page, size: 100 })
      all.push(...list.items)
      if (all.length >= list.total) break
    }
    if (current !== serial) return
    projectName.value = project.project.name
    settings.value = result
    baseline.value = Object.fromEntries(result.items.map((item) => [item.workType, value(item)]))
    choices.value = all.filter(
      (skill) =>
        skill.latestVersion &&
        (skill.visibility === 'INSTANCE' || (skill.visibility === 'PROJECT' && skill.projectId === pid)),
    )
    for (const item of result.items) {
      selectedSkills.value[item.workType] = item.skill?.id || ''
      if (item.skill && item.version) {
        const detail = await getSkill(item.skill.id)
        if (current !== serial) return
        versions.value[item.workType] = detail.versions
      }
    }
  } catch (cause) {
    if (current === serial) error.value = errorMessage(cause)
  } finally {
    if (current === serial) loading.value = false
  }
}
async function selectSkill(item: ProjectSkillBinding, sid: string) {
  item.versionId = null
  item.required = false
  versions.value[item.workType] = []
  if (!sid) return
  const current = serial,
    pid = String(route.params.id)
  try {
    const detail = await getSkill(sid)
    if (current !== serial || pid !== String(route.params.id) || selectedSkills.value[item.workType] !== sid)
      return
    versions.value[item.workType] = detail.versions.filter((v) => !v.withdrawn)
    item.versionId = detail.skill.latestVersion?.id || null
  } catch (cause) {
    if (current === serial) error.value = errorMessage(cause)
  }
}
async function save(item: ProjectSkillBinding) {
  if (saving.value || !settings.value?.canManage) return
  const pid = String(route.params.id),
    current = serial
  saving.value = item.workType
  error.value = ''
  try {
    const result = await setProjectSkill(pid, item)
    if (current === serial && settings.value) {
      const saved = result.items.find((row) => row.workType === item.workType)
      if (saved) {
        const index = settings.value.items.findIndex((row) => row.workType === item.workType)
        settings.value.items[index] = saved
        baseline.value[item.workType] = value(saved)
      }
      settings.value.canManage = result.canManage
      ElMessage.success('项目 Skill 配置已保存')
    }
  } catch (cause) {
    if (current === serial) error.value = errorMessage(cause)
  } finally {
    saving.value = ''
  }
}
watch(() => route.params.id, load, { immediate: true })
onBeforeUnmount(() => {
  serial++
  unregister()
})
</script>
<template>
  <section class="project-skills">
    <RouterLink :to="`/projects/${route.params.id}`" class="back-link">← 返回项目概览</RouterLink>
    <div class="page-heading">
      <div>
        <h1>{{ projectName || '项目' }} · Skill 配置</h1>
        <p class="muted">
          为需求、任务和 BUG 选择固定版本；设为必需规范后，网页、MCP 和 CLI 写入都执行同一套输出校验。
        </p>
      </div>
      <RouterLink to="/skills"><ElButton>浏览 Skill 库</ElButton></RouterLink>
    </div>
    <ProjectNavigation :project-id="String(route.params.id)" /><ElAlert
      v-if="error"
      :title="error"
      type="error"
      :closable="false"
      show-icon
    /><ElSkeleton v-if="loading" :rows="5" animated /><template v-else-if="settings"
      ><ElAlert
        v-if="!settings.canManage"
        title="当前项目配置只读，项目经理可以设置推荐模板和必需规范。"
        type="info"
        :closable="false"
      />
      <article v-for="item in settings.items" :key="item.workType" class="binding-card">
        <h2>{{ workTypeLabel(item.workType) }}</h2>
        <div class="binding-fields">
          <label
            >Skill<ElSelect
              v-model="selectedSkills[item.workType]"
              clearable
              filterable
              :disabled="!settings.canManage || !!saving"
              placeholder="不指定"
              :aria-label="`${workTypeLabel(item.workType)}默认 Skill`"
              @change="selectSkill(item, $event || '')"
              ><ElOption
                v-for="skill in choices.filter((s) => s.workType === item.workType)"
                :key="skill.id"
                :label="skill.title"
                :value="skill.id" /></ElSelect></label
          ><label
            >固定版本<ElSelect
              v-model="item.versionId"
              :disabled="!settings.canManage || !!saving || !selectedSkills[item.workType]"
              :aria-label="`${workTypeLabel(item.workType)}固定版本`"
              placeholder="选择版本"
              ><ElOption
                v-for="version in versions[item.workType] || []"
                :key="version.id"
                :value="version.id"
                :label="version.versionLabel"
                :disabled="version.withdrawn" /></ElSelect></label
          ><label class="binding-required"
            >必需规范<ElSwitch
              v-model="item.required"
              :disabled="!settings.canManage || !!saving || !item.versionId"
              :aria-label="`${workTypeLabel(item.workType)}必需规范`" /></label
          ><ElButton
            v-if="settings.canManage"
            type="primary"
            :loading="saving === item.workType"
            :disabled="!!saving"
            @click="save(item)"
            >保存{{ workTypeLabel(item.workType) }}配置</ElButton
          >
        </div>
        <div v-if="item.versionId" class="binding-help">
          <ElTag :type="item.required ? 'warning' : 'info'">{{
            item.required ? '强制输出校验' : '推荐使用'
          }}</ElTag
          ><RouterLink :to="`/skills?versionId=${encodeURIComponent(item.versionId)}`"
            >查看此固定版本</RouterLink
          >
        </div>
        <p class="muted">
          推荐模板供模型读取；必需规范要求版本包含输出
          Schema，并在实际写入时检查。更新版本需要明确重新选择并保存。
        </p>
      </article></template
    >
  </section>
</template>
<style scoped>
.project-skills {
  display: grid;
  gap: 20px;
}
.binding-card {
  padding: 24px;
  background: white;
  border: 1px solid #e1e7ef;
  border-radius: 12px;
}
.binding-card h2 {
  font-size: 19px;
  margin: 0 0 20px;
}
.binding-fields {
  display: grid;
  grid-template-columns: minmax(200px, 2fr) minmax(140px, 1fr) 100px auto;
  gap: 18px;
  align-items: end;
}
.binding-fields label {
  display: grid;
  gap: 9px;
  font-size: 13px;
  color: #526174;
}
.binding-fields .el-select {
  width: 100%;
}
.binding-required {
  align-self: end;
  padding-bottom: 4px;
}
.binding-help {
  display: flex;
  align-items: center;
  gap: 14px;
  margin-top: 18px;
}
.binding-card .muted {
  font-size: 13px;
  line-height: 1.7;
  margin-bottom: 0;
}
@media (max-width: 1000px) {
  .binding-fields {
    grid-template-columns: minmax(180px, 1fr) minmax(140px, 1fr);
  }
  .binding-fields > .el-button {
    justify-self: end;
  }
}
@media (max-width: 650px) {
  .binding-card {
    padding: 18px;
  }
  .binding-fields {
    grid-template-columns: 1fr;
  }
  .binding-fields > .el-button {
    justify-self: stretch;
  }
}
</style>
