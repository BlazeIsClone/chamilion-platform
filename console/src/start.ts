import { createStart } from '@tanstack/react-start'

// The app renders in the browser; the server only serves the shell, the BFF routes and
// (later, M3) the public invoice page, the one route allowed to render on the server.
export const startInstance = createStart(() => ({
  defaultSsr: false,
}))
