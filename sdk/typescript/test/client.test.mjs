import assert from 'node:assert/strict'
import test from 'node:test'
import { buildSchema, introspectionFromSchema } from 'graphql'
import { createClient, FlowError } from '../dist/index.js'

const schema = buildSchema(`
 enum Stage {queue processing}
 type Fields {amount:Float,visible:Boolean}
 type Card {fields:Fields,stage:Stage}
 input Amount {gte:Float}
 input Where {amount:Amount}
 type Query {list_sales(stage:Stage,where:Where,limit:Int):[Card!]!}
`)
test('session-local introspection, immutable builder and validation', async () => {
  const requests = []
  const flow = createClient({
    endpoint: 'https://example.test/graphql',
    token: 'reader',
    fetch: async (_, init) => {
      assert.equal(init.headers.Authorization, 'Bearer reader')
      const { query, variables } = JSON.parse(init.body)
      requests.push(variables)
      return Response.json({
        data: query.includes('__schema') ? introspectionFromSchema(schema) : { value: [] },
      })
    },
  })
  const list = flow.records('sales')
  await Promise.all([list.where('amount', '>=', 5).limit(2).get(), list.get()])
  assert.deepEqual(requests, [{}, { where: { amount: { gte: 5 } }, limit: 2 }, {}])
  for (const bad of [
    list.stage('other'),
    list.where('amount', '>=', 'bad'),
    list.where('secret', '==', 2),
    flow.records('unknown'),
  ]) {
    await assert.rejects(bad.get(), FlowError)
  }
  await assert.rejects(list.create(), { code: 'UNAVAILABLE' })
  assert.equal(requests.length, 3)
  await flow.inspect(true)
  assert.equal(requests.length, 4)
})

test('retry failed discovery and surface GraphQL errors', async () => {
  let n = 0
  const client = createClient({
    endpoint: 'https://example.test/graphql',
    token: 'reader',
    fetch: async () => {
      n++
      if (n === 1) return Response.json({ errors: [{ message: 'unauthorized' }] }, { status: 401 })
      if (n === 2) return Response.json({ data: introspectionFromSchema(schema) })
      return Response.json({ errors: [{ message: 'stale', extensions: { code: 'CONFLICT' } }] })
    },
  })
  await assert.rejects(client.inspect(), { code: 'UNAUTHENTICATED' })
  await assert.rejects(client.records('sales').get(), { code: 'CONFLICT' })
})

test('issuer login uses variables and preserves empty scope', async () => {
  const issuer = buildSchema(`
    scalar JSON
    type Query {revision: ID!}
    type Session {subject: ID!, secret: String!, expires: String!}
    type Mutation {login(external:String!, profile:JSON, scope:[String!], ttl:Int):Session!}
  `)
  const input = { external: '42', profile: { name: 'Ada' }, scope: [], ttl: 900 }
  const session = { subject: 'id', secret: 'test', expires: '2030-01-01T00:00:00Z' }
  const client = createClient({
    endpoint: 'https://example.test/graphql',
    token: 'issuer',
    fetch: async (_, init) => {
      const { query, variables } = JSON.parse(init.body)
      if (query.includes('__schema'))
        return Response.json({ data: introspectionFromSchema(issuer) })
      assert.deepEqual(variables, input)
      return Response.json({ data: { value: session } })
    },
  })
  assert.deepEqual(await client.login(input), session)
})
