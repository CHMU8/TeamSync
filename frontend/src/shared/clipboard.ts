// The internal HTTP deployment may not have the asynchronous Clipboard API.
// Keep the fallback inside the user's click and remove its temporary field.
export async function copyText(text: string): Promise<void> {
  if (navigator.clipboard?.writeText) {
    try {
      await navigator.clipboard.writeText(text)
      return
    } catch {
      // Fall through when clipboard permissions or the secure context deny it.
    }
  }
  const previous = document.activeElement
  const field = document.createElement('textarea')
  field.value = text
  field.setAttribute('readonly', '')
  field.style.cssText = 'position:fixed;left:-9999px;top:0;opacity:0'
  document.body.append(field)
  try {
    field.select()
    if (!document.execCommand?.('copy')) throw new Error('复制失败，请手动选择并复制内容')
  } finally {
    field.value = ''
    field.remove()
    if (previous instanceof HTMLElement) previous.focus()
  }
}
