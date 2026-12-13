// SameSite=Lax already keeps the session cookie off cross-site POSTs; checking the origin
// as well covers older browsers and same-site subdomains.
export function sameOrigin(request: Request, publicURL: string): boolean {
  if (request.method === 'GET' || request.method === 'HEAD') return true
  const site = request.headers.get('sec-fetch-site')
  if (site) return site === 'same-origin'
  const origin = request.headers.get('origin')
  return origin === new URL(publicURL).origin
}
