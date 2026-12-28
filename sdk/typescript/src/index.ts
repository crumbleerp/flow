import { events } from './events.js'
import { type Boards, collection, type Key, type Relation, record } from './records.js'
import { attachments, comments } from './resources.js'
import { type Options, Transport } from './transport.js'

export type { Filter, FlowEvent, Subscription } from './events.js'
export type { Board, Boards, Card, Position, Relation, State } from './records.js'
export type { Attachment, Message, Part, Scope } from './resources.js'
export { FlowError, type Options } from './transport.js'

export type Login = {
  external: string
  profile?: {
    name?: string | null
    avatar?: string | null
    metadata?: Record<string, unknown> | null
  }
  scope?: string[]
  assign?: string[]
  ttl?: number
}
export type Session = { subject: string; secret: string; expires: string }

/** Create one client per endpoint and session. Introspection is lazy and shared only inside this client. */
export function createClient<S extends Boards = Boards>(options: Options) {
  const t = new Transport({ ...options })
  return {
    /** Server only. Exchange an issuer credential for a user session. TTL is in seconds. */
    login: (input: Login) => t.call<Session>('mutation', 'login', input),
    inspect: (refresh = false) => t.inspect(refresh),
    request: <T = unknown>(query: string, variables?: Record<string, unknown>) =>
      t.request<T>(query, variables),
    records: <K extends Key<S>>(board: K) => collection<S[K]>(t, board),
    record: (id: string, version?: number) => record<S>(t, id, version),
    unlink: (id: string) => t.call<Relation>('mutation', 'unlink', { id }),
    comments: comments(t),
    attachments: attachments(t),
    ...events(t),
  }
}
export type Client<S extends Boards = Boards> = ReturnType<typeof createClient<S>>
