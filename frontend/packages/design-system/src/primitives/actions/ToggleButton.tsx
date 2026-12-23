import { Toggle as BaseToggle } from '@base-ui/react/toggle'
import { ToggleGroup as BaseToggleGroup } from '@base-ui/react/toggle-group'
import { createContext, useContext, type ReactNode } from 'react'
import { rippleProps } from '../../motion/ripple.ts'
import type { ControlSize } from '../control-contract.ts'

const ToggleGroupSizeContext = createContext<ControlSize>('sm')

export interface ToggleButtonProps {
  readonly value?: string
  readonly pressed?: boolean
  readonly defaultPressed?: boolean
  readonly onPressedChange?: (pressed: boolean) => void
  readonly size?: ControlSize
  readonly disabled?: boolean
  readonly ariaLabel?: string
  readonly className?: string
  readonly testId?: string
  readonly children: ReactNode
}

export function ToggleButton({
  value,
  pressed,
  defaultPressed,
  onPressedChange,
  size,
  disabled = false,
  ariaLabel,
  className,
  testId,
  children,
}: ToggleButtonProps) {
  const groupSize = useContext(ToggleGroupSizeContext)
  const resolvedSize = size ?? groupSize

  return (
    <BaseToggle
      {...rippleProps({ disabled, tone: 'tinted' })}
      value={value}
      pressed={pressed}
      defaultPressed={defaultPressed}
      onPressedChange={next => onPressedChange?.(next)}
      disabled={disabled}
      aria-label={ariaLabel}
      data-testid={testId}
      className={[
        'dkf-toggle-btn',
        resolvedSize === 'sm'
          ? 'dkf-toggle-btn--sm'
          : resolvedSize === 'lg'
            ? 'dkf-toggle-btn--lg'
            : null,
        className,
      ]
        .filter(Boolean)
        .join(' ')}
    >
      {typeof children === 'string' || typeof children === 'number' ? (
        <span className="dkf-label-reserve">
          <span className="dkf-label-reserve__text">{children}</span>
          <span aria-hidden="true" className="dkf-label-reserve__sizer">
            {children}
          </span>
        </span>
      ) : (
        children
      )}
    </BaseToggle>
  )
}

export interface ToggleGroupProps {
  readonly value: readonly string[]
  readonly onValueChange: (next: string[]) => void
  readonly multiple?: boolean
  readonly size?: ControlSize
  readonly disabled?: boolean
  readonly ariaLabel?: string
  readonly className?: string
  readonly testId?: string
  readonly children: ReactNode
}

export function ToggleGroup({
  value,
  onValueChange,
  multiple = true,
  size = 'sm',
  disabled = false,
  ariaLabel,
  className,
  testId,
  children,
}: ToggleGroupProps) {
  return (
    <ToggleGroupSizeContext.Provider value={size}>
      <BaseToggleGroup
        value={[...value]}
        onValueChange={next => onValueChange(next)}
        multiple={multiple}
        disabled={disabled}
        aria-label={ariaLabel}
        data-testid={testId}
        className={['dkf-toggle-group', className].filter(Boolean).join(' ')}
      >
        {children}
      </BaseToggleGroup>
    </ToggleGroupSizeContext.Provider>
  )
}
