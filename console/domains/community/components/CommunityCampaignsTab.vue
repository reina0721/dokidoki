<script setup lang="ts">
import { usePermission } from '~/platform/auth'
import { reportApiErrorToast } from '~/platform/data'
import { useConsoleI18n } from '~/platform/i18n'
import {
  DkBadge,
  DkButton,
  DkCellMeta,
  DkConfirmDangerDialog,
  DkDataTable,
  DkDialog,
  DkDrawer,
  DkField,
  DkFilterBar,
  DkGrid,
  DkIconButton,
  DkKeyValue,
  DkSection,
  DkSelect,
  DkStack,
  DkSwitch,
  DkText,
  DkTonalRow,
  useToast,
  type DkKeyValueItem,
  type DkSelectOption,
  type DkTableColumn,
} from '~/ui'
import { keepPreviousData, useQuery } from '@tanstack/vue-query'
import { computed, reactive, ref } from 'vue'
import type {
  PlaygroundsAirdropAdmin,
  PlaygroundsFestivalTheme,
  PlaygroundsFloorRaffle,
  PlaygroundsTimeCapsule,
} from '../api/communityApi.ts'
import {
  localDateTimeInputToMs,
  msToLocalDateTimeInput,
  parseCsvPositiveInts,
  useCommunityApi,
} from '../composables/useCommunityApi.ts'

const { t, te, formatDateTime, formatNumber } = useConsoleI18n()
const { can } = usePermission()
const toast = useToast()
const api = useCommunityApi()

const canManage = computed(() => can({ allOf: ['admin.playgrounds.manage'] }))

// ---------------------------------------------------------------------------
// 1. Passphrase Airdrops CRUD
// ---------------------------------------------------------------------------

const airdropsQ = useQuery({
  queryKey: ['community', 'playgrounds', 'airdrops'],
  queryFn: ({ signal }) => api.listAirdrops(signal),
})

const airdropColumns = computed<DkTableColumn<PlaygroundsAirdropAdmin>[]>(() => [
  { key: 'title', label: t('community.common.title'), minWidth: '190px' },
  { key: 'rewardType', label: t('community.campaigns.colReward'), width: '140px' },
  { key: 'quota', label: t('community.campaigns.colQuota'), width: '120px', align: 'right' },
  { key: 'window', label: t('community.campaigns.colWindow'), width: '210px' },
  { key: 'enabled', label: t('community.common.status'), width: '100px' },
  { key: 'actions', label: t('community.common.actions'), width: '140px', align: 'right' },
])

const airdropDialogOpen = ref(false)
const editingAirdropId = ref<string | null>(null)
const airdropSaving = ref(false)
const airdropForm = reactive({
  title: '',
  description: '',
  passphrase: '',
  passphraseHint: '',
  rewardType: 'coins',
  rewardRef: '10',
  totalQuota: '100',
  remainingQuota: '100',
  minAccountAgeDays: '0',
  startAt: '',
  endAt: '',
  enabled: true,
})

function openCreateAirdrop() {
  editingAirdropId.value = null
  const now = Date.now()
  airdropForm.title = ''
  airdropForm.description = ''
  airdropForm.passphrase = ''
  airdropForm.passphraseHint = ''
  airdropForm.rewardType = 'coins'
  airdropForm.rewardRef = '10'
  airdropForm.totalQuota = '100'
  airdropForm.remainingQuota = '100'
  airdropForm.minAccountAgeDays = '0'
  airdropForm.startAt = msToLocalDateTimeInput(now)
  airdropForm.endAt = msToLocalDateTimeInput(now + 7 * 86_400_000)
  airdropForm.enabled = true
  airdropDialogOpen.value = true
}

function openEditAirdrop(item: PlaygroundsAirdropAdmin) {
  editingAirdropId.value = item.airdropId
  airdropForm.title = item.title
  airdropForm.description = item.description ?? ''
  airdropForm.passphrase = ''
  airdropForm.passphraseHint = item.passphraseHint ?? ''
  airdropForm.rewardType = item.rewardType
  airdropForm.rewardRef = item.rewardRef
  airdropForm.totalQuota = String(item.totalQuota)
  airdropForm.remainingQuota = String(item.remainingQuota)
  airdropForm.minAccountAgeDays = String(item.minAccountAgeDays)
  airdropForm.startAt = msToLocalDateTimeInput(item.startAt)
  airdropForm.endAt = msToLocalDateTimeInput(item.endAt)
  airdropForm.enabled = item.enabled
  airdropDialogOpen.value = true
}

async function saveAirdrop() {
  const startAt = localDateTimeInputToMs(airdropForm.startAt)
  const endAt = localDateTimeInputToMs(airdropForm.endAt)
  if (!airdropForm.title.trim() || !startAt || !endAt) return
  airdropSaving.value = true
  try {
    if (editingAirdropId.value) {
      await api.updateAirdrop(editingAirdropId.value, {
        title: airdropForm.title.trim(),
        description: airdropForm.description.trim() || undefined,
        passphrase: airdropForm.passphrase.trim() || undefined,
        passphraseHint: airdropForm.passphraseHint.trim() || undefined,
        rewardType: airdropForm.rewardType.trim() || undefined,
        rewardRef: airdropForm.rewardRef.trim() || undefined,
        remainingQuota: Math.max(0, Number.parseInt(airdropForm.remainingQuota, 10) || 0),
        minAccountAgeDays: Math.max(0, Number.parseInt(airdropForm.minAccountAgeDays, 10) || 0),
        enabled: airdropForm.enabled,
        startAt,
        endAt,
      })
      toast.success(t('community.campaigns.airdropUpdateSuccess'))
    } else {
      if (!airdropForm.passphrase.trim()) return
      await api.createAirdrop({
        title: airdropForm.title.trim(),
        description: airdropForm.description.trim() || undefined,
        passphrase: airdropForm.passphrase.trim(),
        passphraseHint: airdropForm.passphraseHint.trim() || undefined,
        rewardType: airdropForm.rewardType.trim() || 'coins',
        rewardRef: airdropForm.rewardRef.trim() || undefined,
        totalQuota: Math.max(1, Number.parseInt(airdropForm.totalQuota, 10) || 1),
        minAccountAgeDays: Math.max(0, Number.parseInt(airdropForm.minAccountAgeDays, 10) || 0),
        enabled: airdropForm.enabled,
        startAt,
        endAt,
      })
      toast.success(t('community.campaigns.airdropCreateSuccess'))
    }
    airdropDialogOpen.value = false
    await airdropsQ.refetch()
  } catch (err) {
    reportApiErrorToast(err, t('community.campaigns.airdropSaveFailed'))
  } finally {
    airdropSaving.value = false
  }
}

const deleteAirdropOpen = ref(false)
const deleteAirdropTarget = ref<PlaygroundsAirdropAdmin | null>(null)
const airdropDeleting = ref(false)

async function confirmDeleteAirdrop() {
  if (!deleteAirdropTarget.value) return
  airdropDeleting.value = true
  try {
    await api.deleteAirdrop(deleteAirdropTarget.value.airdropId)
    toast.success(t('community.campaigns.airdropDeleteSuccess'))
    deleteAirdropOpen.value = false
    deleteAirdropTarget.value = null
    await airdropsQ.refetch()
  } catch (err) {
    reportApiErrorToast(err, t('community.campaigns.airdropDeleteFailed'))
  } finally {
    airdropDeleting.value = false
  }
}

// ---------------------------------------------------------------------------
// 2. Festival Themes CRUD
// ---------------------------------------------------------------------------

const themesQ = useQuery({
  queryKey: ['community', 'playgrounds', 'festival-themes'],
  queryFn: ({ signal }) => api.listFestivalThemes(signal),
})

const themeColumns = computed<DkTableColumn<PlaygroundsFestivalTheme>[]>(() => [
  { key: 'name', label: t('community.campaigns.colThemeName'), minWidth: '180px' },
  { key: 'priority', label: t('community.campaigns.colPriority'), width: '90px', align: 'right' },
  { key: 'accentColor', label: t('community.campaigns.colAccent'), width: '110px' },
  { key: 'flags', label: t('community.common.status'), width: '160px' },
  { key: 'actions', label: t('community.common.actions'), width: '140px', align: 'right' },
])

const themeDialogOpen = ref(false)
const editingThemeId = ref<string | null>(null)
const themeSaving = ref(false)
const themeForm = reactive({
  themeId: '',
  name: '',
  description: '',
  accentColor: '#F06E9C',
  skinKey: '',
  particlePreset: '',
  bannerText: '',
  priority: '100',
  startAt: '',
  endAt: '',
  enabled: true,
  killSwitch: false,
  previewOnly: false,
  previewAllowUidsCsv: '',
})

function openCreateTheme() {
  editingThemeId.value = null
  const now = Date.now()
  themeForm.themeId = ''
  themeForm.name = ''
  themeForm.description = ''
  themeForm.accentColor = '#F06E9C'
  themeForm.skinKey = ''
  themeForm.particlePreset = ''
  themeForm.bannerText = ''
  themeForm.priority = '100'
  themeForm.startAt = msToLocalDateTimeInput(now)
  themeForm.endAt = msToLocalDateTimeInput(now + 7 * 86_400_000)
  themeForm.enabled = true
  themeForm.killSwitch = false
  themeForm.previewOnly = false
  themeForm.previewAllowUidsCsv = ''
  themeDialogOpen.value = true
}

function openEditTheme(item: PlaygroundsFestivalTheme) {
  editingThemeId.value = item.themeId
  themeForm.themeId = item.themeId
  themeForm.name = item.name
  themeForm.description = item.description ?? ''
  themeForm.accentColor = item.accentColor ?? ''
  themeForm.skinKey = item.skinKey ?? ''
  themeForm.particlePreset = item.particlePreset ?? ''
  themeForm.bannerText = item.bannerText ?? ''
  themeForm.priority = String(item.priority)
  themeForm.startAt = msToLocalDateTimeInput(item.startAt)
  themeForm.endAt = msToLocalDateTimeInput(item.endAt)
  themeForm.enabled = item.enabled
  themeForm.killSwitch = item.killSwitch
  themeForm.previewOnly = item.previewOnly
  themeForm.previewAllowUidsCsv = (item.previewAllowUids ?? []).join(', ')
  themeDialogOpen.value = true
}

async function saveTheme() {
  const startAt = localDateTimeInputToMs(themeForm.startAt)
  const endAt = localDateTimeInputToMs(themeForm.endAt)
  if (!themeForm.name.trim() || !startAt || !endAt) return
  themeSaving.value = true
  const common = {
    name: themeForm.name.trim(),
    description: themeForm.description.trim() || undefined,
    accentColor: themeForm.accentColor.trim() || undefined,
    skinKey: themeForm.skinKey.trim() || undefined,
    particlePreset: themeForm.particlePreset.trim() || undefined,
    bannerText: themeForm.bannerText.trim() || undefined,
    priority: Number.parseInt(themeForm.priority, 10) || 0,
    startAt,
    endAt,
    enabled: themeForm.enabled,
    killSwitch: themeForm.killSwitch,
    previewOnly: themeForm.previewOnly,
    previewAllowUids: parseCsvPositiveInts(themeForm.previewAllowUidsCsv),
  }
  try {
    if (editingThemeId.value) {
      await api.updateFestivalTheme(editingThemeId.value, common)
      toast.success(t('community.campaigns.themeUpdateSuccess'))
    } else {
      if (!themeForm.themeId.trim()) return
      await api.createFestivalTheme({ themeId: themeForm.themeId.trim(), ...common })
      toast.success(t('community.campaigns.themeCreateSuccess'))
    }
    themeDialogOpen.value = false
    await themesQ.refetch()
  } catch (err) {
    reportApiErrorToast(err, t('community.campaigns.themeSaveFailed'))
  } finally {
    themeSaving.value = false
  }
}

const deleteThemeOpen = ref(false)
const deleteThemeTarget = ref<PlaygroundsFestivalTheme | null>(null)
const themeDeleting = ref(false)

async function confirmDeleteTheme() {
  if (!deleteThemeTarget.value) return
  themeDeleting.value = true
  try {
    await api.deleteFestivalTheme(deleteThemeTarget.value.themeId)
    toast.success(t('community.campaigns.themeDeleteSuccess'))
    deleteThemeOpen.value = false
    deleteThemeTarget.value = null
    await themesQ.refetch()
  } catch (err) {
    reportApiErrorToast(err, t('community.campaigns.themeDeleteFailed'))
  } finally {
    themeDeleting.value = false
  }
}

// ---------------------------------------------------------------------------
// 3. Comment Floor Raffles Supervision & Draw (GET /api/v1/admin/raffles)
// ---------------------------------------------------------------------------

const raffleStatus = ref<'all' | 'open' | 'drawn' | 'canceled'>('all')
const rafflePage = ref(1)
const raffleStatusOptions = computed<DkSelectOption[]>(() => [
  { value: 'all', label: t('community.common.all') },
  { value: 'open', label: t('community.campaigns.raffleStatusOpen') },
  { value: 'drawn', label: t('community.campaigns.raffleStatusDrawn') },
  { value: 'canceled', label: t('community.campaigns.raffleStatusCanceled') },
])

const rafflesQ = useQuery({
  queryKey: ['community', 'playgrounds', 'raffles', raffleStatus, rafflePage],
  placeholderData: keepPreviousData,
  queryFn: ({ signal }) => api.listAdminRaffles({ status: raffleStatus.value, page: rafflePage.value, pageSize: 20 }, signal),
})

const raffleColumns = computed<DkTableColumn<PlaygroundsFloorRaffle>[]>(() => [
  { key: 'title', label: t('community.common.title'), minWidth: '200px' },
  { key: 'target', label: t('community.campaigns.colRaffleTarget'), width: '160px' },
  { key: 'drawMode', label: t('community.campaigns.colDrawMode'), width: '140px' },
  { key: 'status', label: t('community.common.status'), width: '100px' },
  { key: 'drawAt', label: t('community.campaigns.colDrawAt'), width: '155px' },
  { key: 'actions', label: t('community.common.actions'), width: '180px', align: 'right' },
])

const activeRaffle = ref<PlaygroundsFloorRaffle | null>(null)
const raffleDrawerOpen = ref(false)
const drawingRaffleId = ref<string | null>(null)

function openRaffleDrawer(item: PlaygroundsFloorRaffle) {
  activeRaffle.value = item
  raffleDrawerOpen.value = true
}

async function triggerRaffleDraw(item: PlaygroundsFloorRaffle) {
  drawingRaffleId.value = item.raffleId
  try {
    const res = await api.drawFloorRaffle(item.raffleId)
    activeRaffle.value = res
    toast.success(t('community.campaigns.raffleDrawSuccess', { count: res.result?.winners.length ?? 0 }))
    await rafflesQ.refetch()
  } catch (err) {
    reportApiErrorToast(err, t('community.campaigns.raffleDrawFailed'))
  } finally {
    drawingRaffleId.value = null
  }
}

const raffleMetaItems = computed<DkKeyValueItem[]>(() => {
  const r = activeRaffle.value
  if (!r) return []
  return [
    { key: 'creator', label: t('community.common.authorUid'), value: `#${r.creatorUid}`, tabular: true },
    { key: 'target', label: t('community.campaigns.colRaffleTarget'), value: `${r.targetType}:${r.targetRef}`, mono: true },
    { key: 'winners', label: t('community.campaigns.colWinnerCount'), value: String(r.winnerCount), tabular: true },
    { key: 'drawAt', label: t('community.campaigns.colDrawAt'), value: formatDateTime(r.drawAt), tabular: true },
  ]
})

// ---------------------------------------------------------------------------
// 4. Time Capsules Moderation (GET / DELETE /api/v1/admin/time-capsules)
// ---------------------------------------------------------------------------

const capsuleVisibility = ref<'all' | 'public' | 'private'>('all')
const capsuleSearch = ref('')
const capsulePage = ref(1)
const capsuleVisOptions = computed<DkSelectOption[]>(() => [
  { value: 'all', label: t('community.common.all') },
  { value: 'public', label: t('community.campaigns.visPublic') },
  { value: 'private', label: t('community.campaigns.visPrivate') },
])

const capsulesQ = useQuery({
  queryKey: ['community', 'playgrounds', 'time-capsules', capsuleVisibility, capsuleSearch, capsulePage],
  placeholderData: keepPreviousData,
  queryFn: ({ signal }) =>
    api.listAdminTimeCapsules(
      {
        visibility: capsuleVisibility.value,
        q: capsuleSearch.value,
        page: capsulePage.value,
        pageSize: 20,
      },
      signal,
    ),
})

const capsuleColumns = computed<DkTableColumn<PlaygroundsTimeCapsule>[]>(() => [
  { key: 'title', label: t('community.common.title'), minWidth: '210px' },
  { key: 'authorUid', label: t('community.common.authorUid'), width: '100px' },
  { key: 'visibility', label: t('community.common.visibility'), width: '110px' },
  { key: 'unlockAt', label: t('community.campaigns.colUnlockAt'), width: '155px' },
  { key: 'actions', label: t('community.common.actions'), width: '100px', align: 'right' },
])

const deleteCapsuleTarget = ref<PlaygroundsTimeCapsule | null>(null)
const deleteCapsuleOpen = ref(false)
const capsuleDeleting = ref(false)

async function confirmDeleteCapsule() {
  if (!deleteCapsuleTarget.value) return
  capsuleDeleting.value = true
  try {
    await api.deleteAdminTimeCapsule(deleteCapsuleTarget.value.capsuleId)
    toast.success(t('community.campaigns.capsuleDeleteSuccess'))
    deleteCapsuleOpen.value = false
    deleteCapsuleTarget.value = null
    await capsulesQ.refetch()
  } catch (err) {
    reportApiErrorToast(err, t('community.campaigns.capsuleDeleteFailed'))
  } finally {
    capsuleDeleting.value = false
  }
}
</script>

<template>
  <DkStack gap="lg">
    <!-- Airdrops Section -->
    <DkSection
      :title="t('community.campaigns.airdropsTitle')"
      :description="t('community.campaigns.airdropsDesc')"
    >
      <template #actions>
        <DkButton variant="tonal" size="sm" icon="refresh" :loading="airdropsQ.isFetching.value" @click="airdropsQ.refetch()">
          {{ t('community.common.refresh') }}
        </DkButton>
        <DkButton v-if="canManage" variant="filled" size="sm" icon="plus" @click="openCreateAirdrop">
          {{ t('community.campaigns.createAirdropBtn') }}
        </DkButton>
      </template>

      <DkDataTable
        :rows="[...(airdropsQ.data.value ?? [])]"
        :columns="airdropColumns"
        row-key="airdropId"
        :failed="airdropsQ.isError.value"
        :loading="airdropsQ.isFetching.value"
        :stale="airdropsQ.isPlaceholderData.value"
        :max-height="260"
        :empty-title="t('community.campaigns.emptyAirdrops')"
        :row-action-label="t('community.common.edit')"
        @retry="airdropsQ.refetch()"
        @row-click="openEditAirdrop"
      >
        <template #cell-rewardType="{ row }">
          <DkText variant="body">{{ row.rewardType }} · {{ row.rewardRef }}</DkText>
        </template>
        <template #cell-quota="{ row }">
          <DkText variant="body" tabular>{{ formatNumber(row.remainingQuota) }} / {{ formatNumber(row.totalQuota) }}</DkText>
        </template>
        <template #cell-window="{ row }">
          <DkText variant="caption" tone="muted" tabular>{{ formatDateTime(row.startAt) }} → {{ formatDateTime(row.endAt) }}</DkText>
        </template>
        <template #cell-enabled="{ row }">
          <DkBadge :tone="row.enabled ? 'success' : 'neutral'" size="sm">
            {{ row.enabled ? t('community.common.enabled') : t('community.common.disabled') }}
          </DkBadge>
        </template>
        <template #cell-actions="{ row }">
          <DkStack v-if="canManage" direction="row" gap="xs" align="center" justify="end" @click.stop>
            <DkButton variant="tonal" size="sm" icon="sliders" @click="openEditAirdrop(row)">
              {{ t('community.common.edit') }}
            </DkButton>
            <DkIconButton icon="trash" :label="t('community.common.delete')" @click="() => { deleteAirdropTarget = row; deleteAirdropOpen = true }" />
          </DkStack>
        </template>
      </DkDataTable>
    </DkSection>

    <!-- Festival Themes Section -->
    <DkSection
      :title="t('community.campaigns.themesTitle')"
      :description="t('community.campaigns.themesDesc')"
    >
      <template #actions>
        <DkButton variant="tonal" size="sm" icon="refresh" :loading="themesQ.isFetching.value" @click="themesQ.refetch()">
          {{ t('community.common.refresh') }}
        </DkButton>
        <DkButton v-if="canManage" variant="filled" size="sm" icon="plus" @click="openCreateTheme">
          {{ t('community.campaigns.createThemeBtn') }}
        </DkButton>
      </template>

      <DkDataTable
        :rows="[...(themesQ.data.value ?? [])]"
        :columns="themeColumns"
        row-key="themeId"
        :failed="themesQ.isError.value"
        :loading="themesQ.isFetching.value"
        :stale="themesQ.isPlaceholderData.value"
        :max-height="260"
        :empty-title="t('community.campaigns.emptyThemes')"
        :row-action-label="t('community.common.edit')"
        @retry="themesQ.refetch()"
        @row-click="openEditTheme"
      >
        <template #cell-name="{ row }">
          <DkCellMeta :primary="row.name" :secondary="row.themeId" mono-secondary />
        </template>
        <template #cell-priority="{ row }">
          <DkText variant="body" tabular>{{ row.priority }}</DkText>
        </template>
        <template #cell-accentColor="{ row }">
          <DkStack v-if="row.accentColor" direction="row" gap="xs" align="center">
            <span class="dk-swatch" :style="{ backgroundColor: row.accentColor }" />
            <DkText as="code" variant="mono" tone="muted">{{ row.accentColor }}</DkText>
          </DkStack>
          <DkText v-else variant="caption" tone="muted">—</DkText>
        </template>
        <template #cell-flags="{ row }">
          <DkStack direction="row" gap="xs" align="center" wrap>
            <DkBadge v-if="row.killSwitch" tone="danger" size="sm">{{ t('community.campaigns.killSwitch') }}</DkBadge>
            <DkBadge v-else-if="row.previewOnly" tone="warning" size="sm">{{ t('community.campaigns.previewOnly') }}</DkBadge>
            <DkBadge :tone="row.enabled ? 'success' : 'neutral'" size="sm">
              {{ row.enabled ? t('community.common.enabled') : t('community.common.disabled') }}
            </DkBadge>
          </DkStack>
        </template>
        <template #cell-actions="{ row }">
          <DkStack v-if="canManage" direction="row" gap="xs" align="center" justify="end" @click.stop>
            <DkButton variant="tonal" size="sm" icon="sliders" @click="openEditTheme(row)">
              {{ t('community.common.edit') }}
            </DkButton>
            <DkIconButton icon="trash" :label="t('community.common.delete')" @click="() => { deleteThemeTarget = row; deleteThemeOpen = true }" />
          </DkStack>
        </template>
      </DkDataTable>
    </DkSection>

    <!-- Floor Raffles Supervision Section -->
    <DkSection
      :title="t('community.campaigns.rafflesTitle')"
      :description="t('community.campaigns.rafflesDesc')"
    >
      <DkDataTable
        :rows="rafflesQ.data.value?.items ?? []"
        :columns="raffleColumns"
        row-key="raffleId"
        :failed="rafflesQ.isError.value"
        :loading="rafflesQ.isFetching.value"
        :stale="rafflesQ.isPlaceholderData.value"
        :page="rafflePage"
        :max-height="280"
        :page-meta="
          rafflesQ.data.value
            ? {
              page: rafflesQ.data.value.page,
              pageSize: rafflesQ.data.value.pageSize,
              total: rafflesQ.data.value.total,
              hasMore: rafflesQ.data.value.hasMore,
            }
            : null
        "
        :empty-title="t('community.campaigns.emptyRaffles')"
        :row-action-label="t('community.common.review')"
        @retry="rafflesQ.refetch()"
        @row-click="openRaffleDrawer"
        @update:page="p => { rafflePage = p }"
      >
        <template #toolbar>
          <DkFilterBar
            :show-search="false"
            :show-reset="raffleStatus !== 'all'"
            :loading="rafflesQ.isFetching.value"
            :reset-label="t('community.common.reset')"
            :refresh-label="t('community.common.refresh')"
            @reset="() => { raffleStatus = 'all'; rafflePage = 1 }"
            @refresh="rafflesQ.refetch()"
          >
            <DkSelect v-model="raffleStatus" :label="t('community.common.status')" :options="raffleStatusOptions" @update:model-value="rafflePage = 1" />
          </DkFilterBar>
        </template>

        <template #cell-title="{ row }">
          <DkCellMeta :primary="row.title" :secondary="row.raffleId" mono-secondary />
        </template>
        <template #cell-target="{ row }">
          <DkText as="code" variant="mono" tone="muted">{{ row.targetType }}:{{ row.targetRef }}</DkText>
        </template>
        <template #cell-drawMode="{ row }">
          <DkBadge tone="info" size="sm">{{ te(null, row.drawMode) }}</DkBadge>
        </template>
        <template #cell-status="{ row }">
          <DkBadge :tone="row.status === 'drawn' ? 'success' : row.status === 'open' ? 'warning' : 'neutral'" size="sm">
            {{ te(null, row.status) }}
          </DkBadge>
        </template>
        <template #cell-drawAt="{ row }">
          <DkText variant="caption" tone="muted" tabular>{{ formatDateTime(row.drawAt) }}</DkText>
        </template>
        <template #cell-actions="{ row }">
          <DkStack direction="row" gap="xs" align="center" justify="end" @click.stop>
            <DkButton variant="tonal" size="sm" icon="eye" @click="openRaffleDrawer(row)">
              {{ t('community.common.review') }}
            </DkButton>
            <DkButton
              v-if="canManage && row.status === 'open'"
              variant="filled"
              size="sm"
              icon="play"
              :loading="drawingRaffleId === row.raffleId"
              @click="triggerRaffleDraw(row)"
            >
              {{ t('community.campaigns.drawNowBtn') }}
            </DkButton>
          </DkStack>
        </template>
      </DkDataTable>
    </DkSection>

    <!-- Time Capsules Moderation Section -->
    <DkSection
      :title="t('community.campaigns.capsulesTitle')"
      :description="t('community.campaigns.capsulesDesc')"
    >
      <DkDataTable
        :rows="capsulesQ.data.value?.items ?? []"
        :columns="capsuleColumns"
        row-key="capsuleId"
        :failed="capsulesQ.isError.value"
        :loading="capsulesQ.isFetching.value"
        :stale="capsulesQ.isPlaceholderData.value"
        :page="capsulePage"
        :max-height="280"
        :page-meta="
          capsulesQ.data.value
            ? {
              page: capsulesQ.data.value.page,
              pageSize: capsulesQ.data.value.pageSize,
              total: capsulesQ.data.value.total,
              hasMore: capsulesQ.data.value.hasMore,
            }
            : null
        "
        :empty-title="t('community.campaigns.emptyCapsules')"
        @retry="capsulesQ.refetch()"
        @update:page="p => { capsulePage = p }"
      >
        <template #toolbar>
          <DkFilterBar
            v-model:search="capsuleSearch"
            :search-placeholder="t('community.campaigns.capsuleSearchPlaceholder')"
            :show-reset="Boolean(capsuleSearch || capsuleVisibility !== 'all')"
            :loading="capsulesQ.isFetching.value"
            :reset-label="t('community.common.reset')"
            :refresh-label="t('community.common.refresh')"
            @reset="() => { capsuleSearch = ''; capsuleVisibility = 'all'; capsulePage = 1 }"
            @refresh="capsulesQ.refetch()"
          >
            <DkSelect v-model="capsuleVisibility" :label="t('community.common.visibility')" :options="capsuleVisOptions" @update:model-value="capsulePage = 1" />
          </DkFilterBar>
        </template>

        <template #cell-title="{ row }">
          <DkCellMeta :primary="row.title" :secondary="row.unlocked && row.content ? row.content : row.capsuleId" :mono-secondary="!row.unlocked" />
        </template>
        <template #cell-authorUid="{ row }">
          <DkText variant="body-strong" tabular>#{{ row.uid }}</DkText>
        </template>
        <template #cell-visibility="{ row }">
          <DkBadge :tone="row.visibility === 'public' ? 'info' : 'neutral'" size="sm">
            {{ row.visibility === 'public' ? t('community.campaigns.visPublic') : t('community.campaigns.visPrivate') }}
          </DkBadge>
        </template>
        <template #cell-unlockAt="{ row }">
          <DkText variant="caption" tone="muted" tabular>{{ formatDateTime(row.unlockAt) }}</DkText>
        </template>
        <template #cell-actions="{ row }">
          <DkIconButton
            v-if="canManage"
            icon="trash"
            :label="t('community.common.delete')"
            @click.stop="() => { deleteCapsuleTarget = row; deleteCapsuleOpen = true }"
          />
        </template>
      </DkDataTable>
    </DkSection>

    <!-- Raffle Inspector Drawer -->
    <DkDrawer
      v-model:open="raffleDrawerOpen"
      :title="activeRaffle?.title || t('community.campaigns.rafflesTitle')"
      :subtitle="activeRaffle?.raffleId"
      width="md"
    >
      <DkStack v-if="activeRaffle" gap="md">
        <DkSection surface="low">
          <DkKeyValue :items="raffleMetaItems" />
        </DkSection>
        <DkSection v-if="activeRaffle.result" :title="t('community.campaigns.raffleOutcomeTitle')">
          <DkStack gap="xs">
            <DkText variant="caption" tone="muted">
              {{ t('community.campaigns.raffleProofDigest') }}: {{ activeRaffle.result.resultDigest }}
            </DkText>
            <DkTonalRow v-for="w in activeRaffle.result.winners" :key="`${w.rank}-${w.uid}`">
              <DkText variant="body-strong" tabular>#{{ w.rank }} · UID #{{ w.uid }} (Floor {{ w.floor }})</DkText>
              <DkText as="code" variant="mono" tone="muted">{{ w.proofHash.slice(0, 12) }}</DkText>
            </DkTonalRow>
          </DkStack>
        </DkSection>
      </DkStack>
      <template #footer>
        <DkButton
          v-if="canManage && activeRaffle && activeRaffle.status === 'open'"
          variant="filled"
          icon="play"
          :loading="drawingRaffleId === activeRaffle.raffleId"
          @click="triggerRaffleDraw(activeRaffle)"
        >
          {{ t('community.campaigns.drawNowBtn') }}
        </DkButton>
      </template>
    </DkDrawer>

    <!-- Airdrop Dialog -->
    <DkDialog
      v-model:open="airdropDialogOpen"
      :title="editingAirdropId ? t('community.campaigns.editAirdropTitle') : t('community.campaigns.createAirdropBtn')"
      size="lg"
    >
      <DkStack gap="md">
        <DkField v-model="airdropForm.title" :label="t('community.common.title')" :required="true" />
        <DkGrid min-item-width="160px" gap="md">
          <DkField
            v-model="airdropForm.passphrase"
            :label="t('community.campaigns.passphraseLabel')"
            :required="!editingAirdropId"
          />
          <DkField v-model="airdropForm.passphraseHint" :label="t('community.campaigns.passphraseHintLabel')" />
        </DkGrid>
        <DkGrid min-item-width="160px" gap="md">
          <DkField v-model="airdropForm.rewardType" :label="t('community.campaigns.rewardTypeLabel')" :required="true" />
          <DkField v-model="airdropForm.rewardRef" :label="t('community.campaigns.rewardRefLabel')" />
          <DkField
            v-if="!editingAirdropId"
            v-model="airdropForm.totalQuota"
            type="number"
            :label="t('community.campaigns.totalQuotaLabel')"
            :required="true"
          />
          <DkField
            v-else
            v-model="airdropForm.remainingQuota"
            type="number"
            :label="t('community.campaigns.remainingQuotaLabel')"
          />
        </DkGrid>
        <DkGrid min-item-width="160px" gap="md">
          <DkField v-model="airdropForm.startAt" type="datetime-local" :label="t('community.campaigns.startAtLabel')" :required="true" />
          <DkField v-model="airdropForm.endAt" type="datetime-local" :label="t('community.campaigns.endAtLabel')" :required="true" />
          <DkField v-model="airdropForm.minAccountAgeDays" type="number" :label="t('community.achievements.minAgeLabel')" />
        </DkGrid>
        <DkSwitch v-model="airdropForm.enabled" :label="t('community.common.enabled')" />
      </DkStack>
      <template #footer>
        <DkButton variant="text" @click="airdropDialogOpen = false">{{ t('community.common.cancel') }}</DkButton>
        <DkButton variant="filled" icon="check" :loading="airdropSaving" @click="saveAirdrop">
          {{ t('community.common.save') }}
        </DkButton>
      </template>
    </DkDialog>

    <!-- Festival Theme Dialog -->
    <DkDialog
      v-model:open="themeDialogOpen"
      :title="editingThemeId ? t('community.campaigns.editThemeTitle') : t('community.campaigns.createThemeBtn')"
      size="lg"
    >
      <DkStack gap="md">
        <DkGrid min-item-width="160px" gap="md">
          <DkField v-model="themeForm.themeId" :label="t('community.campaigns.themeIdLabel')" :disabled="Boolean(editingThemeId)" :required="true" />
          <DkField v-model="themeForm.name" :label="t('community.campaigns.colThemeName')" :required="true" />
          <DkField v-model="themeForm.priority" type="number" :label="t('community.campaigns.colPriority')" />
        </DkGrid>
        <DkGrid min-item-width="160px" gap="md">
          <DkField v-model="themeForm.accentColor" :label="t('community.campaigns.colAccent')" placeholder="#F06E9C" />
          <DkField v-model="themeForm.skinKey" :label="t('community.campaigns.skinKeyLabel')" />
          <DkField v-model="themeForm.particlePreset" :label="t('community.campaigns.particlePresetLabel')" />
        </DkGrid>
        <DkField v-model="themeForm.bannerText" :label="t('community.campaigns.bannerTextLabel')" />
        <DkGrid min-item-width="160px" gap="md">
          <DkField v-model="themeForm.startAt" type="datetime-local" :label="t('community.campaigns.startAtLabel')" :required="true" />
          <DkField v-model="themeForm.endAt" type="datetime-local" :label="t('community.campaigns.endAtLabel')" :required="true" />
        </DkGrid>
        <DkField v-model="themeForm.previewAllowUidsCsv" :label="t('community.campaigns.previewUidsLabel')" placeholder="1001, 1002" />
        <DkStack direction="row" gap="lg" align="center" wrap>
          <DkSwitch v-model="themeForm.enabled" :label="t('community.common.enabled')" />
          <DkSwitch v-model="themeForm.previewOnly" :label="t('community.campaigns.previewOnly')" />
          <DkSwitch v-model="themeForm.killSwitch" :label="t('community.campaigns.killSwitch')" />
        </DkStack>
      </DkStack>
      <template #footer>
        <DkButton variant="text" @click="themeDialogOpen = false">{{ t('community.common.cancel') }}</DkButton>
        <DkButton variant="filled" icon="check" :loading="themeSaving" @click="saveTheme">
          {{ t('community.common.save') }}
        </DkButton>
      </template>
    </DkDialog>

    <DkConfirmDangerDialog
      v-model:open="deleteAirdropOpen"
      :title="t('community.campaigns.deleteAirdropTitle')"
      :impact-summary="deleteAirdropTarget ? t('community.campaigns.deleteAirdropImpact', { title: deleteAirdropTarget.title }) : undefined"
      :require-reason="false"
      :confirm-label="t('community.common.delete')"
      :cancel-label="t('community.common.cancel')"
      :loading="airdropDeleting"
      @confirm="confirmDeleteAirdrop"
    />

    <DkConfirmDangerDialog
      v-model:open="deleteThemeOpen"
      :title="t('community.campaigns.deleteThemeTitle')"
      :impact-summary="deleteThemeTarget ? t('community.campaigns.deleteThemeImpact', { name: deleteThemeTarget.name }) : undefined"
      :require-reason="false"
      :confirm-label="t('community.common.delete')"
      :cancel-label="t('community.common.cancel')"
      :loading="themeDeleting"
      @confirm="confirmDeleteTheme"
    />

    <DkConfirmDangerDialog
      v-model:open="deleteCapsuleOpen"
      :title="t('community.campaigns.deleteCapsuleTitle')"
      :impact-summary="deleteCapsuleTarget ? t('community.campaigns.deleteCapsuleImpact', { title: deleteCapsuleTarget.title }) : undefined"
      :require-reason="false"
      :confirm-label="t('community.common.delete')"
      :cancel-label="t('community.common.cancel')"
      :loading="capsuleDeleting"
      @confirm="confirmDeleteCapsule"
    />
  </DkStack>
</template>

<style scoped>
.dk-swatch {
  inline-size: 14px;
  block-size: 14px;
  border-radius: var(--dk-radius-pill);
}
</style>
