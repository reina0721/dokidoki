import { X } from 'lucide-react'
import { useRef, type ComponentPropsWithoutRef, type KeyboardEvent, type ReactNode } from 'react'
import { SoftIconButton } from './SoftIconButton.tsx'

export interface TextFieldProps extends Omit<ComponentPropsWithoutRef<'input'>, 'onChange' | 'prefix'> {
  readonly value: string
  readonly onValueChange: (next: string) => void
  readonly onSubmitEnter?: (value: string) => void
  readonly leadingIcon?: ReactNode
  readonly prefix?: string
  readonly clearLabel?: string
  readonly hideClear?: boolean
}

/**
 * Borderless recessed TextField with KIRAKIRA centered 2px focus stripe and CJK IME Enter guard.
 */
export function TextField({
  value,
  onValueChange,
  onSubmitEnter,
  leadingIcon,
  prefix,
  clearLabel = 'Clear',
  hideClear = false,
  className,
  onKeyDown,
  ...rest
}: TextFieldProps) {
  const inputRef = useRef<HTMLInputElement>(null)
  const compositionEndedAtRef = useRef(0)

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
    <div className={['dkf-field', className].filter(Boolean).join(' ')}>
      {leadingIcon ? (
        <span className="dkf-field__icon" aria-hidden="true">
          {leadingIcon}
        </span>
      ) : null}
      {prefix ? <span className="dkf-field__prefix">{prefix}</span> : null}
      <input
        ref={inputRef}
        className="dkf-field__input"
        value={value}
        onChange={e => onValueChange(e.target.value)}
        onCompositionEnd={() => {
          compositionEndedAtRef.current = performance.now()
        }}
        onKeyDown={handleKeyDown}
        {...rest}
      />
      {!hideClear && value.length > 0 ? (
        <SoftIconButton
          size="sm"
          label={clearLabel}
          tabIndex={-1}
          onClick={() => {
            onValueChange('')
            inputRef.current?.focus()
          }}
          style={{ width: '28px', height: '28px' }}
        >
          <X size={14} />
        </SoftIconButton>
      ) : null}
      <span className="dkf-field__stripe" aria-hidden="true" />
    </div>
  )
}
