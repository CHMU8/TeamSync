import { afterEach, describe, expect, it, vi } from 'vitest'
import { preferPastedImageFile } from './image-paste'

class ClipboardFiles {
  files: File[] = []
  items = { add: (file: File) => this.files.push(file) }
  constructor(private html = '') {}
  getData(type: string) {
    return type === 'text/html' ? this.html : ''
  }
}

class PasteEvent extends Event {
  readonly clipboardData: ClipboardFiles
  constructor(
    type: string,
    init: { clipboardData: ClipboardFiles; bubbles?: boolean; cancelable?: boolean },
  ) {
    super(type, init)
    this.clipboardData = init.clipboardData
  }
}

afterEach(() => vi.unstubAllGlobals())

describe('剪贴板图片', () => {
  it('同时包含 HTML 和图片文件时优先交给图片上传流程', () => {
    vi.stubGlobal('DataTransfer', ClipboardFiles)
    vi.stubGlobal('ClipboardEvent', PasteEvent)
    const target = document.createElement('div')
    const received: ClipboardFiles[] = []
    target.addEventListener(
      'paste',
      (event) => {
        preferPastedImageFile(event as ClipboardEvent, target)
      },
      true,
    )
    target.addEventListener('paste', (event) => {
      received.push((event as unknown as PasteEvent).clipboardData)
    })
    const original = new ClipboardFiles('<img src="https://example.org/copied.png">')
    const file = new File(['png'], 'copied.png', { type: 'image/png' })
    original.files.push(file)

    const event = new PasteEvent('paste', { clipboardData: original, bubbles: true, cancelable: true })
    target.dispatchEvent(event)

    expect(event.defaultPrevented).toBe(true)
    expect(received).toHaveLength(1)
    expect(received[0]?.files).toEqual([file])
    expect(received[0]?.getData('text/html')).toBe('')
  })

  it('纯 Markdown 和没有图片文件的 HTML 保留常规粘贴流程', () => {
    const target = document.createElement('div')
    const plain = new PasteEvent('paste', { clipboardData: new ClipboardFiles() })
    const html = new PasteEvent('paste', {
      clipboardData: new ClipboardFiles('<strong>文字</strong>'),
    })
    expect(preferPastedImageFile(plain as unknown as ClipboardEvent, target)).toBe(false)
    expect(preferPastedImageFile(html as unknown as ClipboardEvent, target)).toBe(false)
    expect(plain.defaultPrevented).toBe(false)
    expect(html.defaultPrevented).toBe(false)
  })
})
