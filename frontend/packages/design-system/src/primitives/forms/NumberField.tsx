import { NumberField as BaseNumberField } from '@base-ui/react/number-field'
import { Minus, Plus } from 'lucide-react'
import { SoftIconButton } from '../actions/SoftIconButton.tsx'
import {
  useDesignSystemMessages,
  useFieldControl,
  useValidationShake,
  type ControlSize,
} from '../control-contract.ts'

export interface NumberFieldProps {
  readonly id?: string
  readonly value: number | null
  readonly onValueChange: (next: number | null) => void
  readonly min?: number
  readonly max?: number
  readonly step?: number
  readonly size?: ControlSize
  readonly invalid?: boolean
  readonly shakeTrigger?: number
  readonly disabled?: boolean
  readonly prefix?: string
  readonly ariaLabel?: string
  readonly decrementLabel?: string
  readonly incrementLabel?: string
  readonly compact?: boolean
  readonly testId?: string
}

/**
 * Borderless recessed numeric stepper powered by `@base-ui/react/number-field`,
 * aligned to the `32 / 38 / 44px` control grid, integrated with `<Field>`,
 * unified `InputShell` focus/headshake feedback, and standard `xs`/`sm` SoftIconButtons.
 */
export function NumberField({
  id: propId,
  value,
  onValueChange,
  min,
  max,
  step = 1,
  size = 'md',
  invalid: propInvalid,
  shakeTrigger = 0,
  disabled: propDisabled,
  prefix,
  ariaLabel = 'Number input',
  decrementLabel,
  incrementLabel,
  compact = false,
  testId = 'number-field',
}: NumberFieldProps) {
  const messages = useDesignSystemMessages()
  const fieldCtrl = useFieldControl({
    id: propId,
    invalid: propInvalid,
    disabled: propDisabled,
  })
  const { shakeParity } = useValidationShake(shakeTrigger)
  const stepBtnSize = size === 'lg' ? 'sm' : 'xs'

  return (
    <BaseNumberField.Root
      id={fieldCtrl.id}
      value={value}
      onValueChange={next => onValueChange(next)}
      min={min}
      max={max}
      step={step}
      disabled={fieldCtrl.disabled}
      data-testid={testId}
    >
      <BaseNumberField.Group
        data-invalid={fieldCtrl.invalid ? 'true' : undefined}
        data-dkf-shake={shakeParity}
        className={[
          'dkf-input-shell',
          'dkf-number-field',
          size === 'sm' ? 'dkf-number-field--sm' : size === 'lg' ? 'dkf-number-field--lg' : null,
          compact ? 'dkf-number-field--compact' : null,
        ]
          .filter(Boolean)
          .join(' ')}
      >
        {!compact ? (
          <BaseNumberField.Decrement
            render={
              <SoftIconButton size={stepBtnSize} label={decrementLabel ?? messages.decrease}>
                <Minus size={13} />
              </SoftIconButton>
            }
          />
        ) : null}
        {prefix ? <span className="dkf-number-field__prefix">{prefix}</span> : null}
        <BaseNumberField.Input
          ref={el => fieldCtrl.bindFocusTarget(el)}
          aria-label={ariaLabel}
          aria-invalid={fieldCtrl.invalid || undefined}
          aria-describedby={fieldCtrl.ariaDescribedBy}
          className="dkf-number-field__input"
        />
        {!compact ? (
          <BaseNumberField.Increment
            render={
              <SoftIconButton size={stepBtnSize} label={incrementLabel ?? messages.increase}>
                <Plus size={13} />
              </SoftIconButton>
            }
          />
        ) : null}
        <span className="dkf-field__stripe" aria-hidden="true" />
      </BaseNumberField.Group>
    </BaseNumberField.Root>
  )
}
