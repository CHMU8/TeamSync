import { get, post, remove } from '../../shared/http'

export type AIAccessMode = 'read' | 'read-write'
export interface AIConnectionToken {
  id: string
  name: string
  tokenPrefix: string
  canWrite: boolean
  activeRole: string
  createdAt: string
  expiresAt: string
  lastUsedAt: string | null
  revokedAt: string | null
  status: 'ACTIVE' | 'EXPIRED' | 'REVOKED' | 'INVALIDATED'
}
export interface AIConnections {
  items: AIConnectionToken[]
  mcpPath: string
  publicUrl: string
}
export interface CreatedAIConnection {
  secret: string
  token: AIConnectionToken
}
export const listAIConnections = () => get<AIConnections>('/ai/tokens')
export const createAIConnection = (input: {
  name: string
  accessMode: AIAccessMode
  expiresInDays: number
}) => post<CreatedAIConnection>('/ai/tokens', input)
export const revokeAIConnection = (id: string) => remove(`/ai/tokens/${encodeURIComponent(id)}`)
