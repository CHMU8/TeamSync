import { afterEach, describe, expect, it, vi } from 'vitest'
import { randomUuid } from './uuid'

const secureRandom = globalThis.crypto.getRandomValues.bind(globalThis.crypto)
const uuidV4 = /^[0-9a-f]{8}-[0-9a-f]{4}-4[0-9a-f]{3}-[89ab][0-9a-f]{3}-[0-9a-f]{12}$/
afterEach(() => vi.unstubAllGlobals())

describe('兼容内网 HTTP 的 UUID', () => {
  it('浏览器提供 randomUUID 时使用原生实现', () => {
    const native = vi.fn(() => 'b22a92cf-a19e-4fa1-8f34-51d833c4ab01')
    vi.stubGlobal('crypto', { randomUUID: native, getRandomValues: secureRandom })
    expect(randomUuid()).toBe('b22a92cf-a19e-4fa1-8f34-51d833c4ab01')
    expect(native).toHaveBeenCalledOnce()
  })

  it('缺少 randomUUID 时保留随机字节并正确设置 UUID v4 版本和变体', () => {
    vi.stubGlobal('crypto', {
      getRandomValues: (bytes: Uint8Array) => {
        bytes.set([
          0x00, 0x11, 0x22, 0x33, 0x44, 0x55, 0x66, 0x77, 0xc8, 0x99, 0xaa, 0xbb, 0xcc, 0xdd, 0xee, 0xff,
        ])
        return bytes
      },
    })
    expect(randomUuid()).toBe('00112233-4455-4677-8899-aabbccddeeff')
  })

  it('HTTP 回退路径为连续请求生成各自独立的安全随机编号', () => {
    vi.stubGlobal('crypto', { getRandomValues: secureRandom })
    const ids = Array.from({ length: 100 }, randomUuid)
    expect(ids.every((id) => uuidV4.test(id))).toBe(true)
    expect(new Set(ids).size).toBe(ids.length)
  })

  it('缺少安全随机数接口时不退化为弱随机编号', () => {
    vi.stubGlobal('crypto', undefined)
    expect(() => randomUuid()).toThrow('当前浏览器不支持安全随机数生成')
  })
})
