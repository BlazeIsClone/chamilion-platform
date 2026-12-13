import { QueryClient } from '@tanstack/react-query'
import { ApiError } from '@/api/client'

// Retry only when the request never got an answer (a flaky mobile connection). An API
// error is a real answer and retrying would repeat it.
const transient = (count: number, err: unknown) => !(err instanceof ApiError) && count < 3

export function makeQueryClient() {
  return new QueryClient({
    defaultOptions: {
      queries: { staleTime: 30_000, retry: transient },
      mutations: { retry: transient, retryDelay: (n) => Math.min(1000 * 2 ** n, 8000) },
    },
  })
}
