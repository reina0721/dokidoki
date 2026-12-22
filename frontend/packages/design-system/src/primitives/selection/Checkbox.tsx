import { Checkbox as BaseCheckbox } from '@base-ui/react/checkbox'
import { CheckboxGroup as BaseCheckboxGroup } from '@base-ui/react/checkbox-group'
import { Field as BaseField } from '@base-ui/react/field'
import { Check } from 'lucide-react'
import { useEffect, useRef, type ReactNode } from 'react'
import { attachRipple } from '../../motion/ripple.ts'

export interface CheckboxProps {
  readonly checked?: boolean
  readonly defaultChecked?: boolean
  readonly indeterminate?: boolean
  readonly onCheckedChange?: (checked: boolean) => void
  readonly value?: string
  readonly parent?: boolean
  readonly label?: ReactNode
  readonly description?: ReactNode
  readonly ariaLabel?: string
  readonly disabled?: boolean
  readonly testId?: string
}

/**
 * KIRAKIRA-inspired 18px rounded square Checkbox:
 * - Smoothly fills inward via `inset 0 0 0 10px var(--dkf-accent)` with zero outer 1px borders.
 * - Supports `checked`, `unchecked`, and `indeterminate` (standalone or `parent` inside `CheckboxGroup`).
 */
export function Checkbox({
  checked,
  defaultChecked,
  indeterminate,
  onCheckedChange,
  value,
  parent = false,
  label,
  description,
  ariaLabel,
  disabled = false,
  testId,
}: CheckboxProps) {
  const rowRef = useRef<HTMLDivElement>(null)

  useEffect(() => {
    if (!label || !rowRef.current) return
    return attachRipple(rowRef.current, { disabled, tone: 'neutral' })
  }, [disabled, label])

  const box = (
    <BaseCheckbox.Root
      aria-label={!label ? (ariaLabel ?? 'Checkbox') : undefined}
      checked={checked}
      defaultChecked={defaultChecked}
      indeterminate={indeterminate}
      onCheckedChange={onCheckedChange ? next => onCheckedChange(next) : undefined}
      value={value}
      parent={parent}
      disabled={disabled}
      data-testid={testId}
      className="dkf-checkbox"
    >
      <BaseCheckbox.Indicator
        className="dkf-checkbox__indicator"
        render={(props, state) => (
          <span {...props}>
            {state.indeterminate ? (
              <svg width={12} height={12} viewBox="0 0 12 12" fill="none" className="dkf-checkbox__svg">
                <path
                  d="M2.5 6H9.5"
                  pathLength={1}
                  stroke="currentColor"
                  strokeWidth="2.4"
                  strokeLinecap="round"
                  className="dkf-checkbox__stroke"
                />
              </svg>
            ) : (
              <svg width={12} height={12} viewBox="0 0 12 12" fill="none" className="dkf-checkbox__svg">
                <path
                  d="M2.2 6.3L4.8 8.9L9.8 3.2"
                  pathLength={1}
                  stroke="currentColor"
                  strokeWidth="2.3"
                  strokeLinecap="round"
                  strokeLinejoin="round"
                  className="dkf-checkbox__stroke"
                />
              </svg>
            )}
          </span>
        )}
      />
    </BaseCheckbox.Root>
  )

  if (!label) {
    return box
  }

  return (
    <BaseField.Root disabled={disabled} style={{ display: 'contents' }}>
      <BaseField.Item
        ref={rowRef}
        disabled={disabled}
        className="dkf-checkbox-row"
        data-disabled={disabled ? 'true' : undefined}
        style={{ gap: 0 }}
      >
        {box}
        <BaseField.Label
          style={{
            display: 'flex',
            flexDirection: 'column',
            gap: '2px',
            minWidth: 0,
            flex: 1,
            paddingLeft: '9px',
            cursor: 'inherit',
          }}
        >
          <span style={{ fontSize: '13.5px', fontWeight: 560, color: 'var(--dkf-text-1)', lineHeight: 1.4 }}>
            {label}
          </span>
          {description ? (
            <span style={{ fontSize: '12px', color: 'var(--dkf-text-3)', lineHeight: 1.45 }}>
              {description}
            </span>
          ) : null}
        </BaseField.Label>
      </BaseField.Item>
    </BaseField.Root>
  )
}

export interface CheckboxGroupProps {
  readonly value: readonly string[]
  readonly onValueChange: (next: string[]) => void
  readonly allValues?: readonly string[]
  readonly disabled?: boolean
  readonly ariaLabel?: string
  readonly className?: string
  readonly testId?: string
  readonly children: ReactNode
}

export function CheckboxGroup({
  value,
  onValueChange,
  allValues,
  disabled = false,
  ariaLabel,
  className,
  testId,
  children,
}: CheckboxGroupProps) {
  return (
    <BaseCheckboxGroup
      value={[...value]}
      allValues={allValues ? [...allValues] : undefined}
      onValueChange={next => onValueChange(next)}
      disabled={disabled}
      aria-label={ariaLabel}
      data-testid={testId}
      className={className}
      style={{ display: 'flex', flexDirection: 'column', gap: '6px' }}
    >
      {children}
    </BaseCheckboxGroup>
  )
}

export interface CheckCardProps {
  readonly checked: boolean
  readonly onCheckedChange: (checked: boolean) => void
  readonly cover: ReactNode
  readonly title?: ReactNode
  readonly subtitle?: ReactNode
  readonly ariaLabel?: string
  readonly disabled?: boolean
  readonly testId?: string
}

/**
 * KIRAKIRA `CheckCard.vue`-inspired batch-selectable media card with floating top-left check badge.
 */
export function CheckCard({
  checked,
  onCheckedChange,
  cover,
  title,
  subtitle,
  ariaLabel,
  disabled = false,
  testId,
}: CheckCardProps) {
  const stageRef = useRef<HTMLDivElement>(null)

  useEffect(() => {
    if (!stageRef.current) return
    return attachRipple(stageRef.current, { disabled, tone: 'tinted' })
  }, [disabled])

  return (
    <button
      type="button"
      role="checkbox"
      aria-checked={checked}
      aria-label={ariaLabel ?? (typeof title === 'string' ? title : 'Selectable media card')}
      disabled={disabled}
      data-checked={checked ? 'true' : 'false'}
      data-testid={testId}
      className="dkf-check-card"
      style={disabled ? { opacity: 0.5, cursor: 'not-allowed' } : undefined}
      onClick={() => {
        if (!disabled) onCheckedChange(!checked)
      }}
    >
      <div ref={stageRef} className="dkf-check-card__stage">
        {cover}
        <span aria-hidden="true" className="dkf-check-card__tint" />
        <span aria-hidden="true" className="dkf-check-card__badge">
          <span
            className="dkf-checkbox"
            data-checked={checked ? '' : undefined}
            style={{ pointerEvents: 'none', margin: 0 }}
          >
            {checked ? (
              <span className="dkf-checkbox__indicator">
                <Check size={12} strokeWidth={3} />
              </span>
            ) : null}
          </span>
        </span>
      </div>
      {title ? (
        <div style={{ display: 'flex', flexDirection: 'column', gap: '1px', paddingInline: '2px' }}>
          <span
            style={{
              fontSize: '13px',
              fontWeight: checked ? 700 : 600,
              color: checked ? 'var(--dkf-accent-text)' : 'var(--dkf-text-1)',
            }}
          >
            {title}
          </span>
          {subtitle ? (
            <span style={{ fontSize: '11.5px', color: 'var(--dkf-text-3)' }}>{subtitle}</span>
          ) : null}
        </div>
      ) : null}
    </button>
  )
}
