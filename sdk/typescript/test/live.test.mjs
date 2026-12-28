import assert from 'node:assert/strict'
import test from 'node:test'
import { createClient } from '../dist/index.js'

const {
  FLOW_TEST_ENDPOINT: endpoint,
  FLOW_TEST_TOKEN: token,
  FLOW_TEST_READER: reader,
} = process.env
test('Flow sales lifecycle, subscriptions, relations and permissions', {
  skip: !token || !reader || !endpoint,
  timeout: 15000,
}, async () => {
  const flow = createClient({ endpoint, token })
  const list = flow.records('sales')
  const root = await list.create({ fields: { name: crypto.randomUUID(), amount: 2 } })
  let resolve
  const ready = new Promise((r) => {
    resolve = r
  })
  const sub = await flow.on('stage.*', { board: 'sales', record: root.id }, (event) =>
    resolve(event),
  )
  try {
    const card = flow.record(root.id, root.version).pipeline('sales')
    const moved = await card.move('processing')
    const first = await Promise.race([ready, sub.done])
    assert.equal(first.record, root.id)
    assert.equal(moved.stage, 'processing')
    await assert.rejects(card.edit({ name: 'stale' }), { code: 'CONFLICT' })
    const changed = await flow
      .record(root.id, moved.version)
      .pipeline('sales')
      .edit({ amount: 0, email: null })
    assert.equal(changed.fields.amount, 0)
    assert.equal(changed.fields.email, null)
    const page = await list
      .where('name', '==', root.fields.name)
      .stage('processing')
      .orderBy('name')
      .limit(1)
      .get()
    assert.equal(page[0].id, root.id)
    const child = await list.create({ parent: root.id, fields: { name: 'child' } })
    assert.equal((await list.linked(root.id, 'children').get())[0].id, child.id)
    const [link] = await flow.record(root.id).relations({ kind: 'children' })
    await flow.unlink(link.id)
    const msg = await flow.comments.create({ scope: { type: 'record', id: root.id } }, [
      { type: 'text', text: '👋' },
    ])
    assert.equal((await flow.comments.react(msg.id, '👍')).reactions[0].mine, true)
    const read = createClient({ endpoint, token: reader })
    await assert.rejects(read.records('sales').where('amount', '>=', 1).get(), {
      code: 'INVALID_INPUT',
    })
    await assert.rejects(read.records('sales').create(), { code: 'UNAVAILABLE' })
    const events = await flow.events('stage.*', { after: first.cursor, record: root.id })
    assert.ok(events.length)
    const archived = await flow.record(root.id, changed.version).archive()
    const restored = await flow.record(root.id, archived.version).restore()
    await flow.record(root.id, restored.version).delete()
  } finally {
    sub.close()
    await sub.done
  }
})
