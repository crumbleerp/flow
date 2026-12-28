import { FlowError, result, type Transport } from './transport.js'

export type Filter = {
  after?: string
  board?: string
  record?: string
  placement?: string
  visit?: string
  field?: string
  stage?: string
}
export type FlowEvent = {
  id: string
  cursor: string
  name: string
  operation: string
  ordinal: number
  actor: string
  created: string
  payload: Record<string, unknown>
  version: number | null
} & Record<
  'record' | 'board' | 'placement' | 'stage' | 'visit' | 'attachment' | 'comment' | 'relation',
  string | null
>
type Handler = (event: FlowEvent) => void | Promise<void>
export type Subscription = { close: () => void; done: Promise<void> }
async function read(body: ReadableStream<Uint8Array>, handler: Handler, signal: AbortSignal) {
  const reader = body.getReader()
  const decoder = new TextDecoder()
  let pending = ''
  try {
    while (!signal.aborted) {
      const chunk = await reader.read()
      if (chunk.done) throw new FlowError('Stream disconnected', 'STREAM_ERROR')
      pending += decoder.decode(chunk.value, { stream: true })
      const frames = pending.split(/\r?\n\r?\n/)
      pending = frames.pop() ?? ''
      for (const frame of frames) {
        if (signal.aborted || frame.startsWith('event: complete')) return
        const data = frame
          .split(/\r?\n/)
          .filter((line) => line.startsWith('data:'))
          .map((line) => line.slice(5))
          .join('\n')
        if (data) await handler(result<{ value: FlowEvent }>(JSON.parse(data), 200).value)
      }
    }
  } catch (err) {
    if (!signal.aborted) throw err
  } finally {
    await reader.cancel().catch(() => {})
  }
}
export function events(t: Transport) {
  async function on(
    name: string,
    filter: Filter | Handler,
    handler?: Handler,
  ): Promise<Subscription> {
    const callback = typeof filter === 'function' ? filter : handler
    if (!callback) throw new FlowError('Missing event handler')
    const controller = new AbortController()
    const body = await t.stream(
      { ...(typeof filter === 'function' ? {} : filter), name },
      controller.signal,
    )
    return { close: () => controller.abort(), done: read(body, callback, controller.signal) }
  }
  return {
    on,
    events: (name = '*', filter: Filter & { limit?: number } = {}) =>
      t.call<FlowEvent[]>('query', 'events', { name, ...filter }),
  }
}
