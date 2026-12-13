import { Link } from '@tanstack/react-router'
import { FileText, Home, Menu, Package, Users } from 'lucide-react'

const tabs = [
  { to: '/', label: 'Home', icon: Home, exact: true },
  { to: '/invoices', label: 'Invoices', icon: FileText, exact: false },
  { to: '/clients', label: 'Clients', icon: Users, exact: false },
  { to: '/items', label: 'Catalog', icon: Package, exact: false },
  { to: '/more', label: 'More', icon: Menu, exact: false },
] as const

export function BottomNav() {
  return (
    <nav className="bg-background fixed inset-x-0 bottom-0 z-20 border-t pb-[env(safe-area-inset-bottom)]">
      <ul className="mx-auto grid h-16 max-w-2xl grid-cols-5">
        {tabs.map(({ to, label, icon: Icon, exact }) => (
          <li key={to}>
            <Link
              to={to}
              activeOptions={{ exact }}
              className="text-muted-foreground flex h-full flex-col items-center justify-center gap-1 text-xs"
              activeProps={{ className: 'text-foreground! font-medium' }}
            >
              <Icon className="size-6" aria-hidden />
              {label}
            </Link>
          </li>
        ))}
      </ul>
    </nav>
  )
}
