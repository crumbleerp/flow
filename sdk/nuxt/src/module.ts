import { createClient } from '@crumbleerp/flow'
import { addServerImports, addTypeTemplate, createResolver, defineNuxtModule } from '@nuxt/kit'
import type { NuxtModule } from '@nuxt/schema'
import { declarations } from './types.js'

export interface ModuleOptions {
  /** Private Flow GraphQL endpoint. */
  endpoint?: string
  /** Set to false to skip build-time discovery. Defaults to enabled when FLOW_TYPE_TOKEN is present. */
  types?: boolean
}

const flow: NuxtModule<ModuleOptions> = defineNuxtModule<ModuleOptions>({
  meta: { name: '@crumbleerp/flow-nuxt', configKey: 'flow', compatibility: { nuxt: '^4.0.0' } },
  async setup(options, nuxt) {
    const config = nuxt.options.runtimeConfig
    const current = config.flow as { endpoint?: string } | undefined
    config.flow = { endpoint: current?.endpoint || options.endpoint || '' }
    const endpoint = process.env.NUXT_FLOW_ENDPOINT || current?.endpoint || options.endpoint
    const { resolve } = createResolver(import.meta.url)
    addServerImports({ name: 'useFlow', from: resolve('./runtime.js') })
    const token = process.env.FLOW_TYPE_TOKEN
    if (options.types === false || (!token && options.types !== true)) return
    if (!token || !endpoint)
      throw new Error('Flow type discovery requires FLOW_TYPE_TOKEN and an endpoint')
    const schema = await createClient({ endpoint, token }).inspect()
    const source = declarations(schema)
    addTypeTemplate(
      { filename: 'types/flow.d.ts', write: true, getContents: () => source },
      { nitro: true },
    )
  },
})
export default flow
