import { Combobox as BaseCombobox } from '@base-ui/react/combobox'
import { Check, ChevronDown, Loader2, Search, X } from 'lucide-react'
import { useEffect, useMemo, useRef, type ReactNode } from 'react'
import { attachRipple } from '../../motion/ripple.ts'
import {
  useDesignSystemMessages,
  useFieldControl,
  type ControlSize,
} from '../control-contract.ts'
import { ScrollArea } from '../navigation/ScrollArea.tsx'

function RippleComboboxItem<T extends string>({
  item,
  testId,
}: {
  readonly item: ComboboxOption<T>
  readonly testId: string
}) {
  const ref = useRef<HTMLDivElement | null>(null)
  useEffect(() => {
    if (!ref.current) return
    return attachRipple(ref.current, { disabled: item.disabled, tone: 'tinted' })
  }, [item.disabled])

  return (
    <BaseCombobox.Item
      ref={ref}
      value={item.value}
      disabled={item.disabled}
      data-testid={testId}
      className="dkf-option-item"
    >
      <span style={{ display: 'inline-flex', alignItems: 'center', gap: '9px', minWidth: 0, flex: 1 }}>
        {item.leading ? <span style={{ flexShrink: 0, display: 'inline-flex' }}>{item.leading}</span> : null}
        <span style={{ display: 'flex', flexDirection: 'column', minWidth: 0 }}>
          <span className="dkf-option-item__label">{item.label}</span>
          {item.subtitle ? (
            <span className="dkf-option-item__subtitle">{item.subtitle}</span>
          ) : null}
        </span>
      </span>
      <BaseCombobox.ItemIndicator style={{ display: 'inline-flex', color: 'var(--dkf-accent-text)', flexShrink: 0 }}>
        <Check size={14} strokeWidth={2.6} />
      </BaseCombobox.ItemIndicator>
    </BaseCombobox.Item>
  )
}

export interface ComboboxOption<T extends string = string> {
  readonly value: T
  readonly label: string
  readonly subtitle?: string
  readonly leading?: ReactNode
  readonly keywords?: readonly string[]
  readonly disabled?: boolean
}

export interface ComboboxOptionGroup<T extends string = string> {
  readonly id?: string
  readonly label: string
  readonly items: readonly ComboboxOption<T>[]
}

interface ComboboxBaseProps<T extends string = string> {
  readonly id?: string
  readonly items?: readonly ComboboxOption<T>[]
  readonly groups?: readonly ComboboxOptionGroup<T>[]
  readonly placeholder?: string
  readonly emptyText?: string
  readonly clearLabel?: string
  readonly size?: ControlSize
  readonly invalid?: boolean
  readonly loading?: boolean
  readonly disabled?: boolean
  readonly inputValue?: string
  readonly onInputValueChange?: (query: string) => void
  readonly ariaLabel?: string
  readonly testId?: string
}

export interface SingleComboboxProps<T extends string = string> extends ComboboxBaseProps<T> {
  readonly multiple?: false
  readonly value: T | null
  readonly onValueChange: (next: T | null) => void
}

export interface MultiComboboxProps<T extends string = string> extends ComboboxBaseProps<T> {
  readonly multiple: true
  readonly value: readonly T[]
  readonly onValueChange: (next: T[]) => void
}

export type ComboboxProps<T extends string = string> =
  | SingleComboboxProps<T>
  | MultiComboboxProps<T>

function matchesOption<T extends string>(item: ComboboxOption<T>, rawQuery: string): boolean {
  const q = rawQuery.trim().toLowerCase()
  if (!q) return true
  if (item.label.toLowerCase().includes(q)) return true
  if (item.value.toLowerCase().includes(q)) return true
  if (item.subtitle?.toLowerCase().includes(q)) return true
  return item.keywords?.some(k => k.toLowerCase().includes(q)) ?? false
}

/**
 * Headless-accessible borderless Combobox powered by `@base-ui/react/combobox`:
 * - Complete WAI-ARIA `aria-activedescendant`, `Combobox.Status` live reader announcements,
 *   keyboard arrow scroll-into-view, and preserved input value when re-focusing to refine queries.
 * - Supports both single-select and `multiple` chip-select modes, grouped options, leading
 *   avatar/icon slots, `loading` async search indicator, `<Field>` integration, and `ScrollArea` popup.
 */
export function Combobox<T extends string = string>(props: ComboboxProps<T>) {
  const {
    id: propId,
    items,
    groups,
    placeholder,
    emptyText,
    clearLabel,
    size = 'md',
    invalid: propInvalid,
    loading = false,
    disabled: propDisabled,
    inputValue,
    onInputValueChange,
    ariaLabel = 'Combobox',
    testId = 'combobox',
  } = props

  const messages = useDesignSystemMessages()
  const fieldCtrl = useFieldControl({
    id: propId,
    invalid: propInvalid,
    disabled: propDisabled,
  })
  const anchorRef = useRef<HTMLDivElement>(null)

  const flatOptions = useMemo<readonly ComboboxOption<T>[]>(() => {
    if (groups && groups.length > 0) {
      return groups.flatMap(g => g.items)
    }
    return items ?? []
  }, [groups, items])

  const optionByValue = useMemo(() => {
    const map = new Map<T, ComboboxOption<T>>()
    for (const opt of flatOptions) {
      map.set(opt.value, opt)
    }
    return map
  }, [flatOptions])

  const baseItems = useMemo(() => {
    if (groups && groups.length > 0) {
      return groups.map(g => ({
        value: g.label,
        items: g.items.map(i => i.value),
      }))
    }
    return flatOptions.map(i => i.value)
  }, [flatOptions, groups])

  const filterFn = (itemValue: T, query: string) => {
    const opt = optionByValue.get(itemValue)
    return opt ? matchesOption(opt, query) : String(itemValue).toLowerCase().includes(query.toLowerCase())
  }

  const itemToStringLabel = (itemValue: T) => optionByValue.get(itemValue)?.label ?? String(itemValue)

  const containerClass = [
    'dkf-combobox',
    props.multiple ? 'dkf-combobox--multiple' : null,
    size === 'sm' ? 'dkf-combobox--sm' : size === 'lg' ? 'dkf-combobox--lg' : null,
  ]
    .filter(Boolean)
    .join(' ')

  const renderOptionNode = (val: T) => {
    const item = optionByValue.get(val)
    if (!item) return null
    return (
      <RippleComboboxItem
        key={item.value}
        item={item}
        testId={`${testId}-option-${item.value}`}
      />
    )
  }

  const popupContent = (
    <BaseCombobox.Portal>
      <BaseCombobox.Positioner
        anchor={anchorRef}
        side="bottom"
        align="start"
        sideOffset={6}
        collisionPadding={16}
        style={{ zIndex: 'var(--dkf-z-popover)' }}
      >
        <BaseCombobox.Popup
          data-testid={`${testId}-popup`}
          className="dkf-acrylic dkf-acrylic--radius-md dkf-select-popup"
        >
          <ScrollArea maxHeight={256}>
            {loading ? (
              <div className="dkf-combobox__empty" data-testid={`${testId}-loading`}>
                <Loader2 size={15} style={{ animation: 'dkf-spin 0.75s linear infinite', display: 'inline-block', marginRight: '6px', verticalAlign: '-2px' }} />
                <span>{messages.loading}</span>
              </div>
            ) : null}
            <BaseCombobox.Empty className="dkf-combobox__empty">
              {loading ? null : (emptyText ?? messages.noMatches)}
            </BaseCombobox.Empty>
            <BaseCombobox.List>
              {groups && groups.length > 0
                ? (group: { value: string; items: readonly T[] }) => (
                    <BaseCombobox.Group key={group.value} items={group.items}>
                      <BaseCombobox.GroupLabel className="dkf-option-group-label">
                        {group.value}
                      </BaseCombobox.GroupLabel>
                      <BaseCombobox.Collection>
                        {(val: T) => renderOptionNode(val)}
                      </BaseCombobox.Collection>
                    </BaseCombobox.Group>
                  )
                : (val: T) => renderOptionNode(val)}
            </BaseCombobox.List>
          </ScrollArea>
          <BaseCombobox.Status className="dkf-sr-only" />
        </BaseCombobox.Popup>
      </BaseCombobox.Positioner>
    </BaseCombobox.Portal>
  )

  if (props.multiple) {
    return (
      <BaseCombobox.Root
        multiple
        items={baseItems as any}
        value={[...props.value]}
        disabled={fieldCtrl.disabled}
        autoHighlight
        filter={onInputValueChange ? null : (filterFn as any)}
        inputValue={inputValue}
        onInputValueChange={onInputValueChange ? next => onInputValueChange(next) : undefined}
        itemToStringLabel={itemToStringLabel}
        onValueChange={next => props.onValueChange(next as T[])}
      >
        <div
          ref={anchorRef}
          data-testid={testId}
          data-invalid={fieldCtrl.invalid ? 'true' : undefined}
          data-disabled={fieldCtrl.disabled ? 'true' : undefined}
          className={containerClass}
        >
          <Search size={15} style={{ color: 'var(--dkf-icon-color)', flexShrink: 0 }} />
          <BaseCombobox.Chips className="dkf-combobox__chips">
            {props.value.map(val => {
              const opt = optionByValue.get(val)
              return (
                <BaseCombobox.Chip
                  key={val}
                  data-testid={`${testId}-chip-${val}`}
                  className="dkf-tag"
                >
                  <span>{opt?.label ?? val}</span>
                  <BaseCombobox.ChipRemove
                    aria-label={`${messages.removeTag} ${opt?.label ?? val}`}
                    className="dkf-tag__remove"
                  >
                    <X size={11} strokeWidth={2.6} />
                  </BaseCombobox.ChipRemove>
                </BaseCombobox.Chip>
              )
            })}
            <BaseCombobox.Input
              ref={el => fieldCtrl.bindFocusTarget(el)}
              id={fieldCtrl.id}
              aria-label={ariaLabel}
              aria-invalid={fieldCtrl.invalid || undefined}
              aria-describedby={fieldCtrl.ariaDescribedBy}
              placeholder={props.value.length === 0 ? (placeholder ?? messages.searchPlaceholder) : ''}
              data-testid={`${testId}-input`}
              className="dkf-combobox__chip-input"
            />
          </BaseCombobox.Chips>
          <BaseCombobox.Trigger
            aria-label={ariaLabel}
            className="dkf-combobox__icon-btn"
            tabIndex={-1}
          >
            <ChevronDown size={15} />
          </BaseCombobox.Trigger>
          <span className="dkf-field__stripe" aria-hidden="true" />
        </div>
        {popupContent}
      </BaseCombobox.Root>
    )
  }

  return (
    <BaseCombobox.Root
      items={baseItems as any}
      value={props.value}
      disabled={fieldCtrl.disabled}
      autoHighlight
      filter={onInputValueChange ? null : (filterFn as any)}
      inputValue={inputValue}
      onInputValueChange={onInputValueChange ? next => onInputValueChange(next) : undefined}
      itemToStringLabel={itemToStringLabel}
      onValueChange={next => props.onValueChange((next as T | null) ?? null)}
    >
      <div
        ref={anchorRef}
        data-testid={testId}
        data-invalid={fieldCtrl.invalid ? 'true' : undefined}
        data-disabled={fieldCtrl.disabled ? 'true' : undefined}
        className={containerClass}
      >
        <Search size={15} style={{ color: 'var(--dkf-icon-color)', flexShrink: 0 }} />
        <BaseCombobox.Input
          ref={el => fieldCtrl.bindFocusTarget(el)}
          id={fieldCtrl.id}
          aria-label={ariaLabel}
          aria-invalid={fieldCtrl.invalid || undefined}
          aria-describedby={fieldCtrl.ariaDescribedBy}
          placeholder={placeholder ?? messages.searchPlaceholder}
          data-testid={`${testId}-input`}
          className="dkf-field__input"
        />
        {loading ? (
          <Loader2
            size={14}
            aria-hidden="true"
            style={{ color: 'var(--dkf-accent-text)', animation: 'dkf-spin 0.75s linear infinite', flexShrink: 0 }}
          />
        ) : null}
        {props.value !== null && !fieldCtrl.disabled ? (
          <BaseCombobox.Clear
            aria-label={clearLabel ?? messages.clear}
            data-testid={`${testId}-clear`}
            className="dkf-combobox__icon-btn"
          >
            <X size={13} />
          </BaseCombobox.Clear>
        ) : null}
        <BaseCombobox.Trigger
          aria-label={ariaLabel}
          className="dkf-combobox__icon-btn dkf-select-trigger__chevron"
          tabIndex={-1}
        >
          <ChevronDown size={15} />
        </BaseCombobox.Trigger>
        <span className="dkf-field__stripe" aria-hidden="true" />
      </div>
      {popupContent}
    </BaseCombobox.Root>
  )
}
