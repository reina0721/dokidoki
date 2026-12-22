import { Eye, EyeOff, X } from 'lucide-react'
import {
  useRef,
  useState,
  type ComponentPropsWithoutRef,
  type KeyboardEvent,
  type ReactNode,
} from 'react'
import { SoftIconButton } from '../actions/SoftIconButton.tsx'

export interface TextFieldProps extends Omit<ComponentPropsWithoutRef<'input'>, 'onChange' | 'prefix' | 'size'> {
  readonly value: string
  readonly onValueChange: (next: string) => void
  readonly onSubmitEnter?: (value: string) => void
  readonly size?: 'sm' | 'md' | 'lg'
  readonly invalid?: boolean | string
  readonly leadingIcon?: ReactNode
  readonly prefix?: string
  readonly suffix?: string
  readonly trailingAction?: ReactNode
  readonly clearLabel?: string
  readonly showPasswordLabel?: string
  readonly hidePasswordLabel?: string
  readonly hideClear?: boolean
  readonly testId?: string
}

/**
 * Borderless recessed TextField (`sm / md / lg`) with KIRAKIRA centered 2px focus/danger stripe,
 * built-in password visibility toggle, trailing action slot, and CJK IME Enter guard.
 */
export function TextField({
  value,
  onValueChange,
  onSubmitEnter,
  size = 'md',
  invalid,
  leadingIcon,
  prefix,
  suffix,
  trailingAction,
  clearLabel = 'Clear',
  showPasswordLabel = 'Show password',
  hidePasswordLabel = 'Hide password',
  hideClear = false,
  testId,
  type = 'text',
  disabled,
  className,
  onKeyDown,
  ...rest
}: TextFieldProps) {
  const inputRef = useRef<HTMLInputElement>(null)
  const compositionEndedAtRef = useRef(0)
  const [passwordVisible, setPasswordVisible] = useState(false)

  const isPassword = type === 'password'
  const resolvedType = isPassword ? (passwordVisible ? 'text' : 'password') : type
  const isInvalid = Boolean(invalid)

  const handleKeyDown = (event: KeyboardEvent<HTMLInputElement>) => {
    onKeyDown?.(event)
    if (event.defaultPrevented) return
    if (event.key === 'Enter' && onSubmitEnter) {
      const nativeEvent = event.nativeEvent as globalThis.KeyboardEvent
      const recentlyEndedIme = performance.now() - compositionEndedAtRef.current < 16
      if (nativeEvent.isComposing || event.keyCode === 229 || recentlyEndedIme) {
        return
      }
      onSubmitEnter(value)
    }
  }

  return (
    <div
      data-invalid={isInvalid ? 'true' : undefined}
      data-disabled={disabled ? 'true' : undefined}
      className={[
        'dkf-field',
        size === 'sm' ? 'dkf-field--sm' : size === 'lg' ? 'dkf-field--lg' : null,
        className,
      ]
        .filter(Boolean)
        .join(' ')}
    >
      {leadingIcon ? (
        <span className="dkf-field__icon" aria-hidden="true">
          {leadingIcon}
        </span>
      ) : null}
      {prefix ? <span className="dkf-field__prefix">{prefix}</span> : null}
      <input
        ref={inputRef}
        type={resolvedType}
        disabled={disabled}
        aria-invalid={isInvalid || undefined}
        data-testid={testId}
        className="dkf-field__input"
        value={value}
        onChange={e => onValueChange(e.target.value)}
        onCompositionEnd={() => {
          compositionEndedAtRef.current = performance.now()
        }}
        onKeyDown={handleKeyDown}
        {...rest}
      />
      {suffix ? <span className="dkf-field__suffix">{suffix}</span> : null}
      {!hideClear && !disabled && value.length > 0 ? (
        <SoftIconButton
          size="sm"
          label={clearLabel}
          tabIndex={-1}
          onClick={() => {
            onValueChange('')
            inputRef.current?.focus()
          }}
          style={{ width: '26px', height: '26px' }}
        >
          <X size={13} />
        </SoftIconButton>
      ) : null}
      {isPassword ? (
        <SoftIconButton
          size="sm"
          disabled={disabled}
          label={passwordVisible ? hidePasswordLabel : showPasswordLabel}
          onClick={() => {
            setPasswordVisible(v => !v)
            inputRef.current?.focus()
          }}
          style={{ width: '28px', height: '28px' }}
        >
          {passwordVisible ? <EyeOff size={15} /> : <Eye size={15} />}
        </SoftIconButton>
      ) : null}
      {trailingAction}
      <span className="dkf-field__stripe" aria-hidden="true" />
    </div>
  )
}
