import DOMPurify from 'dompurify'
export { getCalendarLabels, getDateFieldTranslations } from './date-labels.ts'

export {
  ConfigProvider as DkLocaleProvider,
  useLocale,
  DateRangePickerRoot, DateRangePickerTrigger, DateRangePickerContent, DateRangePickerField,
  DateRangePickerInput, DateRangePickerCalendar, DateRangePickerHeading, DateRangePickerPrev, DateRangePickerNext,
  DateRangePickerGrid, DateRangePickerGridHead, DateRangePickerGridRow, DateRangePickerHeadCell,
  DateRangePickerGridBody, DateRangePickerCell, DateRangePickerCellTrigger,
  injectTooltipProviderContext, TooltipProvider, TooltipRoot, TooltipTrigger, TooltipContent, TooltipPortal,
  PopoverRoot, PopoverTrigger, PopoverPortal, PopoverContent,
  ToastProvider, ToastRoot, ToastViewport, ToastTitle, ToastDescription, ToastClose,
  DatePickerRoot,
  DatePickerField,
  DatePickerInput,
  type DatePickerInputProps,
  injectDateFieldRootContext,
  DatePickerTrigger,
  DatePickerContent,
  DatePickerCalendar,
  DatePickerHeading,
  DatePickerPrev,
  DatePickerNext,
  DatePickerGrid,
  DatePickerGridHead,
  DatePickerGridBody,
  DatePickerGridRow,
  DatePickerHeadCell,
  DatePickerCell,
  DatePickerCellTrigger,
  DropdownMenuItem,
  DropdownMenuRoot,
  DropdownMenuTrigger,
  DropdownMenuContent,
  DropdownMenuPortal,
  DropdownMenuRadioGroup,
  DropdownMenuRadioItem,
  DropdownMenuItemIndicator,
  DialogContent,
  DialogDescription,
  DialogOverlay,
  DialogPortal,
  DialogRoot,
  DialogTitle,
} from 'reka-ui'

export {
  FlexRender,
  getCoreRowModel,
  useVueTable,
  type ColumnDef,
  type RowSelectionState,
  type SortingState,
} from '@tanstack/vue-table'

export { defaultRangeExtractor, useVirtualizer } from '@tanstack/vue-virtual'

export function sanitizePreviewHtml(rawHtml: string): string {
  if (typeof window === 'undefined') return ''
  return DOMPurify.sanitize(rawHtml, {
    USE_PROFILES: { html: true },
    FORBID_TAGS: ['script', 'iframe', 'object', 'embed', 'form'],
    FORBID_ATTR: ['onerror', 'onload', 'onclick', 'onmouseover'],
  })
}
