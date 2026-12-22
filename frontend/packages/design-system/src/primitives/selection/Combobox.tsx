import { Popover as BasePopover } from '@base-ui/react/popover'
import { Check, ChevronDown, Search, X } from 'lucide-react'
import { useId, useMemo, useRef, useState, type KeyboardEvent } from 'react'
import { SoftIconButton } from '../actions/SoftIconButton.tsx'

export interface ComboboxOption<T extends string = string> {
  readonly value: T
  readonly label: string
  readonly subtitle?: string
  readonly keywords?: readonly string[]
}

export interface ComboboxProps<T extends string = string> {
  readonly items: readonly ComboboxOption<T>[]
  readonly value: T | null
  readonly onValueChange: (next: T | null) => void
  readonly placeholder?: string
  readonly emptyText?: string
  readonly clearLabel?: string
  readonly disabled?: boolean
  readonly ariaLabel?: string
  readonly testId?: string
}

/**
 * Filterable borderless Combobox with CJK IME composition safety, keyboard arrow selection,
 * and Tier 1 specular acrylic suggestion popup (`@user`, `#topic#`, co-creator search).
 */
export function Combobox<T extends string = string>({
  items,
  value,
  onValueChange,
  placeholder = 'Search or select…',
  emptyText = 'No matching options',
  clearLabel = 'Clear selection',
  disabled = false,
  ariaLabel = 'Combobox',
  testId = 'combobox',
}: ComboboxProps<T>) {
  const listboxId = useId()
  const anchorRef = useRef<HTMLDivElement>(null)
  const inputRef = useRef<HTMLInputElement>(null)
  const compositionEndedAtRef = useRef(0)

  const selectedItem = useMemo(() => items.find(i => i.value === value) ?? null, [items, value])
  const [open, setOpen] = useState(false)
  const [query, setQuery] = useState('')
  const [activeIndex, setActiveIndex] = useState(0)

  const filtered = useMemo(() => {
    const q = query.trim().toLowerCase()
    if (!q) return items
    return items.filter(item => {
      if (item.label.toLowerCase().includes(q)) return true
      if (item.subtitle?.toLowerCase().includes(q)) return true
      return item.keywords?.some(k => k.toLowerCase().includes(q)) ?? false
    })
  }, [items, query])

  const commitItem = (item: ComboboxOption<T>) => {
    onValueChange(item.value)
    setQuery('')
    setOpen(false)
  }

  const handleKeyDown = (event: KeyboardEvent<HTMLInputElement>) => {
    const nativeEvent = event.nativeEvent as globalThis.KeyboardEvent
    const recentlyEndedIme = performance.now() - compositionEndedAtRef.current < 16
    if (nativeEvent.isComposing || event.keyCode === 229 || recentlyEndedIme) return

    if (event.key === 'ArrowDown') {
      event.preventDefault()
      if (!open) {
        setOpen(true)
        setActiveIndex(0)
      } else if (filtered.length > 0) {
        setActiveIndex(prev => (prev + 1) % filtered.length)
      }
    } else if (event.key === 'ArrowUp') {
      event.preventDefault()
      if (open && filtered.length > 0) {
        setActiveIndex(prev => (prev - 1 + filtered.length) % filtered.length)
      }
    } else if (event.key === 'Enter' && open) {
      const candidate = filtered[activeIndex]
      if (candidate) {
        event.preventDefault()
        commitItem(candidate)
      }
    } else if (event.key === 'Escape' && open) {
      event.preventDefault()
      setOpen(false)
      setQuery('')
    }
  }

  const displayValue = open ? query : (selectedItem?.label ?? '')

  return (
    <BasePopover.Root
      open={open}
      onOpenChange={next => {
        if (disabled) return
        setOpen(next)
        if (!next) setQuery('')
      }}
    >
      <div
        ref={anchorRef}
        data-testid={testId}
        className="dkf-combobox"
        style={disabled ? { opacity: 0.5, pointerEvents: 'none' } : undefined}
        onClick={() => {
          if (!disabled) {
            setOpen(true)
            inputRef.current?.focus()
          }
        }}
      >
        <Search size={15} style={{ color: 'var(--dkf-icon-color)', flexShrink: 0 }} />
        <input
          ref={inputRef}
          type="text"
          role="combobox"
          aria-expanded={open}
          aria-controls={listboxId}
          aria-autocomplete="list"
          aria-label={ariaLabel}
          disabled={disabled}
          value={displayValue}
          placeholder={selectedItem ? selectedItem.label : placeholder}
          data-testid={`${testId}-input`}
          className="dkf-field__input"
          onFocus={() => {
            if (!disabled) {
              setOpen(true)
              setActiveIndex(0)
            }
          }}
          onChange={e => {
            setQuery(e.target.value)
            setOpen(true)
            setActiveIndex(0)
          }}
          onCompositionEnd={() => {
            compositionEndedAtRef.current = performance.now()
          }}
          onKeyDown={handleKeyDown}
        />
        {selectedItem && !open ? (
          <SoftIconButton
            size="sm"
            label={clearLabel}
            onClick={e => {
              e.stopPropagation()
              onValueChange(null)
              setQuery('')
              inputRef.current?.focus()
            }}
            style={{ width: '24px', height: '24px' }}
          >
            <X size={13} />
          </SoftIconButton>
        ) : (
          <span
            aria-hidden="true"
            className="dkf-select-trigger__chevron"
            style={{ transform: open ? 'rotate(180deg)' : undefined }}
          >
            <ChevronDown size={15} />
          </span>
        )}
        <span className="dkf-field__stripe" aria-hidden="true" />
      </div>

      <BasePopover.Portal>
        <BasePopover.Positioner
          anchor={anchorRef}
          side="bottom"
          align="start"
          sideOffset={6}
          collisionPadding={16}
          style={{ zIndex: 'var(--dkf-z-popover)' }}
        >
          <BasePopover.Popup
            id={listboxId}
            role="listbox"
            initialFocus={false}
            className="dkf-acrylic dkf-acrylic--radius-md dkf-select-popup"
          >
            {filtered.length === 0 ? (
              <div className="dkf-combobox__empty">{emptyText}</div>
            ) : (
              filtered.map((item, idx) => {
                const isSelected = item.value === value
                const isHighlighted = idx === activeIndex
                return (
                  <div
                    key={item.value}
                    role="option"
                    aria-selected={isSelected}
                    data-selected={isSelected ? '' : undefined}
                    data-highlighted={isHighlighted ? '' : undefined}
                    data-testid={`${testId}-option-${item.value}`}
                    className="dkf-option-item"
                    onMouseEnter={() => setActiveIndex(idx)}
                    onMouseDown={e => {
                      e.preventDefault()
                      commitItem(item)
                    }}
                  >
                    <span style={{ display: 'flex', flexDirection: 'column', minWidth: 0 }}>
                      <span>{item.label}</span>
                      {item.subtitle ? (
                        <span style={{ fontSize: '11.5px', color: 'var(--dkf-text-3)', fontWeight: 500 }}>
                          {item.subtitle}
                        </span>
                      ) : null}
                    </span>
                    {isSelected ? (
                      <Check size={14} strokeWidth={2.6} style={{ color: 'var(--dkf-accent-text)', flexShrink: 0 }} />
                    ) : null}
                  </div>
                )
              })
            )}
          </BasePopover.Popup>
        </BasePopover.Positioner>
      </BasePopover.Portal>
    </BasePopover.Root>
  )
}
