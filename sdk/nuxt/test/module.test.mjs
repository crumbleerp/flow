import assert from 'node:assert/strict'
import { execFileSync, spawn } from 'node:child_process'
import { once } from 'node:events'
import { readdirSync, readFileSync } from 'node:fs'
import { createServer } from 'node:net'
import test from 'node:test'
import { setTimeout as sleep } from 'node:timers/promises'
import { buildSchema } from 'graphql'
import { declarations } from '../dist/types.js'

test('type generation preserves raw YAML symbols and separates write fields', () => {
  const schema = buildSchema(`
 enum Stage_a { "new lead" Value_123 done }
 type Fields_a {title:String tags:[String!]! amount:Float}
 input Edit_a {title:String}
 type Query {list_a(stage:Stage_a,fields:Edit_a):Fields_a}
 `)
  const types = declarations(schema)
  assert.match(types, /"done" \| "new lead"/)
  assert.match(types, /edit: \{ "title": string \| null \}/)
  assert.match(types, /create: never/)
  assert.match(types, /Array<string>/)
})

const {
  FLOW_TEST_ENDPOINT: endpoint,
  FLOW_TEST_TOKEN: token,
  FLOW_TEST_READER: reader,
} = process.env
test('Nuxt production server scopes clients and generated declarations', {
  skip: !endpoint || !token || !reader,
  timeout: 180000,
}, async (t) => {
  const env = {
    ...process.env,
    NUXT_TELEMETRY_DISABLED: '1',
    FLOW_ENDPOINT: endpoint,
    FLOW_TYPE_TOKEN: token,
  }
  function run(...args) {
    execFileSync('pnpm', ['exec', ...args], { env, stdio: 'inherit' })
  }
  run('nuxt', 'prepare', 'test/fixture')
  run('tsc', '--noEmit', '-p', 'test/fixture/.nuxt/tsconfig.server.json')
  run('nuxt', 'build', 'test/fixture')
  for (const root of ['test/fixture/.nuxt', 'test/fixture/.output']) {
    for (const file of readdirSync(root, { recursive: true, withFileTypes: true })) {
      if (file.isFile() && /\.(m?js|ts|json|map)$/.test(file.name)) {
        assert.equal(
          readFileSync(`${file.parentPath}/${file.name}`).includes(token),
          false,
          'Type session leaked into build',
        )
      }
    }
  }
  const socket = createServer().listen(0, '127.0.0.1')
  await once(socket, 'listening')
  const { port } = socket.address()
  socket.close()
  await once(socket, 'close')
  const app = spawn(process.execPath, ['test/fixture/.output/server/index.mjs'], {
    env: {
      PATH: process.env.PATH,
      HOST: '127.0.0.1',
      PORT: String(port),
      NUXT_FLOW_ENDPOINT: endpoint,
    },
    stdio: 'inherit',
  })
  t.after(() => app.kill())
  const url = `http://127.0.0.1:${port}/api/sales`
  for (let i = 0; i < 100; i++) {
    if (await fetch(url).catch(() => null)) break
    await sleep(100)
  }
  assert.equal((await fetch(url)).status, 401)
  await Promise.all(
    [token, reader, reader, token].map(async (key) => {
      const res = await fetch(url, { headers: { Authorization: `Bearer ${key}` } })
      assert.equal(res.status, 200)
      const { canEdit } = await res.json()
      assert.equal(canEdit, key === token)
    }),
  )
})
