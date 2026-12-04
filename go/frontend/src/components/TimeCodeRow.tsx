import { useEffect, useRef, useState } from 'react'
import { describeParseError, formatTimecode, parseTimecode } from '../lib/timecode'
import type { TrimMode } from '../types'
import { CircleAlert } from 'lucide-react'
import { Input } from 'xwang-ui'
import { Label } from 'xwang-ui'

/**
 * 滚轮灵敏度：累计 deltaY 达到该阈值才算走了一格；每次事件最多 ±1 秒。
 * 普通鼠标滚轮一格约 ±100，触控板的小幅滚动会累积到阈值后才生效。
 */
const WHEEL_STEP_THRESHOLD = 100

/**
 * 基于当前文本按秒做增减（steps 为正负秒数），返回新的时间码文本。
 * maxSeconds 为视频时长上限（<=0 表示不限制）。
 *
 * - 从当前已填写值出发，通过总秒数加减实现进位/借位：
 *   如 00:00:59 加 1 秒得 00:01:00。
 * - 边界下限为 0，不回绕到最大值；达到时长上限后不再增大。
 * - 当前值本就已超时长（手动输入越界）时，允许向下回调。
 * - 文本非法（未通过校验）时返回 null，不做调节。
 */
function adjustTimecodeSeconds(
  text: string,
  steps: number,
  maxSeconds: number,
): string | null {
  const total = parseTimecode(text)
  if (total === null) return null
  let next = total + steps
  if (next < 0) next = 0
  if (maxSeconds > 0 && next > maxSeconds) {
    // 越界值（手动输入超出时长）允许向下回调，只拦继续增大
    if (steps > 0) return null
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

  // 滚轮调节：每次 ±1 秒，立即更新文本并提交（与回车/失焦提交同一通道，保持校验逻辑一致）。
  // 以视频实际时长为上限，越出视频范围的滚动不生效。
  const adjust = (which: 'start' | 'end', steps: number) => {
    const text = which === 'start' ? startText : endText
    const next = adjustTimecodeSeconds(text, steps, duration)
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
          onAdjust={(steps) => adjust('start', steps)}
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
          onAdjust={(steps) => adjust('end', steps)}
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
  /** 滚轮调节回调：steps 为正负秒数（固定 ±1）。 */
  onAdjust: (steps: number) => void
}) {
  const inputRef = useRef<HTMLInputElement>(null)
  const wheelAccRef = useRef(0)

  // 回调通过 ref 透传，避免每次渲染都重新绑定原生监听。
  const adjustRef = useRef(onAdjust)
  adjustRef.current = onAdjust

  useEffect(() => {
    const input = inputRef.current
    if (!input || disabled) return

    const onWheel = (e: WheelEvent) => {
      // 触控板捏合缩放会带 ctrlKey 的 wheel 事件，放行给浏览器处理。
      if (e.ctrlKey || e.metaKey) return
      // 悬停即生效：滚轮事件只在指针位于输入框上时触发；
      // 左键点击仍走原生光标定位，方便用户知道手动修改的位置。
      e.preventDefault()

      // 灵敏度控制：按累计 delta 换算格数；Firefox 的行模式按每行约 40px 折算
      // （一格 3 行），保证一格滚轮就出一格。
      // 每次事件最多走 1 格（即 ±1 秒），避免一次滚动越过目标值。
      const delta = e.deltaMode === 1 ? e.deltaY * 40 : e.deltaY
      wheelAccRef.current += delta
      if (Math.abs(wheelAccRef.current) < WHEEL_STEP_THRESHOLD) return

      const dir = Math.sign(wheelAccRef.current)
      wheelAccRef.current -= dir * WHEEL_STEP_THRESHOLD
      adjustRef.current(dir)
    }

    // 跨悬停会话不累计：移出后重新进入时丢弃半格余量。
    const onMouseEnter = () => {
      wheelAccRef.current = 0
    }

    // React 的 onWheel 是 passive 的，无法 preventDefault，需手动挂非 passive 监听。
    input.addEventListener('wheel', onWheel, { passive: false })
    input.addEventListener('mouseenter', onMouseEnter)
    return () => {
      input.removeEventListener('wheel', onWheel)
      input.removeEventListener('mouseenter', onMouseEnter)
      wheelAccRef.current = 0
    }
  }, [disabled])

  return (
    <Label className="flex flex-col items-start gap-1 text-xs text-muted">
      <span className="text-xs text-muted">{label}</span>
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
        title="悬停后滚动滚轮可按秒调节"
      />
      {error && (
        <span className="flex items-center gap-1 text-xs text-danger">
          <CircleAlert className="h-3 w-3" />
          {error}
        </span>
      )}
    </Label>
  )
}
