import { useCallback, useLayoutEffect, useRef, useState } from 'react'
import { formatTimecode } from '../lib/timecode'
import type { PointerEvent as ReactPointerEvent } from 'react'
import type { ThumbItem } from '../types'

interface Props {
  duration: number
  start: number
  end: number
  items: ThumbItem[]
  loading: boolean
  playhead: number
  locked: boolean
  onRangeChange: (start: number, end: number) => void
  onScrub: (time: number) => void
}

const TRACK_HEIGHT = 64
const MIN_KEEP = 1 // 最短保留 1 秒

/** 缩略图时间轴：左右手柄选择保留区间，拖动轨道任意位置可预览。 */
export default function ThumbTimeline({
  duration,
  start,
  end,
  items,
  loading,
  playhead,
  locked,
  onRangeChange,
  onScrub,
}: Props) {
  const trackRef = useRef<HTMLDivElement | null>(null)
  const grabOffset = useRef(0)
  const [width, setWidth] = useState(0)
  const [dragging, setDragging] = useState<'start' | 'end' | null>(null)
  const [scrubbing, setScrubbing] = useState(false)

  // 跟踪轨道宽度，保证手柄定位准确
  useLayoutEffect(() => {
    const el = trackRef.current
    if (!el) return
    const update = () => setWidth(el.getBoundingClientRect().width)
    update()
    const ro = new ResizeObserver(update)
    ro.observe(el)
    return () => ro.disconnect()
  }, [])

  const ratio = (t: number) => (duration > 0 ? Math.min(1, Math.max(0, t / duration)) * width : 0)
  const timeAt = useCallback(
    (clientX: number) => {
      const el = trackRef.current
      if (!el || duration <= 0) return 0
      const rect = el.getBoundingClientRect()
      const r = Math.min(1, Math.max(0, (clientX - rect.left) / rect.width))
      return Math.round(r * duration) // 吸附整秒
    },
    [duration],
  )

  // 手柄拖动：调整保留区间（吸附整秒、不可交叉），并同步预览
  const beginHandle = (side: 'start' | 'end', e: ReactPointerEvent) => {
    if (locked) return
    e.preventDefault()
    e.stopPropagation()
    // 手柄位于选区外，按下点与裁剪边界之间的距离不应算进拖动量。
    const rect = e.currentTarget.getBoundingClientRect()
    grabOffset.current = e.clientX - (side === 'start' ? rect.right : rect.left)
    e.currentTarget.setPointerCapture(e.pointerId)
    setDragging(side)
    onScrub(side === 'start' ? start : end)
  }
  const moveHandle = (side: 'start' | 'end', e: ReactPointerEvent) => {
    if (dragging !== side) return
    const t = timeAt(e.clientX - grabOffset.current)
    if (side === 'start') {
      const next = Math.max(0, Math.min(t, Math.floor(end) - MIN_KEEP))
      onRangeChange(next, end)
      onScrub(next)
    } else {
      const next = Math.min(duration, Math.max(t, Math.floor(start) + MIN_KEEP))
      onRangeChange(start, next)
      onScrub(next)
    }
  }
  const endHandle = (e: ReactPointerEvent) => {
    if (dragging) {
      try {
        e.currentTarget.releasePointerCapture(e.pointerId)
      } catch {
        /* noop */
      }
    }
    setDragging(null)
  }

  // 轨道拖动：在缩略图区域按下并拖动可直接预览（播放头跟随）
  const beginScrub = (e: ReactPointerEvent) => {
    if (locked) return
    e.preventDefault()
    e.currentTarget.setPointerCapture(e.pointerId)
    setScrubbing(true)
    onScrub(timeAt(e.clientX))
  }
  const moveScrub = (e: ReactPointerEvent) => {
    if (!scrubbing) return
    onScrub(timeAt(e.clientX))
  }
  const endScrub = (e: ReactPointerEvent) => {
    if (scrubbing) {
      try {
        e.currentTarget.releasePointerCapture(e.pointerId)
      } catch {
        /* noop */
      }
    }
    setScrubbing(false)
  }

  const startX = ratio(start)
  const endX = ratio(end)
  const playX = ratio(playhead)
  const ticks = buildTicks(duration, width)

  return (
    <div className="cut-timeline select-none">
      <div
        ref={trackRef}
        onPointerDown={beginScrub}
        onPointerMove={moveScrub}
        onPointerUp={endScrub}
        onPointerCancel={endScrub}
        className="relative touch-none rounded-control bg-surface-2"
        style={{ height: TRACK_HEIGHT }}
      >
        {/* 缩略图 */}
        {items.length > 0 && (
          <div className="absolute inset-0 flex overflow-hidden rounded-control">
            {items.map((item) => (
              <div key={item.url} className="h-full flex-1 overflow-hidden">
                <img
                  src={item.url}
                  alt=""
                  draggable={false}
                  className="h-full w-full object-cover"
                  style={{ minWidth: 0 }}
                />
              </div>
            ))}
          </div>
        )}

        {/* 加载骨架：固定尺寸，不引起布局跳动 */}
        {loading && (
          <div className="absolute inset-0 rounded-control bg-surface-3 motion-safe:animate-pulse" />
        )}
        {!loading && items.length === 0 && (
          <div className="absolute inset-0 z-10 flex items-center justify-center text-xs text-muted">
            缩略图不可用，仍可通过时间码裁剪
          </div>
        )}

        {/* 未保留区域压暗 */}
        {items.length > 0 && (
          <div className="pointer-events-none absolute inset-0 overflow-hidden rounded-control">
            <div className="absolute inset-y-0 left-0 bg-media/65" style={{ width: startX }} />
            <div className="absolute inset-y-0 right-0 bg-media/65" style={{ width: width - endX }} />
          </div>
        )}

        {/* 保留区高亮边框 */}
        <div
          className="pointer-events-none absolute inset-y-0 border-y-[3px] border-primary"
          style={{ left: startX, width: Math.max(0, endX - startX) }}
        />

        {/* 播放头：与裁剪手柄视觉区分，使用白色细线 */}
        <div
          className="cut-playhead pointer-events-none absolute z-10"
          style={{ left: playX }}
        />

        {/* 左右裁剪手柄 */}
        <Handle
          x={startX}
          side="start"
          active={dragging === 'start'}
          disabled={locked}
          onPointerDown={(e) => beginHandle('start', e)}
          onPointerMove={(e) => moveHandle('start', e)}
          onPointerUp={endHandle}
        />
        <Handle
          x={endX}
          side="end"
          active={dragging === 'end'}
          disabled={locked}
          onPointerDown={(e) => beginHandle('end', e)}
          onPointerMove={(e) => moveHandle('end', e)}
          onPointerUp={endHandle}
        />
      </div>

      {/* 时间刻度 */}
      <div className="cut-ruler relative" style={{ backgroundSize: `${ratio(ticks[1] ?? duration) / 10}px 4px` }}>
        {ticks.map((t) => (
          <span
            key={t}
            className="absolute font-mono text-[11px] text-muted"
            style={{ left: `clamp(0px, ${ratio(t)}px - 4ch, 100% - 8ch)` }}
          >
            {formatTimecode(t)}
          </span>
        ))}
      </div>
    </div>
  )
}

/** 单个裁剪手柄。 */
function Handle({
  x,
  side,
  active,
  disabled,
  onPointerDown,
  onPointerMove,
  onPointerUp,
}: {
  x: number
  side: 'start' | 'end'
  active: boolean
  disabled: boolean
  onPointerDown: (e: ReactPointerEvent) => void
  onPointerMove: (e: ReactPointerEvent) => void
  onPointerUp: (e: ReactPointerEvent) => void
}) {
  return (
    <div
      onPointerDown={onPointerDown}
      onPointerMove={onPointerMove}
      onPointerUp={onPointerUp}
      onPointerCancel={onPointerUp}
      title={side === 'start' ? '拖动调整开始时间' : '拖动调整结束时间'}
      className={`cut-handle absolute inset-y-0 z-20 flex touch-none items-center justify-center
        ${disabled ? 'cursor-not-allowed opacity-50' : 'cursor-col-resize'}`}
      data-side={side}
      data-active={active}
      style={{ left: x }}
    >
      <div className="pointer-events-none h-5 w-[3px] rounded-full bg-white" />
    </div>
  )
}

/** 根据时长与宽度计算刻度间隔与刻度点。 */
function buildTicks(duration: number, width: number): number[] {
  if (duration <= 0 || width <= 0) return []
  const target = Math.max(2, Math.floor(width / 90)) // 每个刻度约 90px
  const steps = [1, 2, 5, 10, 15, 30, 60, 120, 300, 600, 900, 1800, 3600]
  const rough = duration / target
  let step = Math.ceil(rough / 3600) * 3600
  for (const s of steps) {
    if (s >= rough) {
      step = s
      break
    }
  }
  const ticks: number[] = []
  for (let t = 0; t <= duration; t += step) {
    ticks.push(t)
  }
  return ticks
}
