import { DirectionProvider as BaseDirectionProvider } from '@base-ui/react/direction-provider'
import {
  createContext,
  createElement,
  useCallback,
  useContext,
  useEffect,
  useMemo,
  useRef,
  type ReactNode,
} from 'react'

export type ControlSize = 'sm' | 'md' | 'lg'

export interface DirectionProviderProps {
  readonly direction: 'ltr' | 'rtl'
  readonly children: ReactNode
}

/**
 * Encapsulates `@base-ui/react/direction-provider` inside `@dokidoki/design-system`
 * so consumer workspaces (`app-shell`, `domains`, `apps`) inherit LTR/RTL popup & roving
 * keyboard geometry without importing `@base-ui/react` directly.
 */
export function DirectionProvider({ direction, children }: DirectionProviderProps) {
  return createElement(BaseDirectionProvider, { direction }, children)
}

export interface DesignSystemMessages {
  readonly close: string
  readonly cancel: string
  readonly confirm: string
  readonly retry: string
  readonly clear: string
  readonly copy: string
  readonly copied: string
  readonly loading: string
  readonly showPassword: string
  readonly hidePassword: string
  readonly sendCode: string
  readonly resendCode: string
  readonly noMatches: string
  readonly searchPlaceholder: string
  readonly prevPage: string
  readonly nextPage: string
  readonly jumpToPage: string
  readonly fastPrevPages: string
  readonly fastNextPages: string
  readonly paginationLabel: string
  readonly spoilerHint: string
  readonly tagPlaceholder: string
  readonly addTag: string
  readonly removeTag: string
  readonly duplicateTagHint: string
  readonly maxTagsHint: string
  readonly dropFileHint: string
  readonly rechooseFile: string
  readonly removeFile: string
  readonly fileTooLarge: string
  readonly decrease: string
  readonly increase: string
  readonly kaomojiTab: string
  readonly sparkleTab: string
  readonly emojiTab: string
  readonly recentTab: string
  readonly zoomIn: string
  readonly zoomOut: string
  readonly resetZoom: string
  readonly lightboxHint: string
  readonly today: string
  readonly now: string
  readonly hours: string
  readonly minutes: string
  readonly seconds: string
  readonly cropRotate: string
  readonly cropReset: string
  readonly cropConfirm: string
  readonly writeTab: string
  readonly previewTab: string
  readonly bold: string
  readonly italic: string
  readonly strikethrough: string
  readonly spoiler: string
  readonly mention: string
  readonly timecode: string
}

export const DEFAULT_DESIGN_SYSTEM_MESSAGES: DesignSystemMessages = {
  close: '关闭',
  cancel: '取消',
  confirm: '确认',
  retry: '重试',
  clear: '清空输入',
  copy: '复制',
  copied: '已复制',
  loading: '加载中…',
  showPassword: '显示密码',
  hidePassword: '隐藏密码',
  sendCode: '获取验证码',
  resendCode: '重新发送',
  noMatches: '没有找到匹配项',
  searchPlaceholder: '搜索或选择…',
  prevPage: '上一页',
  nextPage: '下一页',
  jumpToPage: '跳转至指定页码',
  fastPrevPages: '向前快退 5 页',
  fastNextPages: '向后快进 5 页',
  paginationLabel: '分页导航',
  spoilerHint: '点击或悬停揭开剧透内容',
  tagPlaceholder: '输入标签后按回车添加…',
  addTag: '添加标签',
  removeTag: '移除标签',
  duplicateTagHint: '该标签已存在',
  maxTagsHint: '已达标签数量上限',
  dropFileHint: '点击选择或将文件拖拽至此处',
  rechooseFile: '重新选择',
  removeFile: '移除文件',
  fileTooLarge: '文件体积超出上限',
  decrease: '减少',
  increase: '增加',
  kaomojiTab: '颜文字',
  sparkleTab: '应援',
  emojiTab: '表情',
  recentTab: '最近',
  zoomIn: '放大画面',
  zoomOut: '缩小画面',
  resetZoom: '还原缩放',
  lightboxHint: '← / → 切换 · 滚轮或双击焦点缩放 · 拖拽平移',
  today: '今天',
  now: '此刻',
  hours: '时',
  minutes: '分',
  seconds: '秒',
  cropRotate: '旋转 90°',
  cropReset: '重置选区',
  cropConfirm: '应用裁剪',
  writeTab: '编辑',
  previewTab: '预览',
  bold: '加粗',
  italic: '斜体',
  strikethrough: '删除线',
  spoiler: '剧透黑幕',
  mention: '提及创作者',
  timecode: '插入时间点',
}

const DesignSystemMessagesContext = createContext<DesignSystemMessages>(
  DEFAULT_DESIGN_SYSTEM_MESSAGES,
)

export function DesignSystemMessagesProvider({
  messages,
  children,
}: {
  readonly messages: Partial<DesignSystemMessages>
  readonly children: ReactNode
}) {
  const merged = useMemo<DesignSystemMessages>(
    () => ({ ...DEFAULT_DESIGN_SYSTEM_MESSAGES, ...messages }),
    [messages],
  )
  return createElement(DesignSystemMessagesContext.Provider, { value: merged }, children)
}

export function useDesignSystemMessages(): DesignSystemMessages {
  return useContext(DesignSystemMessagesContext)
}

export interface DkfFieldContextValue {
  readonly controlId: string
  readonly labelId: string
  readonly descriptionId?: string
  readonly errorId?: string
  readonly errorText?: string
  readonly invalid: boolean
  readonly disabled: boolean
  readonly required: boolean
  readonly setFocusTarget: (el: HTMLElement | null) => void
}

export const DkfFieldContext = createContext<DkfFieldContextValue | null>(null)

export interface UseFieldControlOptions {
  readonly id?: string
  readonly invalid?: boolean | string
  readonly disabled?: boolean
  readonly required?: boolean
  readonly ariaDescribedBy?: string
}

export interface ResolvedFieldControlProps {
  readonly id: string | undefined
  readonly labelId: string | undefined
  readonly invalid: boolean
  readonly inlineErrorText: string | undefined
  readonly disabled: boolean
  readonly required: boolean
  readonly ariaDescribedBy: string | undefined
  readonly bindFocusTarget: (el: HTMLElement | null) => void
}

/**
 * Bridges native & composite controls (`TextField`, `Textarea`, `Select`, `Combobox`,
 * `Autocomplete`, `NumberField`, `OtpInput`, `TagInput`, `DateTimePicker`, `FileDropzone`)
 * with `<Field>`:
 * - Clicking `<Field label>` deterministically focuses the inner primary control element.
 * - `invalid`, `disabled`, `required`, and `aria-describedby` propagate automatically without duplicate props.
 */
export function useFieldControl(options: UseFieldControlOptions = {}): ResolvedFieldControlProps {
  const ctx = useContext(DkfFieldContext)
  const targetRef = useRef<HTMLElement | null>(null)

  const id = options.id ?? ctx?.controlId
  const invalid = Boolean(options.invalid) || Boolean(ctx?.invalid)
  const inlineErrorText =
    typeof options.invalid === 'string' && options.invalid.trim().length > 0
      ? options.invalid
      : ctx?.errorText
  const disabled = Boolean(options.disabled) || Boolean(ctx?.disabled)
  const required = Boolean(options.required) || Boolean(ctx?.required)

  const describedByParts = [
    options.ariaDescribedBy,
    ctx?.errorId,
    ctx?.descriptionId,
  ].filter((part): part is string => Boolean(part))
  const ariaDescribedBy = describedByParts.length > 0 ? describedByParts.join(' ') : undefined

  const bindFocusTarget = useCallback(
    (el: HTMLElement | null) => {
      targetRef.current = el
      ctx?.setFocusTarget(el)
    },
    [ctx],
  )

  useEffect(() => {
    return () => {
      ctx?.setFocusTarget(null)
    }
  }, [ctx])

  return {
    id,
    labelId: ctx?.labelId,
    invalid,
    inlineErrorText,
    disabled,
    required,
    ariaDescribedBy,
    bindFocusTarget,
  }
}

export function resolveTestId(
  testId?: string,
  restProps?: Readonly<Record<string, unknown>>,
  fallback?: string,
): string | undefined {
  if (testId) return testId
  const raw = restProps?.['data-testid']
  if (typeof raw === 'string' && raw.length > 0) return raw
  return fallback
}
