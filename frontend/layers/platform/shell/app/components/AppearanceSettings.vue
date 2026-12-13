<script setup lang="ts">
import { detectDevicePreferences, listAvailableTimezones } from '@dokidoki/config'
import type {
  InterfaceDensity,
  LoadingFeedbackStyle,
  SkeletonAnimationStyle,
  UserVisualSettings,
  WorkbenchDevicePreferences,
} from '@dokidoki/contracts'
import { notifyWorkbenchPreferencesChanged, useAuth } from '@dokidoki/platform-auth'
import { useConsoleI18n } from '@dokidoki/platform-i18n'
import {
  DkBanner,
  DkButton,
  DkDialog,
  DkField,
  DkOptionCard,
  DkSegmentedControl,
  DkSelect,
  DkStageTransition,
  DkSwitch,
  DkTabs,
  normalizeHexColor,
  PRESET_THEME_SEEDS,
  readWorkbenchPreferences,
  resetWorkbenchPreferences,
  subscribeWorkbenchPreferences,
  updateWorkbenchPreferences,
  type DkSegmentOption,
  type DkSelectOption,
  type DkTabItem,
} from '@dokidoki/ui'
import { computed, onBeforeUnmount, onMounted, ref, watch } from 'vue'

const open = defineModel<boolean>('open', { required: true })
const { visualSettings, effectiveReducedMotion, updateVisualSettings, resetPreferences } = useAuth()
const { t, supportedLocales, localeLabels } = useConsoleI18n()

type SettingsTab = 'visual' | 'motion' | 'regional'
const activeTab = ref<SettingsTab>('visual')
const tabOrder: readonly SettingsTab[] = ['visual', 'motion', 'regional']

const tabItems = computed<DkTabItem[]>(() => [
  { id: 'visual', label: t('shell.appearance.tabs.visual'), icon: 'sparkles' },
  { id: 'motion', label: t('shell.appearance.tabs.motion'), icon: 'activity' },
  { id: 'regional', label: t('shell.appearance.tabs.regional'), icon: 'globe' },
])

const wbPrefs = ref<WorkbenchDevicePreferences>(readWorkbenchPreferences())
let stopWbSub: (() => void) | undefined

onMounted(() => {
  wbPrefs.value = readWorkbenchPreferences()
  stopWbSub = subscribeWorkbenchPreferences((next) => {
    wbPrefs.value = next
  })
})

onBeforeUnmount(() => {
  stopWbSub?.()
})

const themeModeOptions = computed<DkSegmentOption[]>(() => [
  { value: 'system', label: t('shell.appearance.system'), icon: 'monitor' },
  { value: 'light', label: t('shell.appearance.light'), icon: 'sun' },
  { value: 'dark', label: t('shell.appearance.dark'), icon: 'moon' },
])

const densityOptions = computed<DkSegmentOption[]>(() => [
  { value: 'compact', label: t('shell.appearance.densityCompact') },
  { value: 'comfortable', label: t('shell.appearance.densityComfortable') },
])

const unitOptions = computed<DkSegmentOption[]>(() => [
  { value: 'metric', label: t('shell.appearance.units.metric') },
  { value: 'imperial', label: t('shell.appearance.units.imperial') },
])

const skeletonAnimOptions = computed<DkSegmentOption[]>(() => [
  { value: 'shimmer', label: t('shell.appearance.animShimmer') },
  { value: 'pulse', label: t('shell.appearance.animPulse') },
  { value: 'static', label: t('shell.appearance.animStatic') },
])

const loadingCards = computed(() => [
  {
    value: 'veil' as const,
    icon: 'sparkles',
    title: t('shell.appearance.loadingVeilTitle'),
    badge: t('shell.appearance.loadingVeilBadge'),
    description: t('shell.appearance.loadingVeilDesc'),
  },
  {
    value: 'skeleton' as const,
    icon: 'layers',
    title: t('shell.appearance.loadingSkeletonTitle'),
    badge: undefined,
    description: t('shell.appearance.loadingSkeletonDesc'),
  },
  {
    value: 'minimal' as const,
    icon: 'sliders',
    title: t('shell.appearance.loadingMinimalTitle'),
    badge: undefined,
    description: t('shell.appearance.loadingMinimalDesc'),
  },
])

const visualSwitches = ['coloredSidebar', 'sharpAppearanceMode', 'flatAppearanceMode'] as const

const currentColor = computed(() =>
  normalizeHexColor(visualSettings.value.themeColorCustom || visualSettings.value.themeColor).toLowerCase(),
)

const palette = computed(() => {
  const options: DkSelectOption[] = PRESET_THEME_SEEDS.map(seed => ({
    value: seed.hex,
    label: t(`shell.appearance.palette.${seed.id}`),
    swatch: seed.hex,
  }))
  if (!options.some(option => option.value === currentColor.value)) {
    options.push({
      value: currentColor.value,
      label: currentColor.value,
      swatch: currentColor.value,
    })
  }
  return options
})

const localeOptions = computed<DkSelectOption[]>(() =>
  supportedLocales.map(code => ({
    value: code,
    label: localeLabels[code] ?? code,
  })),
)

const deviceTimezone = computed(() => detectDevicePreferences().timezone)
const timezoneOptions = computed<DkSelectOption[]>(() =>
  listAvailableTimezones([visualSettings.value.timezone, deviceTimezone.value]).map(zone => ({
    value: zone,
    label: zone,
  })),
)

const draft = ref('')
const invalidColor = computed(() => !/^#[0-9a-f]{6}$/i.test(draft.value.trim()))
const changedColor = computed(() => draft.value.trim().toLowerCase() !== currentColor.value)
const previewSwatchColor = computed(() =>
  !invalidColor.value ? draft.value.trim().toLowerCase() : currentColor.value,
)
const saveFailed = ref(false)

watch([currentColor, open], () => {
  draft.value = currentColor.value
}, { immediate: true })

watch(open, isOpen => {
  saveFailed.value = false
  if (isOpen) {
    wbPrefs.value = readWorkbenchPreferences()
    activeTab.value = 'visual'
  }
})

async function save(patch: Partial<UserVisualSettings>) {
  saveFailed.value = false
  try {
    await updateVisualSettings(patch)
  } catch {
    saveFailed.value = true
  }
}

function saveWorkbench(patch: {
  loadingStyle?: LoadingFeedbackStyle
  skeletonAnimation?: SkeletonAnimationStyle
  density?: InterfaceDensity
}) {
  wbPrefs.value = updateWorkbenchPreferences(patch)
  notifyWorkbenchPreferencesChanged()
}

async function onResetDefaults() {
  saveFailed.value = false
  wbPrefs.value = resetWorkbenchPreferences()
  notifyWorkbenchPreferencesChanged()
  try {
    await resetPreferences()
  } catch {
    saveFailed.value = true
  }
}

function applyCustomColor() {
  if (changedColor.value && !invalidColor.value) {
    void save({ themeColorCustom: draft.value.trim().toLowerCase() })
  }
}

function onTabChange(next: string) {
  if (next === 'visual' || next === 'motion' || next === 'regional') {
    activeTab.value = next
  }
}
</script>

<template>
  <DkDialog v-model:open="open" :title="t('shell.appearance.title')" size="md">
    <div class="appearance-settings">
      <DkTabs
        :model-value="activeTab"
        :items="tabItems"
        :label="t('shell.appearance.title')"
        @update:model-value="onTabChange"
      />

      <DkStageTransition :stage-key="activeTab" :order="tabOrder">
        <div v-if="activeTab === 'visual'" class="appearance-settings__panel">
          <DkSegmentedControl
            name="appearance-theme"
            :label="t('shell.appearance.mode')"
            :options="themeModeOptions"
            :model-value="visualSettings.themeType"
            @update:model-value="mode => save({ themeType: mode as UserVisualSettings['themeType'] })"
          />

          <div class="appearance-settings__theme-box">
            <DkSelect
              :label="t('shell.themePalette')"
              :options="palette"
              :model-value="currentColor"
              @update:model-value="hex => save({ themeColor: hex, themeColorCustom: '' })"
            />

            <div class="appearance-settings__color-row">
              <div class="appearance-settings__color-input">
                <DkField
                  v-model="draft"
                  :label="t('shell.appearance.customColor')"
                  placeholder="#f06e8e"
                  :error="changedColor && invalidColor ? t('shell.appearance.invalidColor') : undefined"
                  @enter="applyCustomColor"
                >
                  <template #trailing>
                    <span class="appearance-settings__swatch-wrap" aria-hidden="true">
                      <span class="appearance-settings__swatch" :style="{ backgroundColor: previewSwatchColor }" />
                    </span>
                  </template>
                </DkField>
              </div>
              <DkButton
                size="md"
                variant="tonal"
                class="appearance-settings__apply-btn"
                :disabled="invalidColor || !changedColor"
                @click="applyCustomColor"
              >
                {{ t('shell.appearance.applyColor') }}
              </DkButton>
            </div>
          </div>

          <DkSegmentedControl
            name="appearance-density"
            :label="t('shell.appearance.density')"
            :options="densityOptions"
            :model-value="wbPrefs.density"
            @update:model-value="val => saveWorkbench({ density: val as InterfaceDensity })"
          />

          <div class="appearance-settings__switches">
            <DkSwitch
              v-for="key in visualSwitches"
              :key="key"
              justify="between"
              :label="t(`shell.appearance.${key}`)"
              :model-value="visualSettings[key]"
              @update:model-value="value => save({ [key]: value })"
            />
          </div>
        </div>

        <div v-else-if="activeTab === 'motion'" class="appearance-settings__panel">
          <div class="appearance-settings__switches">
            <DkSwitch
              justify="between"
              :label="t('shell.appearance.reducedMotion')"
              :model-value="visualSettings.reducedMotion"
              @update:model-value="value => save({ reducedMotion: value })"
            />
          </div>

          <DkBanner
            v-if="effectiveReducedMotion"
            tone="info"
            :description="t('shell.appearance.motionMutedHint')"
          />

          <div
            class="appearance-settings__cards"
            role="radiogroup"
            :aria-label="t('shell.appearance.loadingStyle')"
          >
            <span class="appearance-settings__group-label">{{ t('shell.appearance.loadingStyle') }}</span>
            <DkOptionCard
              v-for="card in loadingCards"
              :key="card.value"
              name="appearance-loading-style"
              :value="card.value"
              :icon="card.icon"
              :title="card.title"
              :badge="card.badge"
              :description="card.description"
              :disabled="effectiveReducedMotion"
              :model-value="wbPrefs.loadingStyle"
              @update:model-value="val => saveWorkbench({ loadingStyle: val as LoadingFeedbackStyle })"
            />
          </div>

          <DkSegmentedControl
            name="appearance-skeleton-anim"
            :label="t('shell.appearance.skeletonAnim')"
            :options="skeletonAnimOptions"
            :disabled="effectiveReducedMotion || wbPrefs.loadingStyle === 'minimal'"
            :model-value="wbPrefs.skeletonAnimation"
            @update:model-value="val => saveWorkbench({ skeletonAnimation: val as SkeletonAnimationStyle })"
          />
        </div>

        <div v-else class="appearance-settings__panel">
          <DkSelect
            :label="t('i18n.language')"
            :options="localeOptions"
            :model-value="visualSettings.locale"
            @update:model-value="next => save({ locale: next })"
          />

          <div class="appearance-settings__timezone">
            <DkSelect
              :label="t('shell.appearance.timezone')"
              :options="timezoneOptions"
              :model-value="visualSettings.timezone"
              @update:model-value="tz => save({ timezone: tz })"
            />
            <DkButton
              v-if="visualSettings.timezone !== deviceTimezone"
              variant="tonal"
              size="sm"
              icon="globe"
              class="appearance-settings__tz-action"
              @click="save({ timezone: deviceTimezone })"
            >
              {{ t('shell.appearance.useDeviceTimezone', { timezone: deviceTimezone }) }}
            </DkButton>
          </div>

          <DkSegmentedControl
            name="appearance-unit"
            :label="t('shell.appearance.unitSystem')"
            :options="unitOptions"
            :model-value="visualSettings.unitSystem"
            @update:model-value="unit => save({ unitSystem: unit as UserVisualSettings['unitSystem'] })"
          />

          <div class="appearance-settings__switches">
            <DkSwitch
              justify="between"
              :label="t('shell.appearance.dataSaverMode')"
              :model-value="visualSettings.dataSaverMode"
              @update:model-value="value => save({ dataSaverMode: value })"
            />
          </div>
        </div>
      </DkStageTransition>

      <p v-if="saveFailed" class="appearance-settings__error" role="alert">
        {{ t('shell.appearance.saveFailed') }}
      </p>
    </div>

    <template #footer>
      <DkButton variant="text" size="sm" icon="rotate-ccw" @click="onResetDefaults">
        {{ t('shell.appearance.resetDefaults') }}
      </DkButton>
    </template>
  </DkDialog>
</template>

<style scoped>
.appearance-settings {
  display: flex;
  flex-direction: column;
  gap: 16px;
}

.appearance-settings__panel {
  display: flex;
  flex-direction: column;
  gap: 14px;
}

.appearance-settings__cards {
  display: flex;
  flex-direction: column;
  gap: 8px;
}

.appearance-settings__group-label {
  font-size: var(--dk-text-xs);
  font-weight: var(--dk-weight-medium);
  color: var(--md-sys-color-on-surface-variant);
}

.appearance-settings__theme-box {
  display: flex;
  flex-direction: column;
  gap: 12px;
}

.appearance-settings__color-row {
  display: flex;
  align-items: flex-start;
  gap: 8px;
}

.appearance-settings__color-input {
  flex: 1 1 auto;
  min-width: 0;
}

.appearance-settings__apply-btn {
  margin-top: 20px;
  flex-shrink: 0;
}

.appearance-settings__swatch-wrap {
  display: inline-grid;
  place-items: center;
  padding-inline-end: 10px;
}

.appearance-settings__swatch {
  width: 16px;
  height: 16px;
  border-radius: calc(4px * var(--dk-radius-scale));
  box-shadow: inset 0 0 0 1px rgba(0, 0, 0, 0.14);
}

.appearance-settings__switches {
  display: flex;
  flex-direction: column;
  gap: 2px;
  padding: 6px 12px;
  border-radius: var(--dk-radius-md);
  background: var(--dk-surface-subtle);
}

.appearance-settings__timezone {
  display: flex;
  flex-direction: column;
  gap: 8px;
}

.appearance-settings__tz-action {
  align-self: flex-start;
}

.appearance-settings__error {
  margin: 0;
  padding: 8px 10px;
  border-radius: var(--dk-radius-sm);
  background: var(--md-sys-color-error-container);
  color: var(--md-sys-color-on-error-container);
  font-size: var(--dk-text-sm);
}
</style>
