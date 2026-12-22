import { Select as BaseSelect } from '@base-ui/react/select'
import { Check, ChevronDown } from 'lucide-react'
import { useEffect, useMemo, useRef, type ReactNode } from 'react'
import { attachRipple } from '../../motion/ripple.ts'
import { useFieldControl, type ControlSize } from '../control-contract.ts'
import { ScrollArea } from '../navigation/ScrollArea.tsx'

function RippleSelectOption<T extends string>({
  opt,
  testId,
}: {
  readonly opt: SelectOption<T>
  readonly testId?: string
}) {
  const ref = useRef<HTMLDivElement | null>(null)
  useEffect(() => {
    if (!ref.current) return
    return attachRipple(ref.current, { disabled: opt.disabled, tone: 'tinted' })
  }, [opt.disabled])

  return (
    <BaseSelect.Item
      ref={ref}
      value={opt.value}
      disabled={opt.disabled}
      data-testid={testId}
      className="dkf-option-item"
    >
      <BaseSelect.ItemText>
        <span style={{ display: 'inline-flex', alignItems: 'center', gap: '8px', minWidth: 0 }}>
          {opt.icon}
          <span style={{ display: 'flex', flexDirection: 'column', minWidth: 0 }}>
            <span className="dkf-option-item__label">{opt.label}</span>
            {opt.subtitle ? <span className="dkf-option-item__subtitle">{opt.subtitle}</span> : null}
          </span>
        </span>
      </BaseSelect.ItemText>
      <BaseSelect.ItemIndicator style={{ display: 'inline-flex', color: 'var(--dkf-accent-text)', flexShrink: 0 }}>
        <Check size={14} strokeWidth={2.6} />
      </BaseSelect.ItemIndicator>
    </BaseSelect.Item>
  )
}

export interface SelectOption<T extends string = string> {
  readonly value: T
  readonly label: string
  readonly subtitle?: string
  readonly icon?: ReactNode
  readonly disabled?: boolean
}

export interface SelectOptionGroup<T extends string = string> {
  readonly id?: string
  readonly label: string
  readonly options: readonly SelectOption<T>[]
}

export interface SelectProps<T extends string = string> {
  readonly id?: string
  readonly options?: readonly SelectOption<T>[]
  readonly groups?: readonly SelectOptionGroup<T>[]
  readonly value: T
  readonly onValueChange: (next: T) => void
  readonly placeholder?: string
  readonly size?: ControlSize
  readonly fullWidth?: boolean
  readonly invalid?: boolean
  readonly disabled?: boolean
  readonly ariaLabel?: string
  readonly testId?: string
}

/**
 * Borderless recessed Select trigger paired with a Tier 1 acrylic dropdown popup,
 * custom thin `ScrollArea`, option group support, `<Field>` integration (error stripe + label focus),
 * and KIRAKIRA's 3px left active accent pill indicator.
 */
export function Select<T extends string = string>({
  id: propId,
  options,
  groups,
  value,
  onValueChange,
  placeholder = 'Select…',
  size = 'md',
  fullWidth = false,
  invalid: propInvalid,
  disabled: propDisabled,
  ariaLabel,
  testId,
}: SelectProps<T>) {
  const fieldCtrl = useFieldControl({
    id: propId,
    invalid: propInvalid,
    disabled: propDisabled,
  })

  const flatOptions = useMemo<readonly SelectOption<T>[]>(() => {
    if (groups && groups.length > 0) {
      return groups.flatMap(g => g.options)
    }
    return options ?? []
  }, [groups, options])

  const selected = flatOptions.find(opt => opt.value === value)
  const triggerClass = [
    'dkf-select-trigger',
    size === 'sm' ? 'dkf-select-trigger--sm' : size === 'lg' ? 'dkf-select-trigger--lg' : null,
    fullWidth ? 'dkf-select-trigger--full' : null,
  ]
    .filter(Boolean)
    .join(' ')

  const triggerRef = useRef<HTMLButtonElement | null>(null)
  useEffect(() => {
    if (!triggerRef.current) return
    return attachRipple(triggerRef.current, { disabled: fieldCtrl.disabled, tone: 'tinted' })
  }, [fieldCtrl.disabled])

  const renderItem = (opt: SelectOption<T>) => (
    <RippleSelectOption
      key={opt.value}
      opt={opt}
      testId={testId ? `${testId}-option-${opt.value}` : undefined}
    />
  )

  return (
    <BaseSelect.Root
      id={fieldCtrl.id}
      value={value}
      disabled={fieldCtrl.disabled}
      onValueChange={next => {
        if (next !== null) onValueChange(next as T)
      }}
    >
      <BaseSelect.Trigger
        ref={el => {
          triggerRef.current = el as HTMLButtonElement | null
          fieldCtrl.bindFocusTarget(el)
        }}
        aria-label={ariaLabel}
        aria-invalid={fieldCtrl.invalid || undefined}
        aria-describedby={fieldCtrl.ariaDescribedBy}
        data-invalid={fieldCtrl.invalid ? 'true' : undefined}
        data-testid={testId}
        className={triggerClass}
        style={fieldCtrl.disabled ? { opacity: 0.5, cursor: 'not-allowed' } : undefined}
      >
        <span
          style={{
            display: 'inline-flex',
            alignItems: 'center',
            gap: '7px',
            minWidth: 0,
            overflow: 'hidden',
            textOverflow: 'ellipsis',
            whiteSpace: 'nowrap',
            color: selected ? 'var(--dkf-text-1)' : 'var(--dkf-text-3)',
          }}
        >
          {selected?.icon}
          <span>{selected ? selected.label : placeholder}</span>
        </span>
        <BaseSelect.Icon className="dkf-select-trigger__chevron">
          <ChevronDown size={15} />
        </BaseSelect.Icon>
        <span className="dkf-field__stripe" aria-hidden="true" />
      </BaseSelect.Trigger>

      <BaseSelect.Portal>
        <BaseSelect.Positioner
          alignItemWithTrigger={false}
          sideOffset={6}
          collisionPadding={16}
          style={{ zIndex: 'var(--dkf-z-popover)' }}
        >
          <BaseSelect.Popup className="dkf-acrylic dkf-acrylic--radius-md dkf-select-popup">
            <ScrollArea maxHeight={264}>
              <BaseSelect.List>
                {groups && groups.length > 0
                  ? groups.map(group => (
                      <BaseSelect.Group key={group.id ?? group.label}>
                        <BaseSelect.GroupLabel className="dkf-option-group-label">
                          {group.label}
                        </BaseSelect.GroupLabel>
                        {group.options.map(renderItem)}
                      </BaseSelect.Group>
                    ))
                  : flatOptions.map(renderItem)}
              </BaseSelect.List>
            </ScrollArea>
          </BaseSelect.Popup>
        </BaseSelect.Positioner>
      </BaseSelect.Portal>
    </BaseSelect.Root>
  )
}
