import {
  type GraphQLSchema,
  type GraphQLType,
  isEnumType,
  isInputObjectType,
  isListType,
  isNonNullType,
  isObjectType,
} from 'graphql'

function union(values: string[]) {
  return (
    values
      .sort()
      .map((value) => JSON.stringify(value))
      .join(' | ') || 'never'
  )
}
function value(type: GraphQLType): string {
  if (isNonNullType(type)) return value(type.ofType)
  if (isListType(type)) return `Array<${value(type.ofType)}>`
  if (isEnumType(type)) return union(type.getValues().map((v) => v.description ?? v.name))
  switch (type.name) {
    case 'Float':
    case 'Int':
      return 'number'
    case 'Boolean':
      return 'boolean'
    case 'JSON':
      return 'Record<string, unknown>'
    default:
      return 'string'
  }
}
function fields(schema: GraphQLSchema, name: string, nullable: boolean) {
  const type = schema.getType(name)
  if (!isInputObjectType(type) && !isObjectType(type)) return 'never'
  return `{ ${Object.entries(type.getFields())
    .map(([key, f]) => `${JSON.stringify(key)}: ${value(f.type)}${nullable ? ' | null' : ''}`)
    .sort()
    .join('; ')} }`
}

/** Only schema symbols enter generated declarations. No server URL or context. */
export function declarations(schema: GraphQLSchema) {
  const queries = schema.getQueryType()?.getFields() ?? {}
  const boards = Object.keys(queries)
    .filter((name) => name.startsWith('list_'))
    .sort()
    .map((name) => {
      const id = name.slice(5)
      const stage = schema.getType(`Stage_${id}`)
      if (!isEnumType(stage)) throw new Error(`Missing stage enum for ${id}`)
      const order = schema.getType(`Order_${id}`)
      const keys = isEnumType(order)
        ? order
            .getValues()
            .filter((v) => v.name.endsWith('_asc'))
            .map((v) => v.name.slice(0, -4))
        : []
      return `${JSON.stringify(id)}: {
 stage: ${value(stage)}
 order: ${union(keys)}
 fields: ${fields(schema, `Fields_${id}`, true)}
 create: ${fields(schema, `Create_${id}`, false)}
 edit: ${fields(schema, `Edit_${id}`, true)}
 }`
    })
  return `export {}
declare global {
 interface FlowNuxtTypes {
 boards: {
 ${boards.join('\n')}
 }
 }
}
`
}
