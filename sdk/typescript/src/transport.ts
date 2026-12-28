import {
  buildClientSchema,
  type GraphQLInputType,
  type GraphQLOutputType,
  type GraphQLSchema,
  getIntrospectionQuery,
  type IntrospectionQuery,
  isEnumType,
  isInputObjectType,
  isListType,
  isNonNullType,
  isObjectType,
} from 'graphql'

export type Options = {
  endpoint: string
  /** One user session per client. Do not reuse across identities. */
  token: string
  fetch?: typeof fetch
}
type Issue = { message: string; extensions?: { code?: string } }
export class FlowError extends Error {
  constructor(
    message: string,
    readonly code = 'INVALID_INPUT',
    readonly status?: number,
    readonly errors: Issue[] = [],
  ) {
    super(message)
    this.name = 'FlowError'
  }
}
type Data = Record<string, unknown>
export function result<T>(body: { data?: T; errors?: Issue[] }, status: number): T {
  const error = body.errors?.[0]
  if (error || !body.data || status >= 400)
    throw new FlowError(
      error?.message ?? 'Flow request failed',
      error?.extensions?.code ?? (status === 401 ? 'UNAUTHENTICATED' : 'GRAPHQL_ERROR'),
      status,
      body.errors,
    )
  return body.data
}

function encode(type: GraphQLInputType, value: unknown, path: string): unknown {
  if (isNonNullType(type)) {
    if (value == null) throw new FlowError(`Missing ${path}`)
    return encode(type.ofType, value, path)
  }
  if (value === null) return null
  if (isListType(type)) {
    if (!Array.isArray(value)) throw new FlowError(`Expected array at ${path}`)
    return value.map((item, i) => encode(type.ofType, item, `${path}[${i}]`))
  }
  if (isInputObjectType(type)) {
    if (!value || typeof value !== 'object' || Array.isArray(value))
      throw new FlowError(`Expected object at ${path}`)
    const fields = type.getFields()
    return argumentsFor(Object.values(fields), value as Data, path)
  }
  if (isEnumType(type)) {
    const option = type
      .getValues()
      .find((v) => (type.name.startsWith('Order_') ? v.name : (v.description ?? v.name)) === value)
    if (!option) throw new FlowError(`Invalid ${type.name} at ${path}`)
    return option.name
  }
  if (type.name === 'JSON') {
    if (!value || typeof value !== 'object' || Array.isArray(value))
      throw new FlowError(`Expected object at ${path}`)
    return value
  }
  if (type.name === 'ID' && typeof value !== 'string') throw new FlowError(`Expected ID at ${path}`)
  try {
    return type.parseValue(value)
  } catch {
    throw new FlowError(`Invalid ${type.name} at ${path}`)
  }
}

function argumentsFor(
  fields: readonly { name: string; type: GraphQLInputType }[],
  input: Data,
  path: string,
): Data {
  const out: Data = Object.create(null)
  for (const name of Object.keys(input)) {
    if (input[name] !== undefined && !fields.some((f) => f.name === name))
      throw new FlowError(`Unknown ${path}.${name}`)
  }
  for (const { name, type } of fields) {
    const value = Object.hasOwn(input, name) ? input[name] : undefined
    if (value !== undefined || isNonNullType(type))
      out[name] = encode(type, value, `${path}.${name}`)
  }
  return out
}

function selection(type: GraphQLOutputType): string {
  if (isNonNullType(type) || isListType(type)) return selection(type.ofType)
  if (!isObjectType(type)) return ''
  const names = Object.values(type.getFields()).filter((f) => !f.args.length)
  return `{${names.map((f) => f.name + selection(f.type)).join(' ')}}`
}

function decode(type: GraphQLOutputType, value: unknown): unknown {
  if (value == null) return value
  if (isNonNullType(type)) return decode(type.ofType, value)
  if (isListType(type)) return (value as unknown[]).map((v) => decode(type.ofType, v))
  if (isEnumType(type)) return type.getValues().find((v) => v.name === value)?.description ?? value
  if (isObjectType(type)) {
    const fields = type.getFields()
    return Object.fromEntries(
      Object.entries(value as Data).map(([key, v]) => {
        const field = fields[key]
        return [key, field ? decode(field.type, v) : v]
      }),
    )
  }
  return value
}

export type Operation = 'query' | 'mutation' | 'subscription'
export class Transport {
  private schema?: Promise<GraphQLSchema>
  private readonly send: typeof fetch
  constructor(private readonly options: Options) {
    if (!options.token?.trim()) throw new FlowError('Session token required', 'UNAUTHENTICATED')
    this.send = options.fetch ?? globalThis.fetch
  }
  private async post(query: string, variables: Data, signal?: AbortSignal) {
    const response = await this.send(this.options.endpoint, {
      method: 'POST',
      redirect: 'error',
      cache: 'no-store',
      signal,
      headers: {
        Authorization: `Bearer ${this.options.token}`,
        'Content-Type': 'application/json',
        Accept: signal ? 'text/event-stream' : 'application/json',
      },
      body: JSON.stringify({ query, variables }),
    })
    if (!response.ok) {
      const body = await response.json().catch(() => ({}))
      result(body, response.status)
    }
    return response
  }
  async request<T>(query: string, variables: Data = {}): Promise<T> {
    const res = await this.post(query, variables)
    return result<T>(await res.json(), res.status)
  }
  inspect(refresh = false): Promise<GraphQLSchema> {
    if (refresh || !this.schema) {
      const next = this.request<IntrospectionQuery>(getIntrospectionQuery()).then((data) =>
        buildClientSchema(data),
      )
      this.schema = next
      next.catch(() => {
        if (this.schema === next) this.schema = undefined
      })
    }
    return this.schema
  }
  private async prepare(op: Operation, name: string, values: Data) {
    const schema = await this.inspect()
    const root =
      op === 'query'
        ? schema.getQueryType()
        : op === 'mutation'
          ? schema.getMutationType()
          : schema.getSubscriptionType()
    const field = root?.getFields()[name]
    if (!field) throw new FlowError(`Unavailable operation ${name}`, 'UNAVAILABLE')
    const variables = argumentsFor(field.args, values, name)
    const params = field.args.filter((f) => f.name in variables)
    const group = (items: string[]) => (items.length ? `(${items.join(',')})` : '')
    const defs = group(params.map((f) => `$${f.name}:${f.type}`))
    const args = group(params.map((f) => `${f.name}:$${f.name}`))
    return {
      query: `${op} Flow${defs}{value:${field.name}${args}${selection(field.type)}}`,
      variables,
      type: field.type,
    }
  }
  async call<T>(op: 'query' | 'mutation', name: string, values: Data): Promise<T> {
    const { query, variables, type } = await this.prepare(op, name, values)
    const data = await this.request<Data>(query, variables)
    return decode(type, data.value) as T
  }
  async stream(values: Data, signal: AbortSignal) {
    const { query, variables } = await this.prepare('subscription', 'events', values)
    const res = await this.post(query, variables, signal)
    if (!res.body || !res.headers.get('content-type')?.startsWith('text/event-stream'))
      throw new FlowError('Expected an event stream', 'STREAM_ERROR')
    return res.body
  }
}
