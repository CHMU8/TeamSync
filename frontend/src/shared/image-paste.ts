export function preferPastedImageFile(event: ClipboardEvent, target: HTMLElement): boolean {
  const clipboard = event.clipboardData
  if (!clipboard?.getData('text/html')) return false
  const images = Array.from(clipboard.files).filter((file) =>
    ['image/png', 'image/jpeg', 'image/webp'].includes(file.type),
  )
  if (!images.length) return false
  event.preventDefault()
  event.stopImmediatePropagation()
  const files = new DataTransfer()
  for (const file of images) files.items.add(file)
  target.dispatchEvent(new ClipboardEvent('paste', { bubbles: true, cancelable: true, clipboardData: files }))
  return true
}
