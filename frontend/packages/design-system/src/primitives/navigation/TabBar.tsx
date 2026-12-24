import {
  useCallback,
  useEffect,
  useLayoutEffect,
  useRef,
  useState,
  type KeyboardEvent,
  type ReactNode,
} from 'react'
import { rippleProps } from '../../motion/ripple.ts'
import { isElementRtl } from '../control-contract.ts'

export interface TabBarItem<T extends string = string> {
  readonly id: T
  readonly label: string
  readonly icon?: ReactNode
  readonly badge?: string | number
  readonly disabled?: boolean
}

export type TabSlideDirection = 'forward' | 'backward'

export interface TabBarProps<T extends string = string> {
  readonly items: readonly TabBarItem<T>[]
  readonly value: T
  readonly onValueChange: (id: T, direction: TabSlideDirection) => void
  readonly ariaLabel: string
  readonly orientation?: 'horizontal' | 'vertical'
  readonly size?: 'sm' | 'md'
  readonly getPanelId?: (id: T) => string
  readonly testId?: string
}

/**
 * KIRAKIRA open borderless TabBar (horizontal & vertical) with dual-endpoint elastic sliding
 * 3px accent capsule indicator, automatic narrow-screen centering scroll + overflow fade hints,
 * `aria-controls` linkage, roving keyboard arrows, and O(1) delegated ripples.
 */
export function TabBar<T extends string = string>({
  items,
  value,
  onValueChange,
  ariaLabel,
  orientation = 'horizontal',
  size = 'md',
  getPanelId,
  testId,
}: TabBarProps<T>) {
  const railRef = useRef<HTMLDivElement>(null)
  const indicatorRef = useRef<HTMLSpanElement>(null)
  const itemRefs = useRef<Record<string, HTMLButtonElement | null>>({})
  const prevStartRef = useRef<number | null>(null)
  const prevIdxRef = useRef(items.findIndex(i => i.id === value))
  const [indicator, setIndicator] = useState<{
    start: number
    end: number
    ready: boolean
  }>({
    start: 0,
    end: 0,
    ready: false,
  })
  const [overflowState, setOverflowState] = useState<'none' | 'left' | 'right' | 'both'>('none')

  const updateOverflowMask = useCallback(() => {
    const rail = railRef.current
    if (!rail || orientation === 'vertical') {
      setOverflowState('none')
      return
    }
    const maxScroll = rail.scrollWidth - rail.clientWidth
    if (maxScroll <= 2) {
      setOverflowState('none')
      return
    }
    const hasLeft = rail.scrollLeft > 3
    const hasRight = rail.scrollLeft < maxScroll - 3
    setOverflowState(
      hasLeft && hasRight ? 'both' : hasLeft ? 'left' : hasRight ? 'right' : 'none',
    )
  }, [orientation])

  const measure = useCallback(() => {
    const rail = railRef.current
    const activeEl = itemRefs.current[value]
    if (!rail || !activeEl) return
    let nextStart: number
    if (orientation === 'vertical') {
      const containerHeight = Math.max(rail.scrollHeight, rail.clientHeight)
      const itemHeight = activeEl.offsetHeight
      const pillHeight = Math.min(22, Math.max(16, Math.round(itemHeight * 0.52)))
      nextStart = activeEl.offsetTop + (itemHeight - pillHeight) / 2
      const end = Math.max(0, containerHeight - (nextStart + pillHeight))
      setIndicator({ start: nextStart, end, ready: true })
    } else {
      const containerWidth = Math.max(rail.scrollWidth, rail.clientWidth)
      const itemWidth = activeEl.offsetWidth
      const pillWidth = Math.min(28, Math.max(18, Math.round(itemWidth * 0.44)))
      nextStart = activeEl.offsetLeft + (itemWidth - pillWidth) / 2
      const end = Math.max(0, containerWidth - (nextStart + pillWidth))
      setIndicator({ start: nextStart, end, ready: true })
    }
    if (prevStartRef.current !== null && Math.abs(nextStart - prevStartRef.current) > 0.5) {
      if (indicatorRef.current) {
        indicatorRef.current.dataset.dir = nextStart >= prevStartRef.current ? 'forward' : 'backward'
      }
    }
    prevStartRef.current = nextStart
    updateOverflowMask()
  }, [orientation, updateOverflowMask, value])

  useLayoutEffect(() => {
    const curIdx = items.findIndex(i => i.id === value)
    if (curIdx !== -1 && curIdx !== prevIdxRef.current) {
      const rtl = orientation === 'horizontal' && isElementRtl(railRef.current)
      const logicalForward = curIdx >= prevIdxRef.current
      const nextDir: TabSlideDirection = (rtl ? !logicalForward : logicalForward)
        ? 'forward'
        : 'backward'
      prevIdxRef.current = curIdx
      if (indicatorRef.current) {
        indicatorRef.current.dataset.dir = nextDir
      }
    }
    measure()
  }, [measure, items, orientation, value])

  useEffect(() => {
    if (orientation !== 'horizontal') return
    const rail = railRef.current
    const activeEl = itemRefs.current[value]
    if (!rail || !activeEl || rail.scrollWidth <= rail.clientWidth + 2) return
    const targetScroll = activeEl.offsetLeft - (rail.clientWidth - activeEl.offsetWidth) / 2
    if (typeof rail.scrollTo === 'function') {
      rail.scrollTo({ left: Math.max(0, targetScroll), behavior: 'smooth' })
    }
  }, [orientation, value])

  useEffect(() => {
    if (!railRef.current || typeof ResizeObserver === 'undefined') return
    const ro = new ResizeObserver(() => measure())
    ro.observe(railRef.current)
    return () => ro.disconnect()
  }, [measure])

  const handleSelect = (nextId: T) => {
    if (nextId === value) return
    const target = items.find(i => i.id === nextId)
    if (target?.disabled) return
    const prevIdx = items.findIndex(i => i.id === value)
    const nextIdx = items.findIndex(i => i.id === nextId)
    const direction: TabSlideDirection = nextIdx >= prevIdx ? 'forward' : 'backward'
    onValueChange(nextId, direction)
  }

  const handleKeyDown = (event: KeyboardEvent<HTMLDivElement>) => {
    const enabled = items.filter(i => !i.disabled)
    if (enabled.length === 0) return
    const currentIdx = enabled.findIndex(i => i.id === value)
    const rtl = orientation === 'horizontal' && isElementRtl(railRef.current)
    const nextKey = orientation === 'vertical' ? 'ArrowDown' : rtl ? 'ArrowLeft' : 'ArrowRight'
    const prevKey = orientation === 'vertical' ? 'ArrowUp' : rtl ? 'ArrowRight' : 'ArrowLeft'

    let targetItem: TabBarItem<T> | undefined
    if (event.key === nextKey) {
      event.preventDefault()
      targetItem = enabled[(Math.max(0, currentIdx) + 1) % enabled.length]
    } else if (event.key === prevKey) {
      event.preventDefault()
      targetItem = enabled[(Math.max(0, currentIdx) - 1 + enabled.length) % enabled.length]
    } else if (event.key === 'Home') {
      event.preventDefault()
      targetItem = enabled[0]
    } else if (event.key === 'End') {
      event.preventDefault()
      targetItem = enabled[enabled.length - 1]
    }

    if (targetItem) {
      handleSelect(targetItem.id)
      itemRefs.current[targetItem.id]?.focus()
    }
  }

  return (
    <div
      ref={railRef}
      role="tablist"
      aria-label={ariaLabel}
      aria-orientation={orientation}
      data-testid={testId}
      data-overflow={overflowState !== 'none' ? overflowState : undefined}
      className={[
        'dkf-tabbar',
        orientation === 'vertical' ? 'dkf-tabbar--vertical' : null,
        size === 'sm' ? 'dkf-tabbar--sm' : null,
      ]
        .filter(Boolean)
        .join(' ')}
      onScroll={updateOverflowMask}
      onKeyDown={handleKeyDown}
    >
      {items.map(item => {
        const selected = item.id === value
        return (
          <button
            {...rippleProps({ disabled: item.disabled, tone: selected ? 'tinted' : 'neutral' })}
            key={item.id}
            ref={el => {
              itemRefs.current[item.id] = el
            }}
            type="button"
            role="tab"
            tabIndex={selected ? 0 : -1}
            disabled={item.disabled}
            aria-selected={selected}
            aria-controls={getPanelId ? getPanelId(item.id) : undefined}
            data-testid={`tab-item-${item.id}`}
            className="dkf-tab-item"
            onClick={() => handleSelect(item.id)}
          >
            {item.icon}
            <span className="dkf-label-reserve">
              <span className="dkf-label-reserve__text">{item.label}</span>
              <span aria-hidden="true" className="dkf-label-reserve__sizer">
                {item.label}
              </span>
            </span>
            {item.badge !== undefined ? <span className="dkf-tab-item__badge">{item.badge}</span> : null}
          </button>
        )
      })}
      {indicator.ready ? (
        <span
          ref={indicatorRef}
          aria-hidden="true"
          data-dir="forward"
          className={
            orientation === 'vertical' ? 'dkf-tabbar__indicator--vertical' : 'dkf-tabbar__indicator'
          }
          style={
            orientation === 'vertical'
              ? {
                  top: `${indicator.start}px`,
                  bottom: `${indicator.end}px`,
                }
              : {
                  left: `${indicator.start}px`,
                  right: `${indicator.end}px`,
                }
          }
        />
      ) : null}
    </div>
  )
}
