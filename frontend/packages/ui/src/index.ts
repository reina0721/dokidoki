// Layer 1: Foundation Tokens, OKLab Palette & Preference Hydration
export {
  PREFERENCE_COOKIE_KEY,
  PREFERENCE_STORAGE_KEY,
  PRESET_THEME_SEEDS,
  THEME_STORAGE_KEY,
  applyVisualSettingsToDocument,
  generateMd3Tokens,
  getThemeHydrationInlineScript,
  normalizeHexColor,
  readPendingPreferenceSync,
  readPreferenceStorage,
  readVisualSettingsMirror,
  readWorkbenchPreferences,
  resolveEffectiveDarkMode,
  resolveSystemReducedMotion,
  updateWorkbenchPreferences,
  writePendingPreferenceSync,
  writePreferenceStorage,
  type ApplyVisualSettingsOptions,
} from './tokens/palette.ts'
export { default as DkLocaleProvider } from './components/DkLocaleProvider.vue'
export { provideUiPreferences, useUiPreferences, type UiPreferenceContext } from './components/preference-context.ts'

// Layer 2: Typography, Prose & Structured Data Display
export { default as DkText } from './typography/DkText.vue'
export { default as DkCellMeta } from './typography/DkCellMeta.vue'
export { default as DkKeyValue, type DkKeyValueItem } from './typography/DkKeyValue.vue'
export { default as DkCodeBlock } from './typography/DkCodeBlock.vue'
export { default as DkKbd } from './typography/DkKbd.vue'

// Layer 3: Spatial Layout & Section Rhythm
export { default as DkStack } from './layout/DkStack.vue'
export { default as DkGrid } from './layout/DkGrid.vue'
export { default as DkSection } from './layout/DkSection.vue'
export { default as DkDivider } from './layout/DkDivider.vue'

// Layer 4: Bidirectional Motion & Temporal Choreography
export {
  DK_EASINGS,
  isReducedMotionActive,
  vRipple,
  type RippleDirectiveBindingValue,
  type RippleOptions,
} from './motion-ripple/directive.ts'
export {
  useAsyncVisualState,
  type AsyncVisualState,
  type AsyncVisualStateOptions,
} from './motion/useAsyncVisualState.ts'
export { default as DkStageTransition } from './motion/DkStageTransition.vue'
export { default as DkStateTransition } from './motion/DkStateTransition.vue'
export { default as DkAnimatedList } from './motion/DkAnimatedList.vue'
export { default as DkCollapse } from './motion/DkCollapse.vue'
export { default as DkRouteProgress } from './motion/DkRouteProgress.vue'

// Layer 5: Async Boundaries, Status & Feedback
export { default as DkAsyncBoundary } from './feedback/DkAsyncBoundary.vue'
export { default as DkSkeleton } from './feedback/DkSkeleton.vue'
export { default as DkLinearProgress } from './feedback/DkLinearProgress.vue'
export { default as DkBanner } from './feedback/DkBanner.vue'
export { default as DkSpinner } from './feedback/DkSpinner.vue'
export { default as DkEmptyState } from './components/DkEmptyState.vue'
export { default as DkQueryError } from './components/DkQueryError.vue'
export { default as DkToastHost } from './components/DkToastHost.vue'
export { dismissToast, pushToast, useToast, type DkToastItem, type ToastTone } from './components/toast.ts'
export { default as DkBatchTaskBar, type DkBatchTaskSummary } from './components/DkBatchTaskBar.vue'

// Layer 6 & Layer 7: Atomic Controls, Identity Primitives & Composite Workbench Organisms
export { default as DkActionMenu } from './components/DkActionMenu.vue'
export { default as DkAvatar } from './components/DkAvatar.vue'
export { default as DkBadge } from './components/DkBadge.vue'
export { default as DkButton } from './components/DkButton.vue'
export { default as DkCheckbox } from './components/DkCheckbox.vue'
export { default as DkCommandPalette, type DkPaletteCommand } from './components/DkCommandPalette.vue'
export { default as DkConfirmDangerDialog } from './components/DkConfirmDangerDialog.vue'
export { default as DkDataTable, type DkTableColumn } from './components/DkDataTable.vue'
export { default as DkDateRangePicker } from './components/DkDateRangePicker.vue'
export { default as DkDialog } from './components/DkDialog.vue'
export { default as DkDrawer } from './components/DkDrawer.vue'
export { default as DkElevatedCard } from './components/DkElevatedCard.vue'
export { default as DkField } from './components/DkField.vue'
export { default as DkFilterBar } from './components/DkFilterBar.vue'
export { default as DkFilterChips } from './components/DkFilterChips.vue'
export { default as DkIcon } from './components/DkIcon.vue'
export { default as DkIconButton } from './components/DkIconButton.vue'
export { default as DkInsetCanvas } from './components/DkInsetCanvas.vue'
export { default as DkMediaThumb } from './components/DkMediaThumb.vue'
export { default as DkNavFlyout } from './components/DkNavFlyout.vue'
export { default as DkNavGroupButton } from './components/DkNavGroupButton.vue'
export { default as DkRadio } from './components/DkRadio.vue'
export { default as DkReviewPanel } from './components/DkReviewPanel.vue'
export { default as DkSelect, type SelectOption as DkSelectOption } from './components/DkSelect.vue'
export { default as DkSplitReviewPane } from './components/DkSplitReviewPane.vue'
export { default as DkStatCard } from './components/DkStatCard.vue'
export { default as DkSwitch } from './components/DkSwitch.vue'
export { default as DkTabs, type DkTabItem } from './components/DkTabs.vue'
export { default as DkTonalRow } from './components/DkTonalRow.vue'
export { default as DkTooltip } from './components/DkTooltip.vue'
export { default as DkWorkPage } from './components/DkWorkPage.vue'
export { sanitizePreviewHtml } from './overlays-adapter/index.ts'

/**
 * Explicitly tear down an HTMLMediaElement decoder buffer when switching or unmounting review items
 * to prevent Chromium hardware decoder OOM across long moderation queues.
 */
export function disposeMediaElement(el: HTMLMediaElement | null | undefined): void {
  if (!el) return
  try {
    el.pause()
    el.removeAttribute('src')
    while (el.firstChild) {
      el.removeChild(el.firstChild)
    }
    el.load()
  } catch {
    // Ignore detached DOM errors
  }
}
