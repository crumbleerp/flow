import { files } from './resources.js'
import { FlowError, type Transport } from './transport.js'

type Fields = Record<string, unknown>
export type Board = {
  stage: string
  fields: Fields
  create: Fields
  edit: Fields
  order: string
}
export type Boards = Record<string, Board>
export type Key<T> = Extract<keyof T, string>
export type Position =
  | { before: string; after?: never; edge?: never }
  | { after: string; before?: never; edge?: never }
  | { edge: 'first' | 'last'; before?: never; after?: never }
export type Card<B extends Board = Board> = {
  id: string
  version: number
  stage: B['stage']
  placement: string
  position: string
  fields: B['fields']
  review?: {
    id: string
    wait: string
    waiting: boolean
    completed: boolean
    branches: { board: string; placement: string; outcome: string | null; reused: boolean }[]
  } | null
}
export type State = { id: string; version: number; status: 'active' | 'archived' | 'deleted' }
type Create<B extends Board> = {
  fields?: Partial<B['create']>
  stage?: B['stage']
  parent?: string
}
type Args = {
  stage?: string
  limit?: number
  where?: Record<string, Fields>
  orderBy?: string[]
  linked?: { record: string; kind: string }
}
const operators = {
  '==': 'eq',
  '!=': 'ne',
  '>': 'gt',
  '>=': 'gte',
  '<': 'lt',
  '<=': 'lte',
  contains: 'contains',
  startsWith: 'startsWith',
  exists: 'exists',
  in: 'in',
}
type Operator = keyof typeof operators
type Value<V, O> = O extends 'exists'
  ? boolean
  : O extends 'in'
    ? readonly NonNullable<V>[]
    : NonNullable<V>
export interface Collection<B extends Board> {
  where<K extends Key<B['fields']>, O extends Operator>(
    key: K,
    operator: O,
    value: Value<B['fields'][K], O>,
  ): Collection<B>
  orderBy(key: B['order'], direction?: 'asc' | 'desc'): Collection<B>
  stage(stage: B['stage']): Collection<B>
  limit(limit: number): Collection<B>
  linked(record: string, kind: string): Collection<B>
  get(): Promise<Card<B>[]>
  create(input?: Create<B>): Promise<Card<B>>
}
export function collection<B extends Board>(
  t: Transport,
  board: string,
  args: Args = {},
): Collection<B> {
  const next = (patch: Args) => collection<B>(t, board, { ...args, ...patch })
  return {
    where<K extends Key<B['fields']>, O extends Operator>(
      key: K,
      operator: O,
      value: Value<B['fields'][K], O>,
    ) {
      const op = operators[operator]
      if (!Object.hasOwn(operators, operator) || value == null)
        throw new FlowError('Invalid filter')
      const prev = args.where?.[key]
      if (prev && Object.hasOwn(prev, op)) throw new FlowError('Duplicate filter operator')
      return next({ where: { ...args.where, [key]: { ...prev, [op]: value } } })
    },
    orderBy(key: B['order'], direction: 'asc' | 'desc' = 'asc') {
      return next({ orderBy: [...(args.orderBy ?? []), `${key}_${direction}`] })
    },
    stage(stage: B['stage']) {
      return next({ stage })
    },
    limit(limit: number) {
      if (!Number.isInteger(limit) || limit < 1 || limit > 1000)
        throw new FlowError('Expected limit 1–1000')
      return next({ limit })
    },
    linked(record: string, kind: string) {
      return next({ linked: { record, kind } })
    },
    get: () => t.call<Card<B>[]>('query', `list_${board}`, args),
    create: (input: Create<B> = {}) => t.call<Card<B>>('mutation', `create_${board}`, input),
  }
}

export function record<S extends Boards>(t: Transport, id: string, version?: number) {
  function expected() {
    if (!version || version < 1) throw new FlowError('Provide the current version for writes')
    return { id, version }
  }
  function lifecycle(action: string) {
    return t.call<State>('mutation', action, expected())
  }
  return {
    pipeline<K extends Key<S>>(board: K) {
      function move(stage?: S[K]['stage'], options?: { position?: Position }) {
        return t.call<Card<S[K]>>('mutation', `move_${board}`, {
          ...expected(),
          stage,
          ...options?.position,
        })
      }
      return {
        get: () => t.call<Card<S[K]>>('query', `get_${board}`, { id }),
        edit: (fields: Partial<S[K]['edit']>) =>
          t.call<Card<S[K]>>('mutation', `edit_${board}`, { ...expected(), fields }),
        attach: (stage: S[K]['stage']) =>
          t.call<Card<S[K]>>('mutation', `attach_${board}`, { ...expected(), stage }),
        move,
        before: (before: string) => move(undefined, { position: { before } }),
        after: (after: string) => move(undefined, { position: { after } }),
      }
    },
    archive: () => lifecycle('archive'),
    restore: () => lifecycle('restore'),
    delete: () => lifecycle('delete'),
    attachments: files(t, id),
    relations: (args: { kind?: string; after?: string; limit?: number } = {}) =>
      t.call<Relation[]>('query', 'relations', { record: id, ...args }),
    link: (kind: string, target: string) =>
      t.call<Relation>('mutation', 'link', { source: id, kind, target }),
  }
}
export type Relation = { id: string; source: string; kind: string; target: string }
