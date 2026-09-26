import { beforeEach, describe, expect, it, vi } from 'vitest'
import { ApiError, clearCsrf, get, post, put, remove } from './http'

const fetchMock = vi.fn<typeof fetch>()
const json = (data: unknown, status = 200) =>
  new Response(JSON.stringify(data), { status, headers: { 'Content-Type': 'application/json' } })
beforeEach(() => {
  clearCsrf()
  fetchMock.mockReset()
  vi.stubGlobal('fetch', fetchMock)
})

describe('API transport', () => {
  it('reads real envelopes without creating a CSRF session for GET', async () => {
    fetchMock.mockResolvedValueOnce(json({ data: { items: [], total: 0 } }))
    expect(await get('/projects')).toEqual({ items: [], total: 0 })
    expect(fetchMock).toHaveBeenCalledTimes(1)
    expect(fetchMock.mock.calls[0]?.[1]?.credentials).toBe('include')
  })
  it('fetches a CSRF token before writing and preserves the server header name', async () => {
    fetchMock.mockResolvedValueOnce(json({ data: { headerName: 'X-CSRF-TOKEN', token: 'token-a' } }))
    fetchMock.mockResolvedValueOnce(json({ data: { id: 'p1' } }))
    await post('/projects', { name: '项目' })
    expect(fetchMock.mock.calls[1]?.[1]?.headers).toMatchObject({ 'X-CSRF-TOKEN': 'token-a' })
    expect(fetchMock.mock.calls[1]?.[1]?.body).toBe(JSON.stringify({ name: '项目' }))
  })
  it('does not replay a write after an uncertain network failure', async () => {
    fetchMock.mockResolvedValueOnce(json({ data: { headerName: 'X-CSRF-TOKEN', token: 'token-a' } }))
    fetchMock.mockRejectedValueOnce(new TypeError('connection lost'))
    await expect(post('/projects', { name: '项目' })).rejects.toMatchObject({ code: 'NETWORK_ERROR' })
    expect(fetchMock).toHaveBeenCalledTimes(2)
  })
  it('invalidates cached CSRF after rejection and obtains a fresh token on the next explicit write', async () => {
    fetchMock.mockResolvedValueOnce(json({ data: { headerName: 'X-CSRF-TOKEN', token: 'old' } }))
    fetchMock.mockResolvedValueOnce(json({ code: 'ACCESS_DENIED', message: '请刷新' }, 403))
    await expect(post('/projects', {})).rejects.toBeInstanceOf(ApiError)
    fetchMock.mockResolvedValueOnce(json({ data: { headerName: 'X-CSRF-TOKEN', token: 'new' } }))
    fetchMock.mockResolvedValueOnce(new Response(null, { status: 204 }))
    await post('/auth/logout')
    expect(fetchMock.mock.calls[3]?.[1]?.headers).toMatchObject({ 'X-CSRF-TOKEN': 'new' })
  })
  it('encodes login form fields without treating them as JSON', async () => {
    fetchMock.mockResolvedValueOnce(json({ data: { headerName: 'X-CSRF-TOKEN', token: 't' } }))
    fetchMock.mockResolvedValueOnce(new Response(null, { status: 204 }))
    await post('/auth/login', new URLSearchParams({ username: 'alice', password: 'a&b=c' }))
    expect(fetchMock.mock.calls[1]?.[1]?.body).toBe('username=alice&password=a%26b%3Dc')
  })
  it('uses CSRF for member updates and removal', async () => {
    fetchMock.mockResolvedValueOnce(json({ data: { headerName: 'X-CSRF-TOKEN', token: 't' } }))
    fetchMock.mockResolvedValueOnce(json({ data: { roles: ['MANAGER'] } }))
    fetchMock.mockResolvedValueOnce(new Response(null, { status: 204 }))
    await put('/projects/p1/members/u1/roles', { roles: ['MANAGER'] })
    await remove('/projects/p1/members/u1')
    expect(fetchMock.mock.calls[1]?.[1]?.method).toBe('PUT')
    expect(fetchMock.mock.calls[2]?.[1]?.method).toBe('DELETE')
    expect(fetchMock.mock.calls[2]?.[1]?.headers).toMatchObject({ 'X-CSRF-TOKEN': 't' })
  })
  it('rejects malformed success payloads instead of falling back to demo data', async () => {
    fetchMock.mockResolvedValueOnce(json({ unexpected: [] }))
    await expect(get('/projects')).rejects.toMatchObject({ code: 'INVALID_RESPONSE' })
  })
})
