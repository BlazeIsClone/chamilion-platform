import { Link, createFileRoute } from '@tanstack/react-router'
import { useQuery } from '@tanstack/react-query'
import { Check, ChevronRight, LogOut, Package, Plus, Settings } from 'lucide-react'
import brand from 'virtual:brand'
import { api, call, storeWorkspace } from '@/api/client'
import { Button } from '@/components/ui/button'
import { PageHeader } from '@/components/common'
import { can, keys, useWorkspace } from '@/lib/workspace'

export const Route = createFileRoute('/_app/more')({ component: More })

function More() {
  const w = useWorkspace()
  const me = useQuery({ queryKey: keys.me, queryFn: () => call(api.GET('/v1/me')) })
  return (
    <>
      <PageHeader title="More" />
      <div className="grid gap-6 p-4">
        <section className="grid gap-2">
          <h2 className="text-muted-foreground text-sm font-medium">Business</h2>
          <ul className="bg-card divide-y rounded-lg border">
            {me.data?.workspaces.map((x) => (
              <li key={x.id}>
                <button
                  type="button"
                  className="active:bg-accent flex w-full items-center gap-3 px-4 py-3 text-left disabled:opacity-50"
                  disabled={x.suspended}
                  onClick={() => {
                    if (x.id === w.id) return
                    storeWorkspace(x.id)
                    // A full reload drops every cached query of the previous workspace.
                    window.location.assign('/')
                  }}
                >
                  <span className="flex-1">
                    <span className="block font-medium">{x.name}</span>
                    <span className="text-muted-foreground block text-sm capitalize">{x.suspended ? 'Suspended' : x.role}</span>
                  </span>
                  {x.id === w.id ? <Check className="size-5" /> : null}
                </button>
              </li>
            ))}
            <li>
              <Link to="/welcome" className="active:bg-accent text-muted-foreground flex items-center gap-3 px-4 py-3">
                <Plus className="size-5" /> Add a business
              </Link>
            </li>
          </ul>
        </section>
        <ul className="bg-card divide-y rounded-lg border">
          <MenuLink to="/items" icon={<Package className="size-5" />} label="Catalog" />
          {can(w, 'workspace.update') ? <MenuLink to="/settings" icon={<Settings className="size-5" />} label="Business settings" /> : null}
        </ul>
        <form method="post" action="/auth/logout">
          <Button type="submit" variant="outline" size="lg" className="h-12 w-full text-base">
            <LogOut /> Sign out{me.data ? ` (${me.data.user.email})` : ''}
          </Button>
        </form>
        {brand.show_platform_footer ? <p className="text-muted-foreground text-center text-xs">{brand.product_name}</p> : null}
      </div>
    </>
  )
}

function MenuLink({ to, icon, label }: { to: '/items' | '/settings'; icon: React.ReactNode; label: string }) {
  return (
    <li>
      <Link to={to} className="active:bg-accent flex items-center gap-3 px-4 py-3">
        {icon}
        <span className="flex-1">{label}</span>
        <ChevronRight className="text-muted-foreground size-5" />
      </Link>
    </li>
  )
}
