import { useCallback, useEffect, useLayoutEffect, useRef, useState } from 'react'
import { attachRipple } from '../motion/ripple.ts'

export interface TabBarItem<T extends string = string> {
  readonly id: T
  readonly label: string
}

export type TabSlideDirection = 'forward' | 'backward'

export interface TabBarProps<T extends string = string> {
  readonly items: readonly TabBarItem<T>[]
  readonly value: T
  readonly onValueChange: (id: T, direction: TabSlideDirection) => void
  readonly ariaLabel: string
}

/**
 * KIRAKIRA open borderless horizontal TabBar with a sliding 3px rounded accent capsule indicator.
 */
export function TabBar<T extends string = string>({
  items,
  value,
  onValueChange,
  ariaLabel,
}: TabBarProps<T>) {
  const railRef = useRef<HTMLDivElement>(null)
  const itemRefs = useRef<Record<string, HTMLButtonElement | null>>({})
  const [indicator, setIndicator] = useState<{ x: number; width: number; ready: boolean }>({
    x: 0,
    width: 0,
    ready: false,
  })

  const measure = useCallback(() => {
    const activeEl = itemRefs.current[value]
    if (!activeEl) return
    const itemWidth = activeEl.offsetWidth
    const pillWidth = Math.min(26, Math.max(18, Math.round(itemWidth * 0.44)))
    const x = activeEl.offsetLeft + (itemWidth - pillWidth) / 2
    setIndicator({ x, width: pillWidth, ready: true })
  }, [value])

  useLayoutEffect(() => {
    measure()
  }, [measure, items])

  useEffect(() => {
    if (!railRef.current || typeof ResizeObserver === 'undefined') return
    const ro = new ResizeObserver(() => measure())
    ro.observe(railRef.current)
    return () => ro.disconnect()
  }, [measure])

  const handleSelect = (nextId: T) => {
    if (nextId === value) return
    const prevIdx = items.findIndex(i => i.id === value)
    const nextIdx = items.findIndex(i => i.id === nextId)
    const direction: TabSlideDirection = nextIdx >= prevIdx ? 'forward' : 'backward'
    onValueChange(nextId, direction)
  }

  return (
    <div ref={railRef} className="dkf-tabbar" role="tablist" aria-label={ariaLabel}>
      {items.map(item => (
        <TabTrigger
          key={item.id}
          item={item}
          selected={item.id === value}
          onSelect={() => handleSelect(item.id)}
          bindRef={el => {
            itemRefs.current[item.id] = el
          }}
        />
      ))}
      {indicator.ready ? (
        <span
          aria-hidden="true"
          className="dkf-tabbar__indicator"
          style={{
            transform: `translate3d(${indicator.x}px, 0, 0)`,
            width: `${indicator.width}px`,
          }}
        />
      ) : null}
    </div>
  )
}

function TabTrigger({
  item,
  selected,
  onSelect,
  bindRef,
}: {
  readonly item: TabBarItem
  readonly selected: boolean
  readonly onSelect: () => void
  readonly bindRef: (el: HTMLButtonElement | null) => void
}) {
  const ref = useRef<HTMLButtonElement | null>(null)

  useLayoutEffect(() => {
    bindRef(ref.current)
    if (!ref.current) return
    return attachRipple(ref.current, { tone: selected ? 'tinted' : 'neutral' })
  }, [bindRef, selected])

  return (
    <button
      ref={ref}
      type="button"
      role="tab"
      aria-selected={selected}
      data-testid={`tab-item-${item.id}`}
      className="dkf-tab-item"
      onClick={onSelect}
    >
      {item.label}
    </button>
  )
}
