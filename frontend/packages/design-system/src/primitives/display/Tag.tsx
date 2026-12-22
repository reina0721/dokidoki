import { Check, Pencil, Sparkles, X } from 'lucide-react'
import {
  useEffect,
  useRef,
  useState,
  type KeyboardEvent,
  type ReactNode,
} from 'react'
import { attachRipple } from '../../motion/ripple.ts'

export interface TagProps {
  readonly checked?: boolean
  readonly onCheckedChange?: (next: boolean) => void
  readonly editable?: boolean
  readonly placeholder?: string
  readonly editAriaLabel?: string
  readonly onEditCommit?: (next: string) => void
  readonly duplicate?: boolean
  readonly original?: boolean
  readonly removable?: boolean
  readonly removeLabel?: string
  readonly onRemove?: () => void
  readonly href?: string
  readonly disabled?: boolean
  readonly testId?: string
  readonly children: ReactNode
}

/**
 * KIRAKIRA `Tag.vue`-inspired borderless capsule Tag:
 * - Smoothly reveals a leading checkmark and vivid accent fill when `checked`.
 * - Supports `editable` inline pill editing (`0px` height shift, auto-width grid sizer,
 *   CJK IME composition protection, `Enter` / blur commit, `Escape` cancel).
 * - Supports `original` canonical language star badge and removable `×` button.
 */
export function Tag({
  checked = false,
  onCheckedChange,
  editable = false,
  placeholder = 'Tag…',
  editAriaLabel = 'Edit tag',
  onEditCommit,
  duplicate = false,
  original = false,
  removable = false,
  removeLabel = 'Remove tag',
  onRemove,
  href,
  disabled = false,
  testId,
  children,
}: TagProps) {
  const ref = useRef<HTMLElement>(null)
  const inputRef = useRef<HTMLInputElement>(null)
  const compositionEndedAtRef = useRef(-1000)

  const textValue = typeof children === 'string' || typeof children === 'number' ? String(children) : ''
  const [editing, setEditing] = useState(false)
  const [draft, setDraft] = useState(textValue)

  useEffect(() => {
    if (!editing) {
      setDraft(textValue)
    }
  }, [editing, textValue])

  useEffect(() => {
    if (editing) {
      inputRef.current?.focus()
      inputRef.current?.select()
    }
  }, [editing])

  const interactive = Boolean(onCheckedChange || href || (editable && onEditCommit)) && !disabled && !editing

  useEffect(() => {
    if (!interactive || !ref.current) return
    return attachRipple(ref.current, {
      disabled,
      tone: checked ? 'on-accent' : 'tinted',
    })
  }, [checked, disabled, interactive])

  const commitEdit = () => {
    const clean = draft.trim().replace(/\s+/g, ' ')
    setEditing(false)
    if (!clean) {
      setDraft(textValue)
      return
    }
    if (clean !== textValue) {
      onEditCommit?.(clean)
    }
  }

  const cancelEdit = () => {
    setEditing(false)
    setDraft(textValue)
  }

  const handleEditKeyDown = (event: KeyboardEvent<HTMLInputElement>) => {
    const nativeEvent = event.nativeEvent as globalThis.KeyboardEvent
    const recentlyEndedIme = performance.now() - compositionEndedAtRef.current < 16
    if (nativeEvent.isComposing || event.keyCode === 229 || recentlyEndedIme) return

    if (event.key === 'Enter') {
      event.preventDefault()
      event.stopPropagation()
      commitEdit()
    } else if (event.key === 'Escape') {
      event.preventDefault()
      event.stopPropagation()
      cancelEdit()
    }
  }

  if (editable && editing) {
    return (
      <span
        data-editing="true"
        data-checked={checked ? 'true' : undefined}
        data-testid={testId}
        className="dkf-tag"
      >
        <span className="dkf-tag__edit-wrap">
          <span aria-hidden="true" className="dkf-tag__edit-sizer">
            {draft || placeholder}
          </span>
          <input
            ref={inputRef}
            type="text"
            value={draft}
            placeholder={placeholder}
            aria-label={editAriaLabel}
            data-testid={testId ? `${testId}-input` : undefined}
            className="dkf-tag__edit-input"
            onChange={e => setDraft(e.target.value)}
            onCompositionEnd={() => {
              compositionEndedAtRef.current = performance.now()
            }}
            onKeyDown={handleEditKeyDown}
            onBlur={commitEdit}
          />
        </span>
      </span>
    )
  }

  const hasRemoveBtn = Boolean(removable && onRemove)

  const mainContent = (
    <>
      {checked ? <Check size={13} strokeWidth={2.8} aria-hidden="true" /> : null}
      <span>{children}</span>
      {editable && !disabled ? (
        <Pencil size={11} aria-hidden="true" style={{ opacity: 0.58 }} />
      ) : null}
      {original ? <Sparkles size={11} aria-hidden="true" style={{ opacity: 0.85 }} /> : null}
    </>
  )

  const removeButton = hasRemoveBtn ? (
    <button
      type="button"
      aria-label={removeLabel}
      disabled={disabled}
      className="dkf-tag__remove"
      onClick={e => {
        e.stopPropagation()
        if (!disabled) onRemove?.()
      }}
    >
      <X size={11} strokeWidth={2.6} />
    </button>
  ) : null

  if (href) {
    if (hasRemoveBtn) {
      return (
        <span
          ref={ref as React.RefObject<HTMLSpanElement>}
          data-interactive="true"
          data-checked={checked ? 'true' : undefined}
          data-duplicate={duplicate ? 'true' : undefined}
          className="dkf-tag"
        >
          <a href={href} data-testid={testId} className="dkf-tag__action">
            {mainContent}
          </a>
          {removeButton}
        </span>
      )
    }
    return (
      <a
        ref={ref as React.RefObject<HTMLAnchorElement>}
        href={href}
        data-interactive="true"
        data-checked={checked ? 'true' : undefined}
        data-duplicate={duplicate ? 'true' : undefined}
        data-testid={testId}
        className="dkf-tag"
      >
        {mainContent}
      </a>
    )
  }

  if (editable && onEditCommit) {
    const startEditing = () => {
      if (!disabled) {
        setDraft(textValue)
        setEditing(true)
      }
    }
    if (hasRemoveBtn) {
      return (
        <span
          ref={ref as React.RefObject<HTMLSpanElement>}
          data-interactive="true"
          data-editable="true"
          data-checked={checked ? 'true' : undefined}
          data-duplicate={duplicate ? 'true' : undefined}
          className="dkf-tag"
          style={disabled ? { opacity: 0.48, cursor: 'not-allowed' } : undefined}
        >
          <button
            type="button"
            disabled={disabled}
            data-testid={testId}
            className="dkf-tag__action"
            onClick={startEditing}
          >
            {mainContent}
          </button>
          {removeButton}
        </span>
      )
    }
    return (
      <button
        ref={ref as React.RefObject<HTMLButtonElement>}
        type="button"
        disabled={disabled}
        data-interactive="true"
        data-editable="true"
        data-checked={checked ? 'true' : undefined}
        data-duplicate={duplicate ? 'true' : undefined}
        data-testid={testId}
        className="dkf-tag"
        style={disabled ? { opacity: 0.48, cursor: 'not-allowed' } : undefined}
        onClick={startEditing}
      >
        {mainContent}
      </button>
    )
  }

  if (onCheckedChange) {
    const toggleCheck = () => {
      if (!disabled) onCheckedChange(!checked)
    }
    if (hasRemoveBtn) {
      return (
        <span
          ref={ref as React.RefObject<HTMLSpanElement>}
          data-interactive="true"
          data-checked={checked ? 'true' : 'false'}
          data-duplicate={duplicate ? 'true' : undefined}
          className="dkf-tag"
          style={disabled ? { opacity: 0.48, cursor: 'not-allowed' } : undefined}
        >
          <button
            type="button"
            disabled={disabled}
            aria-pressed={checked}
            data-testid={testId}
            className="dkf-tag__action"
            onClick={toggleCheck}
          >
            {mainContent}
          </button>
          {removeButton}
        </span>
      )
    }
    return (
      <button
        ref={ref as React.RefObject<HTMLButtonElement>}
        type="button"
        disabled={disabled}
        aria-pressed={checked}
        data-interactive="true"
        data-checked={checked ? 'true' : 'false'}
        data-duplicate={duplicate ? 'true' : undefined}
        data-testid={testId}
        className="dkf-tag"
        style={disabled ? { opacity: 0.48, cursor: 'not-allowed' } : undefined}
        onClick={toggleCheck}
      >
        {mainContent}
      </button>
    )
  }

  return (
    <span
      data-checked={checked ? 'true' : undefined}
      data-duplicate={duplicate ? 'true' : undefined}
      data-testid={testId}
      className="dkf-tag"
      style={disabled ? { opacity: 0.48 } : undefined}
    >
      {mainContent}
      {removeButton}
    </span>
  )
}
