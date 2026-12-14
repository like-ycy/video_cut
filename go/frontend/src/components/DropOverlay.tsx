import { Film } from 'lucide-react'

/** 已载入视频时提示替换。浮层不拦截原生 drop。 */
export default function DropOverlay() {
  return (
    <div className="pointer-events-none absolute inset-0 z-50 flex items-center justify-center bg-overlay">
      <div className="flex items-center gap-4 rounded-dialog bg-surface px-7 py-5 shadow-dialog">
        <Film className="size-6 text-primary" />
        <div>
          <p className="font-medium">松开即可替换当前视频</p>
          <p className="mt-1 text-xs text-muted">每次打开一个视频</p>
        </div>
      </div>
    </div>
  )
}
