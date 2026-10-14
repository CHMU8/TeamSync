<script setup lang="ts">
import { computed, onBeforeUnmount, reactive, ref, watch } from 'vue'
import { onBeforeRouteLeave, onBeforeRouteUpdate, useRoute } from 'vue-router'
import {
  ElAlert,
  ElButton,
  ElDialog,
  ElEmpty,
  ElInput,
  ElMessage,
  ElMessageBox,
  ElOption,
  ElPagination,
  ElSelect,
  ElSkeleton,
  ElSwitch,
  ElTabPane,
  ElTabs,
  ElTag,
} from 'element-plus'
import ProjectNavigation from '../../shared/ProjectNavigation.vue'
import { registerContextLeaveCheck } from '../../shared/navigation-guards'
import { errorMessage } from '../../shared/http'
import { copyText } from '../../shared/clipboard'
import { getProject, listSubsystems } from '../projects/api'
import type { Subsystem } from '../projects/api'
import {
  findByCommit,
  getCodeSettings,
  listCodeJobs,
  listProjectCode,
  retryCodeJob,
  rotateWebhook,
  saveBinding,
  saveRepository,
  setRepositoryAccess,
} from './api'
import type { CodeBinding, CodeJob, CodeRepository, CodeScope, CodeSettings } from './api'
import CodeReferenceCards from './CodeReferenceCards.vue'
import CodeReferencePicker from './CodeReferencePicker.vue'
const route = useRoute(),
  pid = () => String(route.params.id)
const projectName = ref(''),
  settings = ref<CodeSettings | null>(null),
  subsystems = ref<Subsystem[]>([]),
  records = ref<CodeScope[]>([]),
  jobs = ref<CodeJob[]>([])
const tab = ref('records'),
  loading = ref(true),
  saving = ref(false),
  resolving = ref(false),
  error = ref(''),
  dialogError = ref(''),
  page = ref(1),
  total = ref(0),
  onlyUnlinked = ref(false),
  selectedBinding = ref('')
const bindingDialog = ref(false),
  repositoryDialog = ref(false),
  importDialog = ref(false),
  imported = ref<CodeScope[]>([]),
  importScope = ref('PUBLIC'),
  secret = ref(''),
  secretURL = ref('')
const mapping = reactive({
  id: '',
  name: '',
  repositoryId: '',
  subsystemId: 'PUBLIC',
  branchPattern: '',
  directoriesText: '',
  enabled: true,
  revision: 0,
})
const repository = reactive({
  id: '',
  name: '',
  remoteUrl: '',
  baseUrl: '',
  identityLocked: false,
  syncConfigured: false,
  accessToken: '',
  enabled: true,
  revision: 0,
})
const baseline = ref(''),
  sha = ref(''),
  found = ref<Awaited<ReturnType<typeof findByCommit>> | null>(null)
const busy = computed(() => saving.value || resolving.value)
const dirty = computed(
  () =>
    (bindingDialog.value && JSON.stringify(mapping) !== baseline.value) ||
    (repositoryDialog.value && JSON.stringify(repository) !== baseline.value),
)
let serial = 0,
  recordsSerial = 0
async function canLeave() {
  if (busy.value) return false
  if (!dirty.value) return true
  try {
    await ElMessageBox.confirm('代码配置尚未保存，离开会丢弃输入。', '配置尚未保存', {
      confirmButtonText: '放弃输入',
      cancelButtonText: '继续填写',
    })
    return true
  } catch {
    return false
  }
}
async function closeDialog(done: () => void) {
  if (await canLeave()) {
    repository.accessToken = ''
    done()
  }
}
onBeforeRouteLeave(canLeave)
onBeforeRouteUpdate(async (to, from) => {
  if (to.params.id !== from.params.id && !(await canLeave())) return false
})
const unregister = registerContextLeaveCheck(canLeave)
async function loadRecords() {
  const ticket = ++recordsSerial,
    current = serial
  try {
    const data = await listProjectCode(pid(), {
      page: page.value,
      ...(selectedBinding.value ? { bindingId: selectedBinding.value } : {}),
      unlinked: onlyUnlinked.value,
    })
    if (ticket === recordsSerial && current === serial) {
      records.value = data.items
      total.value = data.total
    }
  } catch (cause) {
    if (ticket === recordsSerial && current === serial) error.value = errorMessage(cause)
  }
}
async function loadJobs() {
  if (!settings.value?.canManage) return
  const current = serial
  try {
    const result = await listCodeJobs(pid())
    if (current === serial) jobs.value = result.items
  } catch (cause) {
    if (current === serial) error.value = errorMessage(cause)
  }
}
async function load() {
  const current = ++serial
  loading.value = true
  error.value = ''
  bindingDialog.value = repositoryDialog.value = importDialog.value = false
  repository.accessToken = ''
  secret.value = ''
  found.value = null
  page.value = 1
  selectedBinding.value = ''
  settings.value = null
  records.value = []
  jobs.value = []
  try {
    const [project, config, scopes] = await Promise.all([
      getProject(pid()),
      getCodeSettings(pid()),
      listSubsystems(pid()),
    ])
    if (current !== serial) return
    projectName.value = project.project.name
    settings.value = config
    if (!config.repositories.length && config.canManageRepositories) tab.value = 'mapping'
    subsystems.value = scopes
    await loadRecords()
    await loadJobs()
  } catch (cause) {
    if (current === serial) error.value = errorMessage(cause)
  } finally {
    if (current === serial) loading.value = false
  }
}
function editMapping(row?: CodeBinding) {
  Object.assign(mapping, {
    id: row?.id || '',
    name: row?.name || '',
    repositoryId: row?.repositoryId || '',
    subsystemId: row?.subsystemId || 'PUBLIC',
    branchPattern: row?.branchPattern || '',
    directoriesText: row?.directories.join('\n') || '',
    enabled: row?.enabled ?? true,
    revision: row?.revision || 0,
  })
  baseline.value = JSON.stringify(mapping)
  dialogError.value = ''
  bindingDialog.value = true
}
function editRepository(row?: CodeRepository) {
  let customBase = row?.baseUrl || ''
  if (row?.remoteUrl) {
    const remote = new URL(row.remoteUrl)
    const inferred = remote.protocol === 'ssh:' ? `https://${remote.hostname}` : remote.origin
    if (customBase === inferred) customBase = ''
  }
  Object.assign(repository, {
    id: row?.id || '',
    name: row?.name || '',
    remoteUrl: row?.remoteUrl || '',
    baseUrl: customBase,
    identityLocked: row?.identityLocked || false,
    syncConfigured: row?.syncConfigured || false,
    accessToken: '',
    enabled: row?.enabled ?? true,
    revision: row?.revision || 0,
  })
  baseline.value = JSON.stringify(repository)
  dialogError.value = ''
  repositoryDialog.value = true
}
async function saveMapping() {
  if (busy.value || !settings.value?.canManage) return
  saving.value = true
  dialogError.value = ''
  try {
    settings.value = await saveBinding(pid(), {
      ...mapping,
      subsystemId: mapping.subsystemId === 'PUBLIC' ? null : mapping.subsystemId,
      directories: mapping.directoriesText
        .split(/\r?\n/)
        .map((s) => s.trim())
        .filter(Boolean),
    })
    baseline.value = JSON.stringify(mapping)
    bindingDialog.value = false
    ElMessage.success('代码映射已保存')
    await loadRecords()
  } catch (cause) {
    dialogError.value = errorMessage(cause)
  } finally {
    saving.value = false
  }
}
async function saveRepo() {
  if (busy.value || !settings.value?.canManageRepositories) return
  saving.value = true
  dialogError.value = ''
  try {
    const result = await saveRepository(pid(), repository)
    repository.accessToken = ''
    baseline.value = JSON.stringify(repository)
    repositoryDialog.value = false
    if (result.webhookSecret) {
      secret.value = result.webhookSecret
      secretURL.value = new URL(result.repository.webhookUrl || '/', location.origin).href
    }
    ElMessage.success(
      result.repository.syncConfigured
        ? '仓库与 GitLab 同步配置已保存'
        : '仓库地址已保存，可以继续设置分支和目录映射',
    )
    try {
      settings.value = await getCodeSettings(pid())
    } catch (cause) {
      error.value = errorMessage(cause)
    }
  } catch (cause) {
    dialogError.value = errorMessage(cause)
  } finally {
    saving.value = false
  }
}
async function access(repo: CodeRepository) {
  if (busy.value) return
  try {
    await ElMessageBox.confirm(
      repo.projectAccess
        ? '关闭后，当前项目将不能读取该仓库的代码关联。历史记录会保留。'
        : '授权后，当前项目可为此仓库设置分支和目录映射。',
      repo.projectAccess ? '关闭仓库授权' : '授权仓库',
      { confirmButtonText: '确认', cancelButtonText: '取消' },
    )
    saving.value = true
    settings.value = await setRepositoryAccess(pid(), repo.id, !repo.projectAccess)
    await loadRecords()
  } catch (cause) {
    if (cause !== 'cancel' && cause !== 'close') error.value = errorMessage(cause)
  } finally {
    saving.value = false
  }
}
async function rotate(repo: CodeRepository) {
  if (busy.value) return
  try {
    await ElMessageBox.confirm(
      '旧 Webhook Secret 将立即失效。重置后需到 GitLab 更新此仓库的 Webhook。',
      '重置 Webhook Secret',
      { confirmButtonText: '重置', cancelButtonText: '取消' },
    )
    saving.value = true
    const result = await rotateWebhook(repo.id)
    secret.value = result.webhookSecret
    secretURL.value = new URL(result.repository.webhookUrl || '/', location.origin).href
    settings.value = await getCodeSettings(pid())
  } catch (cause) {
    if (cause !== 'cancel' && cause !== 'close') error.value = errorMessage(cause)
  } finally {
    saving.value = false
  }
}
async function copy(value: string) {
  try {
    await copyText(value)
    ElMessage.success('已复制')
  } catch (cause) {
    error.value = errorMessage(cause)
  }
}
async function retry(job: CodeJob) {
  if (busy.value) return
  saving.value = true
  error.value = ''
  try {
    await retryCodeJob(pid(), job.id)
    await loadJobs()
  } catch (cause) {
    error.value = errorMessage(cause)
  } finally {
    saving.value = false
  }
}
async function search() {
  const current = serial
  error.value = ''
  try {
    const result = await findByCommit(sha.value.trim())
    if (current === serial) found.value = result
  } catch (cause) {
    if (current === serial) error.value = errorMessage(cause)
  }
}
function openImport() {
  imported.value = []
  importDialog.value = true
}
function finishImport() {
  importDialog.value = false
  void loadRecords()
}
const webhookURL = (repo: CodeRepository) => new URL(repo.webhookUrl || '/', globalThis.location.origin).href
const scopeName = (id: string | null) =>
  id ? subsystems.value.find((s) => s.id === id)?.name || '系统范围' : '项目公共'
const jobLabel = (status: string) =>
  ({
    QUEUED: '等待同步',
    RUNNING: '同步中',
    SUCCEEDED: '已同步',
    RETRY: '等待重试',
    FAILED: '同步失败',
    IGNORED: '已忽略',
  })[status] || status
watch(() => route.params.id, load, { immediate: true })
watch([onlyUnlinked, selectedBinding], () => {
  page.value = 1
  void loadRecords()
})
watch(tab, (value) => {
  if (value === 'sync') void loadJobs()
})
onBeforeUnmount(() => {
  serial++
  recordsSerial++
  unregister()
  repository.accessToken = ''
  secret.value = ''
})
</script>
<template>
  <section class="project-code">
    <RouterLink :to="`/projects/${route.params.id}`" class="back-link">← 返回项目概览</RouterLink>
    <div class="page-heading">
      <div>
        <h1>{{ projectName || '项目' }} · 代码关联</h1>
        <p class="muted">用分支和目录区分同一仓库中的不同项目与系统。</p>
      </div>
      <ElButton :disabled="busy" @click="load">刷新</ElButton>
    </div>
    <ProjectNavigation :project-id="pid()" />
    <ElAlert v-if="error" :title="error" type="error" :closable="false" show-icon />
    <ElSkeleton v-if="loading" :rows="6" animated />
    <template v-else-if="settings">
      <ElTabs v-model="tab">
        <ElTabPane label="代码记录" name="records">
          <div class="code-toolbar">
            <ElSelect v-model="selectedBinding" clearable placeholder="全部可见映射" aria-label="筛选代码映射"
              ><ElOption
                v-for="row in settings.bindings"
                :key="row.id"
                :value="row.id"
                :label="`${row.name} · ${scopeName(row.subsystemId)}`" /></ElSelect
            ><label>仅未关联工作项 <ElSwitch v-model="onlyUnlinked" /></label
            ><ElButton
              v-if="settings.canResolve && settings.bindings.some((row) => row.enabled)"
              :disabled="busy"
              @click="openImport"
              >按提交 / MR 补同步</ElButton
            >
          </div>
          <CodeReferenceCards :items="records" /><ElEmpty
            v-if="!records.length"
            description="暂无匹配的代码记录"
          />
          <ElPagination
            v-if="total > 20"
            v-model:current-page="page"
            :total="total"
            :page-size="20"
            layout="prev, pager, next"
            @current-change="loadRecords"
          />
          <p class="code-help">
            路径按 GitLab 返回的差异匹配。大变更可能受 GitLab 文件差异上限限制；合并请求与任务状态分别记录。
          </p>
          <div class="code-search">
            <h2>由提交查找工作项与评论</h2>
            <div class="code-search-input">
              <ElInput
                v-model="sha"
                aria-label="反查提交 SHA"
                placeholder="至少 7 位 SHA"
                @keyup.enter="search"
              /><ElButton @click="search">查找</ElButton>
            </div>
            <p v-if="found && !found.items.length" class="muted">没有找到你有权查看的已登记关联。</p>
            <p v-for="(item, index) in found?.items || []" :key="index">
              <RouterLink :to="item.sourceUrl"
                >#{{ item.item.workNumber }} {{ item.item.title
                }}{{ item.commentId ? ' · 查看评论' : '' }}</RouterLink
              ><span v-if="item.reference.kind === 'MANUAL'" class="muted"> · 手动填写 · 未核验</span>
              <span v-else class="muted">
                · {{ item.reference.repositoryName }} / {{ item.reference.branchName }}</span
              >
            </p>
            <ElAlert
              v-if="found?.truncated"
              title="结果较多，请使用更完整的 SHA 缩小范围。"
              type="info"
              :closable="false"
            />
          </div>
        </ElTabPane>
        <ElTabPane label="仓库与映射" name="mapping">
          <div class="code-section-heading">
            <div>
              <h2>项目代码范围</h2>
              <p class="muted">公共工作项选「项目公共」；属于系统的工作项需要该系统自己的映射。</p>
            </div>
            <ElButton v-if="settings.canManage" type="primary" :disabled="busy" @click="editMapping()"
              >添加映射</ElButton
            >
          </div>
          <ElEmpty v-if="!settings.bindings.length" description="尚未配置代码范围" />
          <article v-for="row in settings.bindings" :key="row.id" class="mapping-card">
            <div>
              <h3>{{ row.name }} <ElTag v-if="!row.enabled" size="small" type="info">已停用</ElTag></h3>
              <p>
                {{ scopeName(row.subsystemId) }} ·
                {{ settings.repositories.find((repo) => repo.id === row.repositoryId)?.name }}
              </p>
              <p>
                <code>{{ row.branchPattern }}</code> → <code>{{ row.directories.join('、') }}</code>
              </p>
            </div>
            <ElButton v-if="settings.canManage" :disabled="busy" @click="editMapping(row)">编辑映射</ElButton>
          </article>
          <div class="code-section-heading">
            <div>
              <h2>Git 仓库</h2>
              <p class="muted">直接填写 HTTPS 或 SSH 远程地址，再按项目设置分支和系统目录。</p>
            </div>
            <ElButton v-if="settings.canManageRepositories" :disabled="busy" @click="editRepository()"
              >添加仓库</ElButton
            >
          </div>
          <article v-for="repo in settings.repositories" :key="repo.id" class="repository-card">
            <div>
              <h3>
                {{ repo.name }} <ElTag v-if="!repo.enabled" size="small" type="info">已停用</ElTag
                ><ElTag v-if="!repo.projectAccess" size="small" type="warning">未授权当前项目</ElTag>
              </h3>
              <a :href="repo.webUrl" target="_blank" rel="noopener noreferrer">{{ repo.projectPath }} ↗</a>
              <p class="remote-address">{{ repo.remoteUrl }}</p>
              <p class="code-help">
                {{ repo.syncConfigured ? '已配置 GitLab 同步' : '地址已保存 · 尚未配置 GitLab 同步' }}
              </p>
              <p v-if="repo.webhookUrl && settings.canManageRepositories" class="code-help">
                Webhook：{{ webhookURL(repo) }}
                <ElButton text size="small" @click="copy(webhookURL(repo))">复制</ElButton>
              </p>
            </div>
            <div v-if="settings.canManageRepositories" class="repository-actions">
              <ElButton :disabled="busy" @click="editRepository(repo)">配置仓库</ElButton
              ><ElButton :disabled="busy" @click="access(repo)">{{
                repo.projectAccess ? '关闭本项目授权' : '授权当前项目'
              }}</ElButton
              ><ElButton v-if="repo.syncConfigured" text :disabled="busy" @click="rotate(repo)"
                >重置 Webhook Secret</ElButton
              >
            </div>
          </article>
          <p v-if="!settings.repositories.length" class="muted">
            {{
              settings.canManageRepositories
                ? '暂无仓库，点击“添加仓库”填写远程地址。'
                : '本项目尚未配置 Git 仓库。'
            }}
          </p>
        </ElTabPane>
        <ElTabPane v-if="settings.canManage" label="同步状态" name="sync"
          ><div class="code-section-heading">
            <p class="muted">显示当前项目映射分支的最近事件。修复连接或配置后可重试失败事件。</p>
            <ElButton :disabled="busy" @click="loadJobs">刷新状态</ElButton>
          </div>
          <ElEmpty v-if="!jobs.length" description="尚未收到匹配的 GitLab 事件" />
          <article v-for="job in jobs" :key="job.id" class="job-card">
            <div>
              <h3>
                {{ settings.repositories.find((repo) => repo.id === job.repositoryId)?.name }} ·
                {{ job.eventType === 'MR' ? '合并请求' : '推送' }}
                <ElTag
                  :type="job.status === 'FAILED' ? 'danger' : job.status === 'SUCCEEDED' ? 'success' : 'info'"
                  >{{ jobLabel(job.status) }}</ElTag
                >
              </h3>
              <p>
                {{ new Date(job.createdAt).toLocaleString('zh-CN') }} · 已处理 {{ job.processed }} /
                {{ job.total || '待读取' }} · 尝试 {{ job.attempts }} 次
              </p>
              <p v-if="job.lastError" class="job-error">{{ job.lastError }}</p>
            </div>
            <ElButton
              v-if="['FAILED', 'RETRY', 'IGNORED'].includes(job.status)"
              :disabled="busy"
              @click="retry(job)"
              >重试同步</ElButton
            >
          </article></ElTabPane
        >
      </ElTabs>
    </template>
    <ElDialog
      v-model="bindingDialog"
      :title="mapping.id ? '编辑代码映射' : '添加代码映射'"
      width="min(640px, 94vw)"
      :before-close="closeDialog"
      :close-on-click-modal="false"
      ><ElAlert v-if="dialogError" :title="dialogError" type="error" :closable="false" />
      <div class="code-form">
        <label
          >映射名称<ElInput
            v-model="mapping.name"
            :disabled="busy"
            placeholder="例如 学生端 / 客户 A" /></label
        ><label
          >仓库<ElSelect
            v-model="mapping.repositoryId"
            :disabled="busy || !!mapping.id"
            placeholder="选择已登记仓库"
            ><ElOption
              v-for="repo in settings?.repositories || []"
              :key="repo.id"
              :value="repo.id"
              :label="`${repo.name}${repo.projectAccess ? '' : '（保存时授权当前项目）'}`" /></ElSelect></label
        ><label
          >所属范围<ElSelect
            v-model="mapping.subsystemId"
            :disabled="busy || !!mapping.id"
            placeholder="选择系统或项目公共"
            ><ElOption value="PUBLIC" label="项目公共" /><ElOption
              v-for="sub in subsystems"
              :key="sub.id"
              :value="sub.id"
              :label="sub.name" /></ElSelect></label
        ><label
          >分支或分支前缀<ElInput
            v-model="mapping.branchPattern"
            :disabled="busy"
            placeholder="例如 main 或 release/customer-a/*" /></label
        ><label
          >系统目录（每行一个）<ElInput
            v-model="mapping.directoriesText"
            :disabled="busy"
            type="textarea"
            :rows="4"
            placeholder="例如 apps/student&#10;shared/common&#10;整个仓库请明确填写 ." /></label
        ><label v-if="mapping.id">启用映射<ElSwitch v-model="mapping.enabled" :disabled="busy" /></label>
      </div>
      <template #footer
        ><ElButton :disabled="busy" @click="closeDialog(() => (bindingDialog = false))">取消</ElButton
        ><ElButton type="primary" :loading="saving" @click="saveMapping">保存映射</ElButton></template
      ></ElDialog
    >
    <ElDialog
      v-model="repositoryDialog"
      :title="repository.id ? '配置 Git 仓库' : '添加 Git 仓库'"
      width="min(640px, 94vw)"
      :before-close="closeDialog"
      :close-on-click-modal="false"
      ><ElAlert v-if="dialogError" :title="dialogError" type="error" :closable="false" />
      <div class="code-form">
        <label
          >Git 远程仓库地址<ElInput
            v-model="repository.remoteUrl"
            :disabled="busy || repository.identityLocked"
            aria-label="Git 远程仓库地址"
            placeholder="https://gitlab.example.com/group/repository.git 或 git@host:group/repository.git"
            autocomplete="off"
        /></label>
        <label
          >仓库名称（选填）<ElInput
            v-model="repository.name"
            :disabled="busy"
            aria-label="仓库名称"
            placeholder="留空使用仓库名"
        /></label>
        <p class="code-help">保存地址后即可配置分支和系统目录。地址中不要包含密码或令牌。</p>
        <label
          >GitLab 访问令牌（选填）<ElInput
            v-model="repository.accessToken"
            :disabled="busy"
            type="password"
            show-password
            autocomplete="new-password"
            aria-label="GitLab 访问令牌"
            :placeholder="
              repository.syncConfigured
                ? '留空保留现有令牌'
                : '需要同步提交与 MR 时填写具有 read_api 权限的令牌'
            "
        /></label>
        <p class="code-help">填写令牌后会验证 GitLab 仓库并自动识别项目编号，令牌加密保存在服务端。</p>
        <details class="repository-advanced">
          <summary>高级连接设置</summary>
          <label
            >GitLab 实例地址<ElInput
              v-model="repository.baseUrl"
              :disabled="busy || repository.identityLocked"
              aria-label="GitLab 实例地址"
              placeholder="通常留空；自定义端口或路径时填写"
          /></label>
          <p class="code-help">默认从远程地址识别；SSH 地址默认使用同一主机的 HTTPS API。</p>
        </details>
        <label v-if="repository.id">启用仓库<ElSwitch v-model="repository.enabled" :disabled="busy" /></label>
      </div>
      <template #footer>
        <ElButton :disabled="busy" @click="closeDialog(() => (repositoryDialog = false))">取消</ElButton>
        <ElButton
          type="primary"
          :loading="saving"
          :disabled="!repository.remoteUrl.trim()"
          @click="saveRepo"
          >{{ repository.accessToken.trim() ? '验证并保存' : '保存仓库' }}</ElButton
        >
      </template>
    </ElDialog>
    <ElDialog
      :model-value="!!secret"
      title="配置 GitLab Webhook"
      width="min(620px, 94vw)"
      :close-on-click-modal="false"
      @update:model-value="secret = ''"
      ><p>
        将以下地址和 Secret 填入 GitLab 项目的 Webhook，勾选 Push 与 Merge Request。Secret 仅在本次显示。
      </p>
      <div class="code-form">
        <label
          >Webhook URL<ElInput :model-value="secretURL" readonly /><ElButton @click="copy(secretURL)"
            >复制 URL</ElButton
          ></label
        ><label
          >Secret Token<ElInput :model-value="secret" type="password" show-password readonly /><ElButton
            @click="copy(secret)"
            >复制 Secret</ElButton
          ></label
        >
      </div>
      <template #footer><ElButton @click="secret = ''">已保存到 GitLab</ElButton></template></ElDialog
    >
    <ElDialog
      v-model="importDialog"
      title="补同步提交或合并请求"
      width="min(740px, 94vw)"
      :close-on-click-modal="false"
      :before-close="
        (done) => {
          if (!resolving) done()
        }
      "
      ><label class="import-scope"
        >所属范围<ElSelect v-model="importScope" :disabled="resolving" @change="imported = []"
          ><ElOption value="PUBLIC" label="项目公共" /><ElOption
            v-for="sub in subsystems"
            :key="sub.id"
            :value="sub.id"
            :label="sub.name" /></ElSelect></label
      ><CodeReferencePicker
        v-if="importDialog"
        :key="importScope || 'public'"
        v-model="imported"
        :project-id="pid()"
        :subsystem-id="importScope === 'PUBLIC' ? null : importScope"
        expanded
        @busy="resolving = $event"
      />
      <p class="code-help">核验成功后登记到代码记录。可在工作项或评论中选择这些记录进行关联。</p>
      <template #footer
        ><ElButton :disabled="resolving" @click="finishImport">完成</ElButton></template
      ></ElDialog
    >
  </section>
</template>
<style scoped>
.remote-address {
  overflow-wrap: anywhere;
  color: var(--el-text-color-secondary);
}
.repository-advanced summary {
  cursor: pointer;
  margin-bottom: 12px;
}
.project-code {
  display: grid;
  gap: 20px;
}
.project-code h2 {
  font-size: 18px;
  margin: 0 0 8px;
}
.project-code h3 {
  font-size: 15px;
  margin: 0 0 9px;
  display: flex;
  align-items: center;
  gap: 10px;
  flex-wrap: wrap;
}
.code-toolbar {
  display: flex;
  align-items: center;
  gap: 18px;
  flex-wrap: wrap;
  margin: 12px 0 20px;
}
.code-toolbar > .el-select {
  width: 280px;
}
.code-toolbar label {
  display: flex;
  align-items: center;
  gap: 10px;
  font-size: 13px;
}
.code-help {
  font-size: 12px;
  color: #64748b;
  line-height: 1.8;
  overflow-wrap: anywhere;
}
.code-section-heading {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 18px;
  margin: 22px 0 16px;
}
.code-section-heading p {
  font-size: 13px;
  margin: 6px 0 0;
  line-height: 1.6;
}
.mapping-card,
.repository-card,
.job-card {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 20px;
  padding: 22px;
  border: 1px solid #e1e7ef;
  border-radius: 10px;
  background: #fff;
  margin-bottom: 14px;
  min-width: 0;
}
.mapping-card p,
.job-card p {
  font-size: 13px;
  color: #64748b;
  margin: 7px 0;
  overflow-wrap: anywhere;
}
.repository-card > div:first-child {
  min-width: 0;
}
.repository-card a {
  overflow-wrap: anywhere;
  font-size: 13px;
}
.repository-actions {
  display: flex;
  gap: 10px;
  align-items: center;
  flex-wrap: wrap;
  justify-content: flex-end;
  flex-shrink: 0;
  max-width: 320px;
}
.repository-actions .el-button {
  margin: 0;
}
.code-form {
  display: grid;
  gap: 18px;
  margin-top: 18px;
}
.code-form label,
.import-scope {
  display: grid;
  gap: 9px;
  font-size: 13px;
  color: #526174;
}
.code-form .el-select {
  width: 100%;
}
.code-form .el-button {
  justify-self: start;
}
.code-search {
  margin: 28px 0 10px;
  padding-top: 22px;
  border-top: 1px solid #e1e7ef;
  font-size: 13px;
}
.code-search-input {
  display: flex;
  gap: 10px;
  max-width: 650px;
}
.job-card .job-error {
  color: #b42318;
}
.project-code code {
  overflow-wrap: anywhere;
}
@media (max-width: 760px) {
  .mapping-card,
  .repository-card,
  .job-card {
    align-items: flex-start;
    flex-direction: column;
    padding: 18px;
  }
  .repository-actions {
    justify-content: flex-start;
    max-width: none;
  }
  .code-section-heading {
    align-items: flex-start;
    flex-wrap: wrap;
  }
  .code-toolbar > .el-select {
    width: 100%;
  }
}
</style>
