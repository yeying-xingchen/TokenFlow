import { sanitizeUrl } from '@/utils/url'

export const DEFAULT_SITE_NAME = '词流'

// Existing installations also send the upstream defaults as explicit settings.
export function displaySiteName(name?: string): string {
  const value = name?.trim()
  return !value || value === 'Sub2API' ? DEFAULT_SITE_NAME : value
}

export function displaySubtitle(subtitle?: string): string {
  const value = subtitle?.trim()
  return !value || value === 'Subscription to API Conversion Platform' || value === 'AI API Gateway Platform'
    ? ''
    : value
}

export function updateFavicon(logoUrl: string): void {
  const sanitizedLogoUrl = sanitizeUrl(logoUrl, {
    allowRelative: true,
    allowDataUrl: true,
  })
  if (!sanitizedLogoUrl) {
    return
  }

  let link = document.querySelector<HTMLLinkElement>('link[rel="icon"]')
  if (!link) {
    link = document.createElement('link')
    link.rel = 'icon'
    document.head.appendChild(link)
  }

  link.type = sanitizedLogoUrl.endsWith('.svg') ? 'image/svg+xml' : 'image/x-icon'
  link.href = sanitizedLogoUrl
}
