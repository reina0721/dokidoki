import { FileUp, Image as ImageIcon, RefreshCw, X } from 'lucide-react'
import { useEffect, useRef, useState, type DragEvent } from 'react'
import { attachRipple } from '../../motion/ripple.ts'
import { SoftIconButton } from '../actions/SoftIconButton.tsx'

export interface FileDropzoneProps {
  readonly accept?: string
  readonly hintText?: string
  readonly subHintText?: string
  readonly rechooseLabel?: string
  readonly removeLabel?: string
  readonly previewSrc?: string | null
  readonly fileName?: string | null
  readonly disabled?: boolean
  readonly testId?: string
  readonly onFilesSelected?: (files: File[]) => void
  readonly onClear?: () => void
}

/**
 * Borderless recessed file & cover dropzone inspired by KIRAKIRA `FilePicker.vue`.
 * Encapsulates hidden `<input type="file">` inside `@dokidoki/design-system` so no domain
 * ever needs raw `<input>` tags.
 */
export function FileDropzone({
  accept = 'image/*',
  hintText = '点击选择或将文件拖拽至此处',
  subHintText,
  rechooseLabel = 'Rechoose',
  removeLabel = 'Remove',
  previewSrc: controlledPreview,
  fileName: controlledName,
  disabled = false,
  testId = 'file-dropzone',
  onFilesSelected,
  onClear,
}: FileDropzoneProps) {
  const hostRef = useRef<HTMLDivElement>(null)
  const inputRef = useRef<HTMLInputElement>(null)
  const [dragover, setDragover] = useState(false)
  const [localName, setLocalName] = useState<string | null>(null)
  const [localPreview, setLocalPreview] = useState<string | null>(null)

  const activeName = controlledName ?? localName
  const activePreview = controlledPreview ?? localPreview
  const isPicked = Boolean(activeName || activePreview)

  useEffect(() => {
    if (!hostRef.current) return
    return attachRipple(hostRef.current, { disabled: disabled || isPicked, tone: 'tinted' })
  }, [disabled, isPicked])

  useEffect(() => {
    return () => {
      if (localPreview && localPreview.startsWith('blob:')) {
        URL.revokeObjectURL(localPreview)
      }
    }
  }, [localPreview])

  const acceptFiles = (list: FileList | null | undefined) => {
    if (!list || list.length === 0) return
    const files = Array.from(list)
    const first = files[0]
    if (!first) return
    setLocalName(first.name)
    if (first.type.startsWith('image/') && typeof URL.createObjectURL === 'function') {
      setLocalPreview(prev => {
        if (prev && prev.startsWith('blob:')) URL.revokeObjectURL(prev)
        return URL.createObjectURL(first)
      })
    } else {
      setLocalPreview(null)
    }
    onFilesSelected?.(files)
  }

  const handleClear = () => {
    setLocalName(null)
    setLocalPreview(prev => {
      if (prev && prev.startsWith('blob:')) URL.revokeObjectURL(prev)
      return null
    })
    if (inputRef.current) inputRef.current.value = ''
    onClear?.()
  }

  const handleDrop = (event: DragEvent<HTMLDivElement>) => {
    event.preventDefault()
    event.stopPropagation()
    setDragover(false)
    if (disabled) return
    acceptFiles(event.dataTransfer?.files)
  }

  return (
    <div
      ref={hostRef}
      role={isPicked ? undefined : 'button'}
      tabIndex={isPicked || disabled ? undefined : 0}
      data-testid={testId}
      data-dragover={dragover ? 'true' : undefined}
      data-picked={isPicked ? 'true' : undefined}
      className="dkf-dropzone"
      onClick={() => {
        if (!isPicked && !disabled) inputRef.current?.click()
      }}
      onKeyDown={e => {
        if (!isPicked && !disabled && (e.key === 'Enter' || e.key === ' ')) {
          e.preventDefault()
          inputRef.current?.click()
        }
      }}
      onDragOver={e => {
        e.preventDefault()
        if (!disabled) setDragover(true)
      }}
      onDragLeave={e => {
        e.preventDefault()
        setDragover(false)
      }}
      onDrop={handleDrop}
    >
      <input
        ref={inputRef}
        hidden
        type="file"
        accept={accept}
        disabled={disabled}
        onChange={e => acceptFiles(e.target.files)}
      />

      {!isPicked ? (
        <>
          <span
            aria-hidden="true"
            style={{
              width: '38px',
              height: '38px',
              borderRadius: '12px',
              display: 'grid',
              placeItems: 'center',
              backgroundColor: 'var(--dkf-accent-soft)',
              color: 'var(--dkf-accent-text)',
            }}
          >
            <FileUp size={19} />
          </span>
          <div style={{ fontSize: '13.5px', fontWeight: 600, color: 'var(--dkf-text-1)' }}>{hintText}</div>
          {subHintText ? <div style={{ fontSize: '12px', color: 'var(--dkf-text-3)' }}>{subHintText}</div> : null}
        </>
      ) : (
        <div className="dkf-dropzone__preview">
          <div className="dkf-dropzone__toolbar">
            <span style={{ display: 'inline-flex', alignItems: 'center', gap: '7px', minWidth: 0 }}>
              <ImageIcon size={15} style={{ color: 'var(--dkf-accent-text)', flexShrink: 0 }} />
              <span style={{ overflow: 'clip', textOverflow: 'ellipsis', whiteSpace: 'nowrap' }}>
                {activeName ?? 'Selected file'}
              </span>
            </span>
            <span style={{ display: 'inline-flex', gap: '2px', flexShrink: 0 }}>
              <SoftIconButton
                size="sm"
                label={rechooseLabel}
                onClick={() => inputRef.current?.click()}
                style={{ width: '28px', height: '28px' }}
              >
                <RefreshCw size={13} />
              </SoftIconButton>
              <SoftIconButton
                size="sm"
                label={removeLabel}
                onClick={handleClear}
                style={{ width: '28px', height: '28px' }}
              >
                <X size={14} />
              </SoftIconButton>
            </span>
          </div>
          {activePreview ? (
            <img src={activePreview} alt={activeName ?? 'Preview'} className="dkf-dropzone__img" />
          ) : null}
        </div>
      )}
    </div>
  )
}
