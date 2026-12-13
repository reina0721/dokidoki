<script setup lang="ts">
import { detectDevicePreferences, listAvailableTimezones } from '@dokidoki/config'
import type { UserVisualSettings } from '@dokidoki/contracts'
import { useAuth } from '@dokidoki/platform-auth'
import { useConsoleI18n } from '@dokidoki/platform-i18n'
import {
  DkButton,
  DkDialog,
  DkField,
  DkRadio,
  DkSelect,
  DkStageTransition,
  DkSwitch,
  DkTabs,
  normalizeHexColor,
  PRESET_THEME_SEEDS,
  type DkSelectOption,
  type DkTabItem,
} from '@dokidoki/ui'
import { computed, ref, watch } from 'vue'

const open = defineModel<boolean>('open', { required: true })
const { visualSettings, updateVisualSettings, resetPreferences } = useAuth()
const { t, supportedLocales, localeLabels } = useConsoleI18n()

const activeTab = ref<'visual' | 'regional'>('visual')
const tabItems = computed<DkTabItem[]>(() => [
  { id: 'visual', label: t('shell.appearance.tabs.visual'), icon: 'sparkles' },
  { id: 'regional', label: t('shell.appearance.tabs.regional'), icon: 'globe' },
])

const modes = [
  { id: 'system', icon: 'monitor' },
  { id: 'light', icon: 'sun' },
  { id: 'dark', icon: 'moon' },
] as const
const unitSystems = ['metric', 'imperial'] as const
const switches = ['coloredSidebar', 'sharpAppearanceMode', 'flatAppearanceMode', 'reducedMotion'] as const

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
  if (isOpen) activeTab.value = 'visual'
})

async function save(patch: Partial<UserVisualSettings>) {
  saveFailed.value = false
  try {
    await updateVisualSettings(patch)
  } catch {
    saveFailed.value = true
  }
}

async function onResetDefaults() {
  saveFailed.value = false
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
  if (next === 'visual' || next === 'regional') {
    activeTab.value = next
  }
}
</script>

<template>
  <DkDialog v-model:open="open" :title="t('shell.appearance.title')" size="sm">
    <div class="appearance-settings">
      <DkTabs
        :model-value="activeTab"
        :items="tabItems"
        :label="t('shell.appearance.title')"
        @update:model-value="onTabChange"
      />

      <DkStageTransition :stage-key="activeTab" :order="['visual', 'regional']">
        <div v-if="activeTab === 'visual'" class="appearance-settings__panel">
        <fieldset class="appearance-settings__group">
          <legend class="appearance-settings__legend">{{ t('shell.appearance.mode') }}</legend>
          <div class="appearance-settings__segmented">
            <DkRadio
              v-for="mode in modes"
              :key="mode.id"
              variant="segment"
              name="appearance-theme"
              :icon="mode.icon"
              :value="mode.id"
              :label="t(`shell.appearance.${mode.id}`)"
              :model-value="visualSettings.themeType"
              @update:model-value="save({ themeType: mode.id })"
            />
          </div>
        </fieldset>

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

        <div class="appearance-settings__switches">
          <DkSwitch
            v-for="key in switches"
            :key="key"
            justify="between"
            :label="t(`shell.appearance.${key}`)"
            :model-value="visualSettings[key]"
            @update:model-value="value => save({ [key]: value })"
          />
        </div>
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

        <fieldset class="appearance-settings__group">
          <legend class="appearance-settings__legend">{{ t('shell.appearance.unitSystem') }}</legend>
          <div class="appearance-settings__segmented">
            <DkRadio
              v-for="unit in unitSystems"
              :key="unit"
              variant="segment"
              name="appearance-unit"
              :value="unit"
              :label="t(`shell.appearance.units.${unit}`)"
              :model-value="visualSettings.unitSystem"
              @update:model-value="save({ unitSystem: unit })"
            />
          </div>
        </fieldset>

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

.appearance-settings__group {
  display: flex;
  flex-direction: column;
  gap: 6px;
  margin: 0;
  padding: 0;
  border: 0;
  min-width: 0;
}

.appearance-settings__legend {
  padding: 0;
  margin-bottom: 4px;
  font-size: 12px;
  font-weight: 560;
  color: var(--md-sys-color-on-surface-variant);
}

.appearance-settings__segmented {
  display: flex;
  align-items: center;
  gap: 3px;
  padding: 3px;
  border-radius: var(--dk-radius-md);
  background: var(--dk-surface-inset);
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
  font-size: 12.5px;
}
</style>
