import { createFileRoute } from '@tanstack/react-router'
import brand from 'virtual:brand'

export const Route = createFileRoute('/manifest.webmanifest')({
  server: {
    handlers: {
      GET: () =>
        new Response(
          JSON.stringify({
            name: brand.product_name,
            short_name: brand.product_name,
            start_url: '/',
            scope: '/',
            display: 'standalone',
            background_color: brand.theme.colors.background,
            theme_color: brand.theme.colors.primary,
            icons: brand.pwa_icons.map((i) => ({ ...i, purpose: 'any' })),
          }),
          { headers: { 'content-type': 'application/manifest+json', 'cache-control': 'public, max-age=3600' } },
        ),
    },
  },
})
