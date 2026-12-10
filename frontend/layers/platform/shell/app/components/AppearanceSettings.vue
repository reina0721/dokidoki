<script setup lang="ts">
import type { UserVisualSettings } from '@dokidoki/contracts'
import { useAuth } from '@dokidoki/platform-auth'
import { useConsoleI18n } from '@dokidoki/platform-i18n'
import {
  DkButton, DkDialog, DkField, DkRadio, DkSelect, DkSwitch,
  normalizeHexColor, PRESET_THEME_SEEDS, type DkSelectOption,
} from '@dokidoki/ui'
import { computed, ref, watch } from 'vue'

const open = defineModel<boolean>('open', { required: true })
const { visualSettings, updateVisualSettings } = useAuth()
const { t } = useConsoleI18n()
const modes = ['system', 'light', 'dark'] as const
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

const draft = ref('')
const invalidColor = computed(() => !/^#[0-9a-f]{6}$/i.test(draft.value.trim()))
const changedColor = computed(() => draft.value.trim().toLowerCase() !== currentColor.value)
const saveFailed = ref(false)
watch([currentColor, open], () => { draft.value = currentColor.value }, { immediate: true })
watch(open, () => { saveFailed.value = false })

async function save(patch: Partial<UserVisualSettings>) {
  saveFailed.value = false
  try {
    await updateVisualSettings(patch)
  } catch {
    saveFailed.value = true
  }
}

function applyCustomColor() {
  if (changedColor.value && !invalidColor.value) {
    void save({ themeColorCustom: draft.value.trim().toLowerCase() })
  }
}
</script>

<template>
  <DkDialog v-model:open="open" :title="t('shell.appearance.title')" size="sm">
    <div class="appearance-settings">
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
      <p v-if="saveFailed" class="appearance-settings__error" role="alert">{{ t('shell.appearance.saveFailed') }}</p>
    </div>
  </DkDialog>
</template>

<style scoped>
.appearance-settings {
  display: grid;
  gap: 16px;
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

.appearance-settings__error {
  margin: 0;
  color: var(--md-sys-color-error);
}
</style>
