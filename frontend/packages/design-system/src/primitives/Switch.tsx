import { Switch as BaseSwitch } from '@base-ui/react/switch'
import { useEffect, useId, useRef } from 'react'
import { attachRipple } from '../motion/ripple.ts'

export interface SwitchProps {
  readonly checked: boolean
  readonly onCheckedChange: (checked: boolean) => void
  readonly label: string
  readonly description?: string
  readonly disabled?: boolean
  readonly testId?: string
}

/**
 * KIRAKIRA-inspired borderless floating-ball switch row with feathered row ripple.
 */
export function Switch({
  checked,
  onCheckedChange,
  label,
  description,
  disabled = false,
  testId,
}: SwitchProps) {
  const id = useId()
  const rowRef = useRef<HTMLLabelElement>(null)

  useEffect(() => {
    if (!rowRef.current) return
    return attachRipple(rowRef.current, { disabled, tone: 'neutral' })
  }, [disabled])

  return (
    <label ref={rowRef} className="dkf-switch-row" htmlFor={id}>
      <span className="dkf-switch-row__text">
        <span className="dkf-switch-row__title">{label}</span>
        {description ? <span className="dkf-switch-row__desc">{description}</span> : null}
      </span>
      <BaseSwitch.Root
        id={id}
        checked={checked}
        onCheckedChange={onCheckedChange}
        disabled={disabled}
        data-testid={testId}
        className="dkf-switch"
      >
        <BaseSwitch.Thumb className="dkf-switch__thumb" />
      </BaseSwitch.Root>
    </label>
  )
}
