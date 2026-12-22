import { NumberField as BaseNumberField } from '@base-ui/react/number-field'
import { Minus, Plus } from 'lucide-react'
import { SoftIconButton } from '../actions/SoftIconButton.tsx'

export interface NumberFieldProps {
  readonly value: number | null
  readonly onValueChange: (next: number | null) => void
  readonly min?: number
  readonly max?: number
  readonly step?: number
  readonly disabled?: boolean
  readonly ariaLabel?: string
  readonly decrementLabel?: string
  readonly incrementLabel?: string
  readonly testId?: string
}

/**
 * Borderless recessed numeric stepper powered by `@base-ui/react/number-field`.
 */
export function NumberField({
  value,
  onValueChange,
  min,
  max,
  step = 1,
  disabled = false,
  ariaLabel = 'Number input',
  decrementLabel = 'Decrease',
  incrementLabel = 'Increase',
  testId = 'number-field',
}: NumberFieldProps) {
  return (
    <BaseNumberField.Root
      value={value}
      onValueChange={next => onValueChange(next)}
      min={min}
      max={max}
      step={step}
      disabled={disabled}
      data-testid={testId}
    >
      <BaseNumberField.Group className="dkf-number-field">
        <BaseNumberField.Decrement
          render={
            <SoftIconButton size="sm" label={decrementLabel} style={{ width: '28px', height: '28px' }}>
              <Minus size={14} />
            </SoftIconButton>
          }
        />
        <BaseNumberField.Input aria-label={ariaLabel} className="dkf-number-field__input" />
        <BaseNumberField.Increment
          render={
            <SoftIconButton size="sm" label={incrementLabel} style={{ width: '28px', height: '28px' }}>
              <Plus size={14} />
            </SoftIconButton>
          }
        />
        <span className="dkf-field__stripe" aria-hidden="true" />
      </BaseNumberField.Group>
    </BaseNumberField.Root>
  )
}
