export interface NotificationSoundAsset {
  id: string
  label: string
  url: string
}

const files = import.meta.glob<string>('./notifications/*.mp3', { eager: true, import: 'default', query: '?url' })

const toLabel = (filename: string): string => {
  const base = filename.replace(/\.[^.]+$/, '')
  const cleaned = base.replace(/[-_]+/g, ' ').replace(/\s+/g, ' ').trim()
  if (cleaned.length === 0) return base
  return cleaned.charAt(0).toUpperCase() + cleaned.slice(1)
}

export const notificationSoundAssets: NotificationSoundAsset[] = Object.entries(files)
  .map(([path, url]): NotificationSoundAsset => {
    const filename = path.replace(/^.*\//, '')
    const id = filename.replace(/\.[^.]+$/, '')
    return { id, label: toLabel(filename), url }
  })
  .sort((a, b) => a.label.localeCompare(b.label, undefined, { numeric: true, sensitivity: 'base' }))

export const notificationSoundUrlById = new Map<string, string>(
  notificationSoundAssets.map((asset) => [asset.id, asset.url] as const)
)
