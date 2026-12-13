import { useEffect, type ReactNode } from 'react'
import { HeadContent, Outlet, Scripts, createRootRouteWithContext } from '@tanstack/react-router'
import { QueryClientProvider, type QueryClient } from '@tanstack/react-query'
import brand from 'virtual:brand'
import css from '../styles.css?url'

const themeCSS = (() => {
  const vars = Object.entries(brand.theme.colors).map(([k, v]) => `--${k}:${v};`)
  if (brand.theme.font_family) vars.push(`--font-sans:${brand.theme.font_family};`)
  if (brand.theme.radius) vars.push(`--radius:${brand.theme.radius};`)
  return `:root{${vars.join('')}}`
})()

export const Route = createRootRouteWithContext<{ queryClient: QueryClient }>()({
  head: () => ({
    meta: [
      { charSet: 'utf-8' },
      { name: 'viewport', content: 'width=device-width, initial-scale=1, viewport-fit=cover' },
      { name: 'theme-color', content: brand.theme.colors.background ?? '#ffffff' },
      { name: 'apple-mobile-web-app-capable', content: 'yes' },
      { title: brand.product_name },
    ],
    links: [
      { rel: 'stylesheet', href: css },
      { rel: 'icon', href: brand.favicon_url },
      { rel: 'manifest', href: '/manifest.webmanifest' },
      ...(brand.pwa_icons[0] ? [{ rel: 'apple-touch-icon', href: brand.pwa_icons[0].src }] : []),
    ],
    styles: [{ children: themeCSS }],
  }),
  // The shell renders on the server even with SSR off, so the head (title, theme, manifest)
  // is in the first response; the app itself renders in the browser.
  shellComponent: Document,
  component: Root,
})

function Root() {
  const { queryClient } = Route.useRouteContext()
  useEffect(() => {
    if (import.meta.env.PROD && 'serviceWorker' in navigator) void navigator.serviceWorker.register('/sw.js')
  }, [])
  return (
    <QueryClientProvider client={queryClient}>
      <Outlet />
    </QueryClientProvider>
  )
}

function Document({ children }: { children: ReactNode }) {
  return (
    <html lang="en">
      <head>
        <HeadContent />
      </head>
      <body>
        {children}
        <Scripts />
      </body>
    </html>
  )
}
