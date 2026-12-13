declare module 'virtual:brand' {
  const brand: {
    product_name: string
    logo_url: string
    favicon_url: string
    pwa_icons: { src: string; sizes: string; type: string }[]
    theme: { colors: Record<string, string>; font_family: string; radius?: string }
    support_email: string
    legal_urls: { terms: string; privacy: string }
    show_platform_footer: boolean
  }
  export default brand
}
