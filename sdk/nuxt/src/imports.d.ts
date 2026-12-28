declare module '#imports' {
  export function useRuntimeConfig(event: import('h3').H3Event): { flow: { endpoint: string } }
}
