export default defineEventHandler(async (event) => {
  const flow = useFlow(event)
  if (flow !== useFlow(event)) throw new Error('Client was not reused')
  const sales = flow.records('sales')
  const page = await sales.stage('queue').limit(1).get()
  return {
    page,
    canEdit: Boolean((await flow.inspect()).getMutationType()?.getFields().edit_sales),
  }
})
