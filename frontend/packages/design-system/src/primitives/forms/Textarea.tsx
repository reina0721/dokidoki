import {
  useLayoutEffect,
  useRef,
  type ComponentPropsWithoutRef,
  type KeyboardEvent,
  type ReactNode,
} from 'react'

export interface TextareaProps extends Omit<ComponentPropsWithoutRef<'textarea'>, 'onChange'> {
  readonly value: string
  readonly onValueChange: (next: string) => void
  readonly onSubmitShortcut?: (value: string) => void
  readonly autoResize?: boolean
  readonly minRows?: number
  readonly maxRows?: number
  readonly invalid?: boolean
  readonly showCount?: boolean
  readonly toolbar?: ReactNode
  readonly testId?: string
}

/**
 * Borderless recessed multiline Textarea with auto-grow height, bottom toolbar slot,
 * live tabular character counter, centered 2px focus/danger stripe, and CJK IME guard.
 */
export function Textarea({
  value,
  onValueChange,
  onSubmitShortcut,
  autoResize = true,
  minRows = 3,
  maxRows = 8,
  invalid = false,
  showCount = true,
  maxLength,
  toolbar,
  testId,
  disabled,
  className,
  onKeyDown,
  ...rest
}: TextareaProps) {
  const ref = useRef<HTMLTextAreaElement>(null)
  const compositionEndedAtRef = useRef(0)

  useLayoutEffect(() => {
    const el = ref.current
    if (!el || !autoResize) return
    const lineHeight = 22
    const minH = minRows * lineHeight + 22
    const maxH = maxRows * lineHeight + 22
    el.style.height = 'auto'
    const nextH = Math.max(minH, Math.min(maxH, el.scrollHeight))
    el.style.height = `${nextH}px`
  }, [value, autoResize, minRows, maxRows])

  const handleKeyDown = (event: KeyboardEvent<HTMLTextAreaElement>) => {
    onKeyDown?.(event)
    if (event.defaultPrevented) return
    if (event.key === 'Enter' && (event.metaKey || event.ctrlKey) && onSubmitShortcut) {
      const nativeEvent = event.nativeEvent as globalThis.KeyboardEvent
      const recentlyEndedIme = performance.now() - compositionEndedAtRef.current < 16
      if (nativeEvent.isComposing || event.keyCode === 229 || recentlyEndedIme) return
      event.preventDefault()
      onSubmitShortcut(value)
    }
  }

  const hasFooter = Boolean(toolbar || (showCount && typeof maxLength === 'number'))

  return (
    <div
      data-invalid={invalid ? 'true' : undefined}
      data-disabled={disabled ? 'true' : undefined}
      className={['dkf-textarea', className].filter(Boolean).join(' ')}
    >
      <textarea
        ref={ref}
        rows={minRows}
        value={value}
        maxLength={maxLength}
        disabled={disabled}
        aria-invalid={invalid || undefined}
        data-testid={testId}
        className="dkf-textarea__input"
        onChange={e => onValueChange(e.target.value)}
        onCompositionEnd={() => {
          compositionEndedAtRef.current = performance.now()
        }}
        onKeyDown={handleKeyDown}
        {...rest}
      />
      {hasFooter ? (
        <div className="dkf-textarea__footer">
          <div>{toolbar}</div>
          {showCount && typeof maxLength === 'number' ? (
            <span className="dkf-textarea__counter dkf-tabular">
              {value.length} / {maxLength}
            </span>
          ) : null}
        </div>
      ) : null}
      <span className="dkf-field__stripe" aria-hidden="true" />
    </div>
  )
}
