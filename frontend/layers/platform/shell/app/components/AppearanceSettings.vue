<script setup lang="ts">
import { detectDevicePreferences, listAvailableTimezones } from '@dokidoki/config'
import type { UserVisualSettings } from '@dokidoki/contracts'
import { useAuth } from '@dokidoki/platform-auth'
import { useConsoleI18n } from '@dokidoki/platform-i18n'
import {
  DkButton, DkDialog, DkField, DkRadio, DkSelect, DkSwitch, DkTabs,
  normalizeHexColor, PRESET_THEME_SEEDS, type DkSelectOption, type DkTabItem,
} from '@dokidoki/ui'
import { computed, ref, watch } from 'vue'

const open = defineModel<boolean>('open', { required: true })
const { visualSettings, updateVisualSettings, resetPreferences } = useAuth()
const { t, supportedLocales, localeLabels } = useConsoleI18n()

const activeTab = ref<'visual' | 'regional'>('visual')
const tabItems = computed<DkTabItem[]>(() => [
  { id: 'visual', label: t('shell.appearance.tabs.visual') },
  { id: 'regional', label: t('shell.appearance.tabs.regional') },
])

const modes = ['system', 'light', 'dark'] as const
const unitSystems = ['metric', 'imperial'] as const
const switches = ['coloredSidebar', 'sharpAppearanceMode', 'flatAppearanceMode', 'reducedMotion'] as const

const currentColor = computed(() =>
  normalizeHexColor(visualSettings.value.themeColorCustom || visualSettings.value.themeColor).toLowerCase())

const palette = computed(() => {
  const options: DkSelectOption[] = PRESET_THEME_SEEDS.map(seed => ({
    value: seed.hex,
    label: t(`shell.appearance.palette.${seed.id}`),
  }))
  if (!options.some(option => option.value === currentColor.value)) {
    options.push({ value: currentColor.value, label: currentColor.value })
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
const saveFailed = ref(false)
watch([currentColor, open], () => { draft.value = currentColor.value }, { immediate: true })
watch(open, (isOpen) => {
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

      <div v-if="activeTab === 'visual'" class="appearance-settings__panel">
        <fieldset class="appearance-settings__modes">
          <legend>{{ t('shell.appearance.mode') }}</legend>
          <DkRadio
            v-for="mode in modes"
            :key="mode"
            name="appearance-theme"
            :value="mode"
            :label="t(`shell.appearance.${mode}`)"
            :model-value="visualSettings.themeType"
            @update:model-value="save({ themeType: mode })"
          />
        </fieldset>
        <DkSelect
          :label="t('shell.themePalette')"
          :options="palette"
          :model-value="currentColor"
          @update:model-value="hex => save({ themeColor: hex, themeColorCustom: '' })"
        />
        <div class="appearance-settings__color">
          <span class="appearance-settings__swatch" :style="{ backgroundColor: currentColor }" aria-hidden="true" />
          <DkField
            v-model="draft"
            :label="t('shell.appearance.customColor')"
            placeholder="#197650"
            :error="changedColor && invalidColor ? t('shell.appearance.invalidColor') : undefined"
            @enter="applyCustomColor"
          />
          <DkButton :disabled="invalidColor || !changedColor" @click="applyCustomColor">
            {{ t('shell.appearance.applyColor') }}
          </DkButton>
        </div>
        <DkSwitch
          v-for="key in switches"
          :key="key"
          :label="t(`shell.appearance.${key}`)"
          :model-value="visualSettings[key]"
          @update:model-value="value => save({ [key]: value })"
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
            class="appearance-settings__tz-action"
            @click="save({ timezone: deviceTimezone })"
          >
            {{ t('shell.appearance.useDeviceTimezone', { timezone: deviceTimezone }) }}
          </DkButton>
        </div>
        <fieldset class="appearance-settings__modes">
          <legend>{{ t('shell.appearance.unitSystem') }}</legend>
          <DkRadio
            v-for="unit in unitSystems"
            :key="unit"
            name="appearance-unit"
            :value="unit"
            :label="t(`shell.appearance.units.${unit}`)"
            :model-value="visualSettings.unitSystem"
            @update:model-value="save({ unitSystem: unit })"
          />
        </fieldset>
        <DkSwitch
          :label="t('shell.appearance.dataSaverMode')"
          :model-value="visualSettings.dataSaverMode"
          @update:model-value="value => save({ dataSaverMode: value })"
        />
      </div>

      <p v-if="saveFailed" class="appearance-settings__error" role="alert">{{ t('shell.appearance.saveFailed') }}</p>
    </div>

    <template #footer>
      <DkButton variant="text" size="sm" icon="rotate-ccw" @click="onResetDefaults">
        {{ t('shell.appearance.resetDefaults') }}
      </DkButton>
    </template>
  </DkDialog>
</template>

<style scoped>
.appearance-settings,
.appearance-settings__panel {
  display: grid;
  gap: 16px;
}

.appearance-settings {
  padding: 4px;
}

.appearance-settings__modes {
  display: flex;
  flex-wrap: wrap;
  gap: 2px;
  margin: 0;
  padding: 0;
  border: 0;
}

.appearance-settings__modes legend {
  padding: 0;
  font-weight: 600;
}

.appearance-settings__color {
  display: flex;
  align-items: center;
  gap: 10px;
}

.appearance-settings__color .dk-field {
  min-width: 0;
}

.appearance-settings__swatch {
  flex: 0 0 20px;
  height: 20px;
  border-radius: var(--dk-radius-sm);
}

.appearance-settings__timezone {
  display: grid;
  gap: 8px;
}

.appearance-settings__tz-action {
  justify-self: start;
}

.appearance-settings__error {
  margin: 0;
  color: var(--md-sys-color-error);
}
</style>
