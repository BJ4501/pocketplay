export function formatFileSize(bytes: number): string {
  if (bytes === 0) return '0 B'
  const units = ['B', 'KB', 'MB', 'GB']
  const i = Math.floor(Math.log(bytes) / Math.log(1024))
  const size = bytes / Math.pow(1024, i)
  return `${size.toFixed(1)} ${units[i]}`
}

export function formatDate(dateStr: string): string {
  const date = new Date(dateStr)
  const year = date.getFullYear()
  const month = String(date.getMonth() + 1).padStart(2, '0')
  const day = String(date.getDate()).padStart(2, '0')
  return `${year}-${month}-${day}`
}

export function parsePermissions(perms: string): string[] {
  if (!perms) return []
  const trimmed = perms.trim()
  // 新格式为 JSON 数组；兼容旧的逗号分隔记录
  if (trimmed.startsWith('[')) {
    try {
      const arr = JSON.parse(trimmed)
      if (Array.isArray(arr)) return arr.map((p) => String(p).trim()).filter(Boolean)
    } catch {
      // 解析失败则回退到逗号分隔
    }
  }
  return trimmed.split(',').map((p) => p.trim()).filter(Boolean)
}
