import { Select as BaseSelect } from '@base-ui/react/select'
import { Check, ChevronDown } from 'lucide-react'
import type { ReactNode } from 'react'

export interface SelectOption<T extends string = string> {
  readonly value: T
  readonly label: string
  readonly icon?: ReactNode
  readonly disabled?: boolean
}

export interface SelectProps<T extends string = string> {
  readonly options: readonly SelectOption<T>[]
  readonly value: T
  readonly onValueChange: (next: T) => void
  readonly placeholder?: string
  readonly size?: 'sm' | 'md' | 'lg'
  readonly disabled?: boolean
  readonly ariaLabel?: string
  readonly testId?: string
}

/**
 * Borderless recessed Select trigger paired with a Tier 1 acrylic dropdown popup
 * and KIRAKIRA's 3px left active accent pill indicator.
 */
export function Select<T extends string = string>({
  options,
  value,
  onValueChange,
  placeholder = 'Select…',
  size = 'md',
  disabled = false,
  ariaLabel,
  testId,
}: SelectProps<T>) {
  const selected = options.find(opt => opt.value === value)
  const triggerClass = [
    'dkf-select-trigger',
    size === 'sm' ? 'dkf-select-trigger--sm' : size === 'lg' ? 'dkf-select-trigger--lg' : null,
  ]
    .filter(Boolean)
    .join(' ')

  return (
    <BaseSelect.Root
      value={value}
      disabled={disabled}
      onValueChange={next => {
        if (next !== null) onValueChange(next as T)
      }}
    >
      <BaseSelect.Trigger
        aria-label={ariaLabel}
        data-testid={testId}
        className={triggerClass}
        style={disabled ? { opacity: 0.5, cursor: 'not-allowed' } : undefined}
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
      </BaseSelect.Trigger>

      <BaseSelect.Portal>
        <BaseSelect.Positioner
          alignItemWithTrigger={false}
          sideOffset={6}
          collisionPadding={16}
          style={{ zIndex: 'var(--dkf-z-popover)' }}
        >
          <BaseSelect.Popup className="dkf-acrylic dkf-acrylic--radius-md dkf-select-popup">
            <BaseSelect.List>
              {options.map(opt => (
                <BaseSelect.Item
                  key={opt.value}
                  value={opt.value}
                  disabled={opt.disabled}
                  data-testid={testId ? `${testId}-option-${opt.value}` : undefined}
                  className="dkf-option-item"
                >
                  <BaseSelect.ItemText>
                    <span style={{ display: 'inline-flex', alignItems: 'center', gap: '8px' }}>
                      {opt.icon}
                      <span>{opt.label}</span>
                    </span>
                  </BaseSelect.ItemText>
                  <BaseSelect.ItemIndicator style={{ display: 'inline-flex', color: 'var(--dkf-accent-text)' }}>
                    <Check size={14} strokeWidth={2.6} />
                  </BaseSelect.ItemIndicator>
                </BaseSelect.Item>
              ))}
            </BaseSelect.List>
          </BaseSelect.Popup>
        </BaseSelect.Positioner>
      </BaseSelect.Portal>
    </BaseSelect.Root>
  )
}
