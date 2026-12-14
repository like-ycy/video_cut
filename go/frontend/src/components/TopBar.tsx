import { Button } from 'xwang-ui'
import { FolderOpen, Monitor, Moon, Sun, Target, X, Zap } from 'lucide-react'
import appIcon from '../../../build/appicon.png'
import type { MediaInfo, TrimMode } from '../types'
import type { ThemePreference } from '../lib/theme'

interface Props {
  media: MediaInfo | null
  mode: TrimMode
  locked: boolean
  version: string
  hasUpdate: boolean
  themePreference: ThemePreference
  themeLabel: string
  onOpen: () => void
  onClear: () => void
  onModeChange: (mode: TrimMode) => void
  onCheckUpdate: () => void
  onToggleTheme: () => void
}

const modes = [
  {
    id: 'fast',
    icon: Zap,
    label: '极速模式',
    description: '优先复制原视频。支持的 H.264 素材只重编码开头，找不到安全接点时重编码所选片段。',
  },
  {
    id: 'exact',
    icon: Target,
    label: '精准模式',
    description: '严格按所选时间裁剪，高质量重编码，耗时较长。',
  },
] as const

export default function TopBar({
  media,
  mode,
  locked,
  version,
  hasUpdate,
  themePreference,
  themeLabel,
  onOpen,
  onClear,
  onModeChange,
  onCheckUpdate,
  onToggleTheme,
}: Props) {
  const ThemeIcon =
    themePreference === 'light' ? Sun : themePreference === 'dark' ? Moon : Monitor

  return (
    <header className="cut-toolbar flex shrink-0 items-center gap-4 border-b border-border bg-surface">
      <div className="flex shrink-0 items-center gap-2.5 text-[17px] font-semibold">
        <img src={appIcon} className="size-8" alt="" />
        <span className="cut-title">视频裁剪</span>
      </div>

      {media && (
        <>
          <Button variant="secondary" type="button" onClick={onOpen} disabled={locked}>
            <FolderOpen />打开视频
          </Button>
          <div className="flex min-w-0 items-center gap-2">
            <div className="min-w-0">
              <div className="truncate text-sm font-medium" title={media.path}>{media.name}</div>
              <div className="truncate text-xs text-muted">
                {media.width} × {media.height} · {media.videoCodec.toUpperCase()}
                {media.audioCount > 1 ? ` · ${media.audioCount} 条音轨` : ''}
              </div>
            </div>
            <Button variant="ghost" size="icon-sm" type="button" onClick={onClear}
              disabled={locked} title="清空当前视频" aria-label="清空当前视频" className="text-muted">
              <X />
            </Button>
          </div>
        </>
      )}

      <div className="cut-modes ml-auto flex shrink-0 items-center gap-0.5 rounded-(--radius-panel) bg-surface-2 p-1" role="group" aria-label="裁剪模式">
        {modes.map(({ id, icon: Icon, label, description }) => (
          <button key={id} type="button" aria-pressed={mode === id} disabled={locked}
            title={description} onClick={() => onModeChange(id)}>
            <Icon size={15} aria-hidden="true" />{label}
          </button>
        ))}
      </div>

      <div className="flex shrink-0 items-center gap-1 border-l border-border pl-3">
        <Button variant="ghost" type="button" size="icon" onClick={onToggleTheme}
          title={`${themeLabel}（点击切换）`} aria-label={themeLabel} className="text-muted">
          <ThemeIcon />
        </Button>
        <Button variant="ghost" type="button" size="sm" onClick={onCheckUpdate}
          title="点击检查更新" className="text-xs text-muted">
          {version || '检查更新'}
          {hasUpdate && <span className="size-2 rounded-full bg-info" aria-label="有新版本" />}
        </Button>
      </div>
    </header>
  )
}
