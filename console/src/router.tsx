import { createRouter } from '@tanstack/react-router'
import { routeTree } from './routeTree.gen'
import { makeQueryClient } from './lib/query'

export function getRouter() {
  const queryClient = makeQueryClient()
  return createRouter({
    routeTree,
    context: { queryClient },
    scrollRestoration: true,
    defaultPreload: 'intent',
  })
}

declare module '@tanstack/react-router' {
  interface Register {
    router: ReturnType<typeof getRouter>
  }
}
