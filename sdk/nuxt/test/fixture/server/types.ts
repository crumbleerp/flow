import type { H3Event } from 'h3'
export function contract(event: H3Event) {
  const flow = useFlow(event)
  const sales = flow.records('sales')
  const query = sales.where('amount', '>=', 1).orderBy('name').limit(5)
  query.stage('queue')
  // @ts-expect-error board not declared
  flow.records('missing')
  // @ts-expect-error invalid stage after chaining
  query.stage('unknown')
  // @ts-expect-error unknown field
  query.where('salary', '==', 100)
  // @ts-expect-error scalar mismatch
  query.where('amount', '>=', 'x')
  // @ts-expect-error invalid enum literal
  query.where('status', '==', 'accepted')
  // @ts-expect-error managed fields are not editable
  flow.record('id', 1).pipeline('sales').edit({ status: 'won' })
  // @ts-expect-error invalid move stage
  flow.record('id', 1).pipeline('sales').move('won')
  // @ts-expect-error not selectable
  query.get().then((rows) => rows[0]?.fields.salary)
}
