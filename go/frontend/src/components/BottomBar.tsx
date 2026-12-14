import { Button } from 'xwang-ui'
import { formatDuration } from '../lib/timecode'
import { Upload } from 'lucide-react'
import type { ReactNode } from 'react'

interface Props {
  children: ReactNode
  kept: number
  canExport: boolean
  exporting: boolean
  onExport: () => void
}

/** 时间码、保留时长和导出操作共用一行。 */
export default function BottomBar({ children, kept, canExport, exporting, onExport }: Props) {
  return (
    <footer className="cut-actions flex items-center gap-6">
      {children}
      <div className="ml-auto flex shrink-0 items-baseline gap-2">
        <span className="text-[13px] text-muted">已保留</span>
        <span className="font-mono text-lg font-semibold">{canExport ? formatDuration(kept) : '—'}</span>
      </div>
      <Button size="lg" type="button" onClick={onExport} disabled={!canExport || exporting}
        title={canExport ? '导出视频' : '请先修正时间设置'} className="rounded-card">
        <Upload />导出视频
      </Button>
    </footer>
  )
}
