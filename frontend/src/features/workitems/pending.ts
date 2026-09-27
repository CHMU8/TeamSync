import type { WorkInput } from './api'

export interface PendingWorkFile {
  id: string
  file: File
  inline: boolean
  previewUrl: string | null
}

const richFields = [
  'description',
  'acceptanceCriteria',
  'stepsToReproduce',
  'expectedResult',
  'actualResult',
] as const

export function prepareWorkUpload(input: WorkInput, pending: PendingWorkFile[]) {
  const selected = pending.filter(
    (entry) =>
      !entry.inline ||
      (entry.previewUrl !== null && richFields.some((field) => input[field].includes(entry.previewUrl!))),
  )
  if (selected.length > 8 || selected.reduce((size, entry) => size + entry.file.size, 0) > 20 * 1024 * 1024)
    throw new Error('一次最多上传 8 个文件，合计不能超过 20 MiB')
  const item = { ...input }
  for (const field of richFields) {
    let value = item[field]
    for (const entry of selected) {
      if (entry.inline && entry.previewUrl)
        value = value.replaceAll(entry.previewUrl, `teamsync-pending:${entry.id}`)
    }
    if (value.includes('blob:') || /!\[[^\]]*\]\(\s*data:/i.test(value))
      throw new Error('正文中有尚未准备好的图片，请重新粘贴后提交')
    item[field] = value
  }
  return {
    item,
    files: selected.map(({ id, inline }) => ({ id, inline })),
    uploads: selected.map(({ file }) => file),
  }
}
