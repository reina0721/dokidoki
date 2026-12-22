import { Field as BaseField } from '@base-ui/react/field'
import { Fieldset as BaseFieldset } from '@base-ui/react/fieldset'
import type { ReactNode } from 'react'

export interface FieldProps {
  readonly label?: ReactNode
  readonly required?: boolean
  readonly description?: ReactNode
  readonly error?: ReactNode
  readonly counter?: ReactNode
  readonly invalid?: boolean
  readonly disabled?: boolean
  readonly className?: string
  readonly children: ReactNode
}

/**
 * Accessible form field layout wrapper powered by `@base-ui/react/field`.
 */
export function Field({
  label,
  required = false,
  description,
  error,
  counter,
  invalid,
  disabled = false,
  className,
  children,
}: FieldProps) {
  const isInvalid = Boolean(invalid || error)
  return (
    <BaseField.Root
      invalid={isInvalid}
      disabled={disabled}
      className={['dkf-form-field', className].filter(Boolean).join(' ')}
    >
      {label || counter ? (
        <div className="dkf-form-field__header">
          {label ? (
            <BaseField.Label className="dkf-form-field__label">
              <span>{label}</span>
              {required ? <span className="dkf-form-field__req">*</span> : null}
            </BaseField.Label>
          ) : (
            <span />
          )}
          {counter ? <span className="dkf-tabular" style={{ fontSize: '12px', color: 'var(--dkf-text-3)' }}>{counter}</span> : null}
        </div>
      ) : null}
      {children}
      {error ? (
        <BaseField.Error match={true} className="dkf-form-field__error">
          {error}
        </BaseField.Error>
      ) : description ? (
        <BaseField.Description className="dkf-form-field__meta">
          {description}
        </BaseField.Description>
      ) : null}
    </BaseField.Root>
  )
}

export interface FieldsetProps {
  readonly legend: ReactNode
  readonly disabled?: boolean
  readonly className?: string
  readonly children: ReactNode
}

export function Fieldset({ legend, disabled = false, className, children }: FieldsetProps) {
  return (
    <BaseFieldset.Root
      disabled={disabled}
      className={className}
      style={{ border: 0, margin: 0, padding: 0, display: 'flex', flexDirection: 'column', gap: '12px' }}
    >
      <BaseFieldset.Legend style={{ fontSize: '14px', fontWeight: 700, color: 'var(--dkf-text-1)', padding: 0 }}>
        {legend}
      </BaseFieldset.Legend>
      {children}
    </BaseFieldset.Root>
  )
}
