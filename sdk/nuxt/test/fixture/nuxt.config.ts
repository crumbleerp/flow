export default defineNuxtConfig({
  compatibilityDate: '2025-01-01',
  devtools: { enabled: false },
  modules: ['../../dist/module.js'],
  flow: { endpoint: process.env.FLOW_ENDPOINT, types: true },
})
