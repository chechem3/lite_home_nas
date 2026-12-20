/** 按扩展名把文件分类，用于图标与预览方式 */

export type FileKind =
  | 'image'
  | 'video'
  | 'audio'
  | 'pdf'
  | 'text'
  | 'doc'
  | 'archive'
  | 'installer'
  | 'other'

const KIND_SETS: Array<[FileKind, string[]]> = [
  [
    'image',
    ['jpg', 'jpeg', 'png', 'gif', 'webp', 'bmp', 'svg', 'heic', 'heif', 'avif', 'tif', 'tiff', 'ico', 'dng'],
  ],
  [
    'video',
    ['mp4', 'm4v', 'mov', 'webm', 'mkv', 'avi', 'wmv', 'flv', 'ts', '3gp', 'mpg', 'mpeg'],
  ],
  ['audio', ['mp3', 'wav', 'flac', 'aac', 'ogg', 'oga', 'm4a', 'wma', 'amr', 'ape', 'opus']],
  ['pdf', ['pdf']],
  [
    'text',
    [
      'txt', 'md', 'markdown', 'log', 'json', 'xml', 'yml', 'yaml', 'csv', 'tsv', 'ini',
      'conf', 'env', 'sql', 'html', 'htm', 'css', 'js', 'mjs', 'cjs', 'tsx', 'jsx',
      'vue', 'py', 'java', 'c', 'h', 'cpp', 'hpp', 'go', 'rs', 'sh', 'bat', 'ps1',
      'toml', 'php', 'rb', 'swift', 'kt', 'srt', 'ass',
    ],
  ],
  ['doc', ['doc', 'docx', 'xls', 'xlsx', 'ppt', 'pptx', 'pages', 'numbers', 'key', 'rtf']],
  ['archive', ['zip', 'rar', '7z', 'tar', 'gz', 'tgz', 'bz2', 'xz', 'zst', 'iso']],
  ['installer', ['apk', 'exe', 'msi', 'dmg', 'deb', 'rpm', 'ipa', 'appimage', 'pkg', 'aab']],
]

const EXT_MAP: Record<string, FileKind> = {}
for (const [kind, exts] of KIND_SETS) {
  for (const e of exts) EXT_MAP[e] = kind
}

/** 取小写扩展名（不含点）；无扩展名返回空串 */
export function extOf(name: string): string {
  const i = name.lastIndexOf('.')
  if (i <= 0 || i === name.length - 1) return ''
  return name.slice(i + 1).toLowerCase()
}

/** 按文件名分类 */
export function classify(name: string): FileKind {
  return EXT_MAP[extOf(name)] ?? 'other'
}

/** 分类的中文标签 */
export function kindLabel(kind: FileKind): string {
  switch (kind) {
    case 'image':
      return '图片'
    case 'video':
      return '视频'
    case 'audio':
      return '音频'
    case 'pdf':
      return 'PDF'
    case 'text':
      return '文本'
    case 'doc':
      return '文档'
    case 'archive':
      return '压缩包'
    case 'installer':
      return '安装包'
    default:
      return '文件'
  }
}
