import { useEffect, useRef, useState } from 'react'
import { describeParseError, formatTimecode, parseTimecode } from '../lib/timecode'
import type { TrimMode } from '../types'
import { CircleAlert } from 'lucide-react'
import { Input } from 'xwang-ui'
import { Label } from 'xwang-ui'

/** 时间码的三段：时、分、秒。 */
type TimeSegment = 'h' | 'm' | 's'

/** 每段滚动一格对应的秒数。 */
const SEGMENT_UNIT_SECONDS: Record<TimeSegment, number> = { h: 3600, m: 60, s: 1 }

/** 每段在 "00:00:00" 里的起始字符下标和字符数（含冒号）。 */
const SEGMENT_RANGE: Record<TimeSegment, { start: number; chars: number }> = {
  h: { start: 0, chars: 3 },
  m: { start: 3, chars: 3 },
  s: { start: 6, chars: 2 },
}

/**
 * 滚轮灵敏度：累计 deltaY 达到该阈值才算走了一格；每次事件最多走一格。
 * 普通鼠标滚轮一格约 ±100，触控板的小幅滚动会累积到阈值后才生效。
 */
const WHEEL_STEP_THRESHOLD = 100

/**
 * 基于当前文本对指定段做增减（steps 为格数，正增负减），返回新的时间码文本。
 * maxSeconds 为视频时长上限（<=0 表示不限制）。
 *
 * - 通过总秒数加减实现进位/借位：如 00:00:59 加 1 秒得 00:01:00。
 * - 下限为 0，不回绕；"时"段结果超出时长则不动，避免被钳到末尾造成大跳变。
 * - "分/秒"段超出时长时钳制到时长。
 * - 手动输入越界（当前值已超时长）时只允许向回调。
 * - 文本非法（未通过校验）时返回 null，不做调节。
 */
function adjustTimecodeText(
  text: string,
  segment: TimeSegment,
  steps: number,
  maxSeconds: number,
): string | null {
  const total = parseTimecode(text)
  if (total === null) return null
  let next = total + steps * SEGMENT_UNIT_SECONDS[segment]
  if (next < 0) next = 0
  if (maxSeconds > 0 && next > maxSeconds) {
    if (segment === 'h' || total > maxSeconds) {
      if (steps > 0) return null
    } else {
      next = maxSeconds
    }
  }
  return formatTimecode(next)
}

interface Props {
  mediaSeq: number
  start: number
  end: number
  duration: number
  mode: TrimMode
  locked: boolean
  onStart: (seconds: number) => void
  onEnd: (seconds: number) => void
  startError: string
  endError: string
  /** 输入框文本格式非法时上报，用于禁用导出按钮。 */
  onFormatError: (which: 'start' | 'end', message: string | null) => void
}

/** 时间码输入区：手动输入开始/结束时间，非法值标红并给出原因。 */
export default function TimeCodeRow({
  mediaSeq,
  start,
  end,
  duration,
  mode,
  locked,
  onStart,
  onEnd,
  startError,
  endError,
  onFormatError,
}: Props) {
  const [startText, setStartText] = useState(formatTimecode(start))
  const [endText, setEndText] = useState(formatTimecode(end))

  // 外部数值变化（拖动手柄、打开新视频）以父组件为唯一状态源。
  useEffect(() => {
    setStartText(formatTimecode(start))
    onFormatError('start', null)
  }, [mediaSeq, start, onFormatError])
  useEffect(() => {
    setEndText(formatTimecode(end))
    onFormatError('end', null)
  }, [end, mediaSeq, onFormatError])

  // 输入过程中先清除上一次的格式错误提示。
  const changeText = (which: 'start' | 'end', text: string) => {
    if (which === 'start') setStartText(text)
    else setEndText(text)
    onFormatError(which, null)
  }

  const commit = (which: 'start' | 'end', text: string) => {
    const value = parseTimecode(text)
    if (value === null) {
      // 非法值：保留原文并标红，不静默修改另一端
      const msg = describeParseError(text)
      onFormatError(which, msg)
      return
    }
    onFormatError(which, null)
    if (which === 'start') onStart(value)
    else onEnd(value)
  }

  // 滚轮调节：按指针所在的时/分/秒段步进，立即更新文本并提交
  // （与回车/失焦提交同一通道，保持校验逻辑一致）。
  const adjust = (which: 'start' | 'end', segment: TimeSegment, steps: number) => {
    const text = which === 'start' ? startText : endText
    const next = adjustTimecodeText(text, segment, steps, duration)
    if (next === null || next === text) return
    changeText(which, next)
    commit(which, next)
  }

  return (
    <div className="flex flex-wrap items-start justify-between gap-3">
      <div className="flex items-start gap-3">
        <TimeField
          label="开始时间"
          value={startText}
          disabled={locked || duration <= 0}
          error={startError}
          placeholder="00:00:00"
          onChange={(v) => changeText('start', v)}
          onBlur={() => {
            commit('start', startText)
          }}
          onKeyDown={(e) => {
            if (e.key === 'Enter') {
              commit('start', startText)
              e.currentTarget.blur()
            }
          }}
          onAdjust={(segment, steps) => adjust('start', segment, steps)}
        />
        <TimeField
          label="结束时间"
          value={endText}
          disabled={locked || duration <= 0}
          error={endError}
          placeholder="00:00:00"
          onChange={(v) => changeText('end', v)}
          onBlur={() => {
            commit('end', endText)
          }}
          onKeyDown={(e) => {
            if (e.key === 'Enter') {
              commit('end', endText)
              e.currentTarget.blur()
            }
          }}
          onAdjust={(segment, steps) => adjust('end', segment, steps)}
        />
      </div>

      <p className="max-w-[460px] pt-1 text-left text-pretty text-xs leading-5 text-muted">
        {mode === 'fast'
          ? '极速模式优先复制原视频。支持的 H.264 素材只重编码开头，找不到安全接点时重编码所选片段。'
          : '精准模式：严格按所选时间裁剪，高质量重编码，耗时较长'}
      </p>
    </div>
  )
}

function TimeField({
  label,
  value,
  error,
  disabled,
  placeholder,
  onChange,
  onBlur,
  onKeyDown,
  onAdjust,
}: {
  label: string
  value: string
  error: string
  disabled: boolean
  placeholder: string
  onChange: (v: string) => void
  onBlur: () => void
  onKeyDown: (e: React.KeyboardEvent<HTMLInputElement>) => void
  /** 滚轮调节回调：segment 为指针所在的时/分/秒段，steps 为格数（正增负减）。 */
  onAdjust: (segment: TimeSegment, steps: number) => void
}) {
  const inputRef = useRef<HTMLInputElement>(null)
  /** 等宽字体下测量单个字符宽度的隐藏参照。 */
  const mirrorRef = useRef<HTMLSpanElement>(null)
  /** 滚轮累计量与最近一次方向；方向翻转时清零，避免反向仍按旧方向走。 */
  const wheelAccRef = useRef(0)
  const wheelDirRef = useRef(0)
  /** 指针当前所在的段及该段像素范围，用于高亮。 */
  const [hover, setHover] = useState<{ segment: TimeSegment; left: number; width: number } | null>(
    null,
  )

  // 回调通过 ref 透传，避免每次渲染都重新绑定原生监听。
  const adjustRef = useRef(onAdjust)
  adjustRef.current = onAdjust

  // 按指针横坐标判断落在时/分/秒哪一段，并算出该段的像素范围。
  const segmentAt = (clientX: number) => {
    const input = inputRef.current
    const mirror = mirrorRef.current
    if (!input || !mirror) return null
    const charWidth = mirror.getBoundingClientRect().width / 8
    if (!charWidth) return null
    // 文本起点 = 边框 + 内边距；高亮也以此为基准对齐数字。
    const style = getComputedStyle(input)
    const textLeft =
      (parseFloat(style.borderLeftWidth) || 0) + (parseFloat(style.paddingLeft) || 0)
    const index = (clientX - input.getBoundingClientRect().left - textLeft) / charWidth
    const segment: TimeSegment = index < 3 ? 'h' : index < 6 ? 'm' : 's'
    const { start, chars } = SEGMENT_RANGE[segment]
    return { segment, left: textLeft + start * charWidth, width: chars * charWidth }
  }
  const segmentAtRef = useRef(segmentAt)
  segmentAtRef.current = segmentAt

  useEffect(() => {
    const input = inputRef.current
    if (!input || disabled) return

    const onWheel = (e: WheelEvent) => {
      // 触控板捏合缩放会带 ctrlKey 的 wheel 事件，放行给浏览器处理。
      if (e.ctrlKey || e.metaKey) return
      // 悬停即生效：指针在哪一段，滚轮就调节该段（时/分/秒）。
      const hit = segmentAtRef.current(e.clientX)
      if (!hit) return
      e.preventDefault()

      // Firefox 行模式按每行约 40px 折算；Windows 整格滚轮约 100/120，
      // 不再用“只扣阈值、保留余量”的算法——120 的余量会越滚越大，
      // 反向滚动时旧余量仍是正向，导致倒着滚也继续增加。
      const delta = e.deltaMode === 1 ? e.deltaY * 40 : e.deltaY
      const dir = Math.sign(delta)
      if (dir === 0) return

      // 方向翻转即清空余量，反向第一格就按反方向走。
      if (dir !== wheelDirRef.current) {
        wheelDirRef.current = dir
        wheelAccRef.current = 0
      }

      // 满一格（整格滚轮 100/120，或触控板累计够阈值）走一格并清零，
      // 每格最多走一格，不保留余量。
      wheelAccRef.current += Math.abs(delta)
      if (wheelAccRef.current < WHEEL_STEP_THRESHOLD) return
      wheelAccRef.current = 0
      adjustRef.current(hit.segment, dir)
    }

    // 高亮指针所在的段，明确滚轮会调哪一段。
    const onMouseMove = (e: MouseEvent) => {
      const hit = segmentAtRef.current(e.clientX)
      setHover((prev) =>
        prev && hit && prev.segment === hit.segment && prev.left === hit.left ? prev : hit,
      )
    }

    // 移出后丢弃半格余量并清除高亮。
    const onMouseLeave = () => {
      wheelAccRef.current = 0
      wheelDirRef.current = 0
      setHover(null)
    }

    // React 的 onWheel 是 passive 的，无法 preventDefault，需手动挂非 passive 监听。
    input.addEventListener('wheel', onWheel, { passive: false })
    input.addEventListener('mousemove', onMouseMove)
    input.addEventListener('mouseleave', onMouseLeave)
    return () => {
      input.removeEventListener('wheel', onWheel)
      input.removeEventListener('mousemove', onMouseMove)
      input.removeEventListener('mouseleave', onMouseLeave)
      wheelAccRef.current = 0
      wheelDirRef.current = 0
      setHover(null)
    }
  }, [disabled])

  return (
    <Label className="flex flex-col items-start gap-1 text-xs text-muted">
      <span className="text-xs text-muted">{label}</span>
      <div className="relative">
        <Input
          ref={inputRef}
          type="text"
          inputMode="numeric"
          value={value}
          disabled={disabled}
          placeholder={placeholder}
          onChange={(e) => onChange(e.target.value)}
          onBlur={onBlur}
          onKeyDown={onKeyDown}
          aria-invalid={Boolean(error)}
          // 悬停时隐藏鼠标指针并以蓝色文字提示可滚动调节；按下左键时恢复 I 型指针，
          // 让用户看清手动修改时光标落在哪里。
          className={`h-8 w-[104px] font-mono text-sm ${
            disabled ? '' : 'hover:cursor-none hover:text-primary active:cursor-text'
          }`}
          title="鼠标移到时/分/秒上，滚动滚轮调节该段"
        />
        {hover && (
          <div
            aria-hidden
            className="pointer-events-none absolute top-1 bottom-1 rounded-[3px] bg-primary/15"
            style={{ left: hover.left, width: hover.width }}
          />
        )}
        <span
          ref={mirrorRef}
          aria-hidden
          className="pointer-events-none invisible absolute left-0 top-0 whitespace-pre font-mono text-sm"
        >
          00000000
        </span>
      </div>
      {error && (
        <span className="flex items-center gap-1 text-xs text-danger">
          <CircleAlert className="h-3 w-3" />
          {error}
        </span>
      )}
    </Label>
  )
}
