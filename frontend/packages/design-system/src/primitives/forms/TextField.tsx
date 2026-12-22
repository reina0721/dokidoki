import { AlertCircle, Eye, EyeOff, X } from 'lucide-react'
import {
  useRef,
  useState,
  type ComponentPropsWithRef,
  type KeyboardEvent,
  type ReactNode,
  type Ref,
} from 'react'
import { SoftIconButton } from '../actions/SoftIconButton.tsx'
import {
  resolveTestId,
  useDesignSystemMessages,
  useFieldControl,
  type ControlSize,
} from '../control-contract.ts'
import { Tooltip } from '../overlays/Tooltip.tsx'

export interface TextFieldProps extends Omit<ComponentPropsWithRef<'input'>, 'onChange' | 'prefix' | 'size' | 'ref'> {
  readonly ref?: Ref<HTMLInputElement>
  readonly value: string
  readonly onValueChange: (next: string) => void
  readonly onSubmitEnter?: (value: string) => void
  readonly size?: ControlSize
  readonly invalid?: boolean | string
  readonly shakeTrigger?: number
  readonly leadingIcon?: ReactNode
  readonly prefix?: string
  readonly suffix?: string
  readonly trailingAction?: ReactNode
  readonly showInlineErrorIcon?: boolean
  readonly clearLabel?: string
  readonly showPasswordLabel?: string
  readonly hidePasswordLabel?: string
  readonly hideClear?: boolean
  readonly testId?: string
}

function assignRef<T>(ref: Ref<T> | undefined, value: T | null): void {
  if (!ref) return
  if (typeof ref === 'function') ref(value)
  else (ref as { current: T | null }).current = value
}

/**
 * Borderless recessed TextField (`sm 32px / md 38px / lg 44px`) integrated with `<Field>`:
 * - KIRAKIRA centered 2px focus/danger bottom stripe (`border: 0`).
 * - Inline error badge with hover Tooltip (matching KIRAKIRA `TextBox` inline error indicator),
 *   password reveal toggle, composite trailing slot (e.g. Kaomoji trigger + verification CountdownCodeButton),
 *   and CJK IME Enter guard.
 */
export function TextField({
  ref: externalRef,
  id: propId,
  value,
  onValueChange,
  onSubmitEnter,
  size = 'md',
  invalid: propInvalid,
  shakeTrigger = 0,
  leadingIcon,
  prefix,
  suffix,
  trailingAction,
  showInlineErrorIcon = false,
  clearLabel,
  showPasswordLabel,
  hidePasswordLabel,
  hideClear = false,
  testId,
  type = 'text',
  disabled: propDisabled,
  required: propRequired,
  className,
  onKeyDown,
  ...rest
}: TextFieldProps) {
  const messages = useDesignSystemMessages()
  const fieldCtrl = useFieldControl({
    id: propId,
    invalid: propInvalid,
    disabled: propDisabled,
    required: propRequired,
    ariaDescribedBy: rest['aria-describedby'],
  })
  const inputRef = useRef<HTMLInputElement | null>(null)
  const compositionEndedAtRef = useRef(-1000)
  const [passwordVisible, setPasswordVisible] = useState(false)
  const [internalShake, setInternalShake] = useState(0)

  const totalShakes = internalShake + (shakeTrigger > 0 ? shakeTrigger : 0)
  const shakeParity = totalShakes > 0 ? (totalShakes % 2 === 1 ? 'odd' : 'even') : undefined

  const isPassword = type === 'password'
  const resolvedType = isPassword ? (passwordVisible ? 'text' : 'password') : type
  const isInvalid = fieldCtrl.invalid
  const isDisabled = fieldCtrl.disabled
  const resolvedTestId = resolveTestId(testId, rest as Record<string, unknown>)

  const handleKeyDown = (event: KeyboardEvent<HTMLInputElement>) => {
    onKeyDown?.(event)
    if (event.defaultPrevented) return
    if (event.key === 'Enter') {
      const nativeEvent = event.nativeEvent as globalThis.KeyboardEvent
      const recentlyEndedIme = performance.now() - compositionEndedAtRef.current < 16
      if (nativeEvent.isComposing || event.keyCode === 229 || recentlyEndedIme) {
        return
      }
      if (isInvalid) {
        setInternalShake(c => c + 1)
      }
      onSubmitEnter?.(value)
    }
  }

  const inlineErrorMsg =
    typeof propInvalid === 'string' && propInvalid.trim().length > 0
      ? propInvalid
      : showInlineErrorIcon
        ? fieldCtrl.inlineErrorText
        : undefined

  return (
    <div
      data-invalid={isInvalid ? 'true' : undefined}
      data-disabled={isDisabled ? 'true' : undefined}
      data-dkf-shake={shakeParity}
      onClick={e => {
        if (!isDisabled && e.target === e.currentTarget) {
          inputRef.current?.focus()
        }
      }}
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
        {...rest}
        ref={node => {
          inputRef.current = node
          fieldCtrl.bindFocusTarget(node)
          assignRef(externalRef, node)
        }}
        id={fieldCtrl.id}
        type={resolvedType}
        disabled={isDisabled}
        required={fieldCtrl.required || undefined}
        aria-invalid={isInvalid || undefined}
        aria-describedby={fieldCtrl.ariaDescribedBy}
        data-testid={resolvedTestId}
        className="dkf-field__input"
        value={value}
        onChange={e => onValueChange(e.target.value)}
        onCompositionEnd={() => {
          compositionEndedAtRef.current = performance.now()
        }}
        onKeyDown={handleKeyDown}
      />
      {suffix ? <span className="dkf-field__suffix">{suffix}</span> : null}
      {isInvalid && (showInlineErrorIcon || typeof propInvalid === 'string') ? (
        inlineErrorMsg ? (
          <Tooltip content={inlineErrorMsg} side="top">
            <span
              tabIndex={0}
              role="img"
              aria-label={inlineErrorMsg}
              className="dkf-field__error-icon"
            >
              <AlertCircle size={15} />
            </span>
          </Tooltip>
        ) : (
          <span aria-hidden="true" className="dkf-field__error-icon">
            <AlertCircle size={15} />
          </span>
        )
      ) : null}
      {!hideClear && !isDisabled && value.length > 0 ? (
        <SoftIconButton
          size="sm"
          label={clearLabel ?? messages.clear}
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
          disabled={isDisabled}
          label={
            passwordVisible
              ? (hidePasswordLabel ?? messages.hidePassword)
              : (showPasswordLabel ?? messages.showPassword)
          }
          onClick={() => {
            setPasswordVisible(v => !v)
            inputRef.current?.focus()
          }}
          style={{ width: '28px', height: '28px' }}
        >
          <span
            key={passwordVisible ? 'eye-off' : 'eye-on'}
            className="dkf-icon-spring-pop"
            style={{ display: 'inline-flex' }}
          >
            {passwordVisible ? <EyeOff size={15} /> : <Eye size={15} />}
          </span>
        </SoftIconButton>
      ) : null}
      {trailingAction ? <span className="dkf-field__trailing">{trailingAction}</span> : null}
      <span className="dkf-field__stripe" aria-hidden="true" />
    </div>
  )
}
