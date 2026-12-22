import { Switch as BaseSwitch } from '@base-ui/react/switch'
import { useId } from 'react'
import { rippleProps } from '../../motion/ripple.ts'

export interface SwitchProps {
  readonly checked: boolean
  readonly onCheckedChange: (checked: boolean) => void
  readonly label?: string
  readonly description?: string
  readonly ariaLabel?: string
  readonly size?: 'sm' | 'md'
  readonly disabled?: boolean
  readonly testId?: string
}

/**
 * KIRAKIRA-inspired borderless floating-ball switch:
 * - Supports standalone compact inline toggle when `label` is omitted.
 * - Supports full settings row with O(1) delegated feathered neutral ripple when `label` is provided.
 */
export function Switch({
  checked,
  onCheckedChange,
  label,
  description,
  ariaLabel,
  size = 'md',
  disabled = false,
  testId,
}: SwitchProps) {
  const id = useId()

  const control = (
    <BaseSwitch.Root
      id={label ? id : undefined}
      aria-label={!label ? (ariaLabel ?? 'Toggle') : undefined}
      checked={checked}
      onCheckedChange={next => onCheckedChange(next)}
      disabled={disabled}
      data-testid={testId}
      data-dkf-ripple-passthrough={label ? 'true' : undefined}
      className="dkf-switch"
      style={size === 'sm' ? { transform: 'scale(0.86)', transformOrigin: 'center' } : undefined}
    >
      <BaseSwitch.Thumb className="dkf-switch__thumb" />
    </BaseSwitch.Root>
  )

  if (!label) {
    return control
  }

  return (
    <label
      {...rippleProps({ disabled, tone: 'neutral' })}
      className="dkf-switch-row"
      htmlFor={id}
      data-disabled={disabled ? 'true' : undefined}
    >
      <span className="dkf-switch-row__text">
        <span className="dkf-switch-row__title">{label}</span>
        {description ? <span className="dkf-switch-row__desc">{description}</span> : null}
      </span>
      {control}
    </label>
  )
}
