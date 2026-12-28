import { type Boards, type Client, createClient } from '@crumbleerp/flow'
import { createError, getRequestHeader, type H3Event } from 'h3'
import { useRuntimeConfig } from '#imports'

declare global {
  interface FlowNuxtTypes {}
}
type Schema = FlowNuxtTypes extends { boards: infer S extends Boards } ? S : Boards

const clients = new WeakMap<H3Event, { token: string; client: Client<Schema> }>()

/** Only reuse a client for the same H3 event and user session. */
export function useFlow(event: H3Event, session?: string): Client<Schema> {
  const endpoint = useRuntimeConfig(event).flow.endpoint
  if (!endpoint) throw createError({ statusCode: 500, statusMessage: 'Flow endpoint missing' })
  const token =
    session ?? /^Bearer\s+(\S+)$/i.exec(getRequestHeader(event, 'authorization') ?? '')?.[1]
  if (!token) throw createError({ statusCode: 401, statusMessage: 'Flow session required' })
  const cached = clients.get(event)
  if (cached?.token === token) return cached.client
  const client = createClient<Schema>({ endpoint, token })
  clients.set(event, { token, client })
  return client
}
