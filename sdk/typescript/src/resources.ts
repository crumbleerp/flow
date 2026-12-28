import { FlowError, type Transport } from './transport.js'

type Page = { after?: string; limit?: number }
export type Scope = { type: 'instance' } | { type: 'record' | 'placement' | 'service'; id: string }
type Target = { scope: Scope; parent?: never } | { parent: string; scope?: never }
export type Part =
  | { type: 'text'; text: string }
  | { type: 'mention'; identity: string }
  | { type: 'image' | 'video' | 'audio' | 'file'; attachment: string }
export type Message = {
  id: string
  root: string
  parent: string | null
  scope: Scope
  actor: string
  created: string
  version: number
  pinned: boolean
  resolved: boolean
  deleted: boolean
  replies: number
  reactions: { symbol: string; count: number; mine: boolean }[]
  content: Part[]
}
export type Attachment = { id: string; type: string; size: number; name: string; author: string }
type Ticket = { id: string; url: string }
type Owner = Scope | { type: 'card'; id: string }
export function attachments(t: Transport) {
  const upload = (scope: Owner, meta: Pick<Attachment, 'name' | 'size' | 'type'>) =>
    t.call<Ticket>('mutation', 'upload', { scope, ...meta })
  const confirm = (id: string) => t.call<Attachment>('mutation', 'confirm', { id })
  return {
    upload,
    confirm,
    async create(scope: Owner, file: File) {
      const { name, size } = file
      const type = file.type || 'application/octet-stream'
      const ticket = await upload(scope, { name, size, type })
      // The storage endpoint never receives Flow's session header.
      const res = await fetch(ticket.url, {
        method: 'PUT',
        body: file,
        headers: { 'Content-Type': type },
        credentials: 'omit',
        redirect: 'error',
      })
      if (!res.ok) throw new FlowError('Upload failed', 'UPLOAD_FAILED', res.status)
      return confirm(ticket.id)
    },
    get: (id: string) => t.call<Attachment>('query', 'file', { id }),
    download: (id: string) => t.call<Ticket>('query', 'download', { id }),
    delete: (id: string) => t.call<string>('mutation', 'deleteFile', { id }),
  }
}
export function files(t: Transport, record: string) {
  const api = attachments(t)
  return {
    create: (file: File) => api.create({ type: 'card', id: record }, file),
    get: (page: Page = {}) => t.call<Attachment[]>('query', 'files', { record, ...page }),
    download: api.download,
    delete: api.delete,
  }
}
export function comments(t: Transport) {
  return {
    get: (page: Page & Target) => t.call<Message[]>('query', 'comments', page),
    create: (target: Target, content: Part[]) =>
      t.call<Message>('mutation', 'post', { ...target, content }),
    edit: (id: string, version: number, content: Part[]) =>
      t.call<Message>('mutation', 'editComment', { id, version, content }),
    delete: (id: string, version: number) =>
      t.call<Message>('mutation', 'deleteComment', { id, version }),
    pin: (id: string, value = true) => t.call<Message>('mutation', 'pin', { id, value }),
    resolve: (id: string, value = true) => t.call<Message>('mutation', 'resolve', { id, value }),
    react: (id: string, symbol: string, value = true) =>
      t.call<Message>('mutation', 'react', { id, symbol, value }),
  }
}
