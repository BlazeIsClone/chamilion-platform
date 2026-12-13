import { createFileRoute } from '@tanstack/react-router'
import { useQuery } from '@tanstack/react-query'
import { z } from 'zod'
import brand from 'virtual:brand'
import { cn } from 'cn'
import { Button, buttonVariants } from '@/components/ui/button'
import { FieldRow, TextInput } from '@/components/fields'
import { Loading } from '@/components/common'

export const Route = createFileRoute('/login')({
  validateSearch: z.object({ next: z.string().optional(), error: z.string().optional() }),
  component: Login,
})

function Login() {
  const { next, error } = Route.useSearch()
  const mode = useQuery({
    queryKey: ['auth-mode'],
    queryFn: async () => ((await (await fetch('/auth/mode')).json()) as { mode: 'dev' | 'workos' }).mode,
  })
  return (
    <main className="mx-auto flex min-h-dvh max-w-sm flex-col justify-center gap-8 p-6">
      <div className="flex flex-col items-center gap-3 text-center">
        <img src={brand.logo_url} alt="" className="size-14" />
        <h1 className="text-2xl font-semibold">{brand.product_name}</h1>
      </div>
      {error ? (
        <p className="bg-destructive/10 text-destructive rounded-md p-3 text-sm" role="alert">
          {error === 'handle' ? 'Use letters, numbers and dashes only.' : 'Sign-in did not complete. Please try again.'}
        </p>
      ) : null}
      {mode.isPending ? (
        <Loading />
      ) : mode.data === 'dev' ? (
        <form method="post" action="/auth/dev" className="grid gap-4">
          <input type="hidden" name="next" value={next ?? '/'} />
          <FieldRow id="handle" label="Development user" hint="Any name signs you in as that test user, e.g. alice.">
            <TextInput id="handle" name="handle" required autoCapitalize="none" autoComplete="username" pattern="[a-zA-Z0-9\-]{1,32}" />
          </FieldRow>
          <Button type="submit" size="lg" className="h-12 text-base">
            Sign in
          </Button>
        </form>
      ) : (
        <a href="/auth/login" className={cn(buttonVariants({ size: 'lg' }), 'h-12 text-base')}>
          Continue
        </a>
      )}
      <p className="text-muted-foreground text-center text-xs">
        <a href={brand.legal_urls.terms} className="underline">
          Terms
        </a>{' '}
        ·{' '}
        <a href={brand.legal_urls.privacy} className="underline">
          Privacy
        </a>
      </p>
    </main>
  )
}
