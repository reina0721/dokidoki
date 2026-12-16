<script setup lang="ts">
import { usePermission } from '~/platform/auth'
import { reportApiErrorToast } from '~/platform/data'
import { useConsoleI18n } from '~/platform/i18n'
import {
  DkBadge,
  DkBanner,
  DkButton,
  DkCellMeta,
  DkConfirmDangerDialog,
  DkDataTable,
  DkDialog,
  DkField,
  DkGrid,
  DkIconButton,
  DkSection,
  DkSelect,
  DkStack,
  DkSwitch,
  DkText,
  useToast,
  type DkSelectOption,
  type DkTableColumn,
} from '~/ui'
import { useQuery } from '@tanstack/vue-query'
import { computed, reactive, ref } from 'vue'
import type { OpenPlatformBot, OpenPlatformFeedScope } from '../api/communityApi.ts'
import { parseCsvStrings, useCommunityApi } from '../composables/useCommunityApi.ts'

const { t, formatDateTime } = useConsoleI18n()
const { can } = usePermission()
const toast = useToast()
const api = useCommunityApi()

const canManage = computed(() => can({ allOf: ['admin.openplatform.manage'] }))

// 1. Official Bots CRUD (4 endpoints: GET/POST/PATCH/DELETE /api/v1/admin/bots)
const botsQ = useQuery({
  queryKey: ['community', 'openplatform', 'bots'],
  queryFn: ({ signal }) => api.listAdminBots(signal),
})

const botColumns = computed<DkTableColumn<OpenPlatformBot>[]>(() => [
  { key: 'name', label: t('community.bots.colBot'), minWidth: '200px' },
  { key: 'allowedCommands', label: t('community.bots.colCommands'), minWidth: '180px' },
  { key: 'active', label: t('community.common.status'), width: '100px' },
  { key: 'updatedAt', label: t('community.common.updatedAt'), width: '155px' },
  { key: 'actions', label: t('community.common.actions'), width: '140px', align: 'right' },
])

const botDialogOpen = ref(false)
const editingBotId = ref<string | null>(null)
const botSaving = ref(false)
const revealedSecret = ref<string | null>(null)
const botForm = reactive({
  handle: '',
  name: '',
  description: '',
  callbackUrl: '',
  signingSecret: '',
  allowedCommandsCsv: 'ping, help',
  active: true,
})

function openCreateBot() {
  editingBotId.value = null
  botForm.handle = ''
  botForm.name = ''
  botForm.description = ''
  botForm.callbackUrl = ''
  botForm.signingSecret = ''
  botForm.allowedCommandsCsv = 'ping, help'
  botForm.active = true
  botDialogOpen.value = true
}

function openEditBot(bot: OpenPlatformBot) {
  editingBotId.value = bot.id
  botForm.handle = bot.handle
  botForm.name = bot.name
  botForm.description = bot.description
  botForm.callbackUrl = bot.callbackUrl ?? ''
  botForm.signingSecret = ''
  botForm.allowedCommandsCsv = bot.allowedCommands.join(', ')
  botForm.active = bot.active
  botDialogOpen.value = true
}

async function saveBot() {
  const allowedCommands = parseCsvStrings(botForm.allowedCommandsCsv)
  if (allowedCommands.length === 0) {
    toast.warning(t('community.bots.commandsRequired'))
    return
  }
  botSaving.value = true
  try {
    if (editingBotId.value) {
      await api.updateAdminBot(editingBotId.value, {
        name: botForm.name.trim() || undefined,
        description: botForm.description.trim() || undefined,
        callbackUrl: botForm.callbackUrl.trim() || undefined,
        allowedCommands,
        active: botForm.active,
      })
      toast.success(t('community.bots.updateSuccess'))
    } else {
      if (!botForm.handle.trim()) return
      const res = await api.createAdminBot({
        handle: botForm.handle.trim(),
        name: botForm.name.trim() || undefined,
        description: botForm.description.trim() || undefined,
        callbackUrl: botForm.callbackUrl.trim() || undefined,
        signingSecret: botForm.signingSecret.trim() || undefined,
        allowedCommands,
        active: botForm.active,
      })
      revealedSecret.value = res.signingSecret ?? null
      toast.success(t('community.bots.createSuccess'))
    }
    botDialogOpen.value = false
    await botsQ.refetch()
  } catch (err) {
    reportApiErrorToast(err, t('community.bots.saveFailed'))
  } finally {
    botSaving.value = false
  }
}

const deleteBotOpen = ref(false)
const deleteBotTarget = ref<OpenPlatformBot | null>(null)
const botDeleting = ref(false)

async function confirmDeleteBot() {
  if (!deleteBotTarget.value) return
  botDeleting.value = true
  try {
    await api.deleteAdminBot(deleteBotTarget.value.id)
    toast.success(t('community.bots.deleteSuccess'))
    deleteBotOpen.value = false
    deleteBotTarget.value = null
    await botsQ.refetch()
  } catch (err) {
    reportApiErrorToast(err, t('community.bots.deleteFailed'))
  } finally {
    botDeleting.value = false
  }
}

// 2. Syndication Feed Item Seeding (POST /api/v1/admin/feeds/items)
const scopeOptions = computed<DkSelectOption[]>(() => [
  { value: 'user', label: t('community.bots.scope_user') },
  { value: 'anthology', label: t('community.bots.scope_anthology') },
  { value: 'circle', label: t('community.bots.scope_circle') },
  { value: 'tag', label: t('community.bots.scope_tag') },
])

const feedForm = reactive({
  scope: 'user' as OpenPlatformFeedScope,
  scopeRef: '',
  title: '',
  summary: '',
  linkPath: '',
  authorName: '',
  videoRef: '',
})
const seedingFeed = ref(false)

async function submitFeedItem() {
  if (!feedForm.scopeRef.trim() || !feedForm.title.trim()) return
  seedingFeed.value = true
  try {
    const res = await api.seedFeedItem({
      scope: feedForm.scope,
      scopeRef: feedForm.scopeRef.trim(),
      title: feedForm.title.trim(),
      summary: feedForm.summary.trim() || undefined,
      linkPath: feedForm.linkPath.trim() || undefined,
      authorName: feedForm.authorName.trim() || undefined,
      videoRef: feedForm.videoRef.trim() || undefined,
    })
    toast.success(t('community.bots.feedSeedSuccess', { id: res.itemId }))
    feedForm.title = ''
    feedForm.summary = ''
  } catch (err) {
    reportApiErrorToast(err, t('community.bots.feedSeedFailed'))
  } finally {
    seedingFeed.value = false
  }
}
</script>

<template>
  <DkStack gap="lg">
    <!-- Bots Card -->
    <DkSection :title="t('community.bots.title')" :description="t('community.bots.desc')">
      <template #actions>
        <DkButton variant="tonal" size="sm" icon="refresh" :loading="botsQ.isFetching.value" @click="botsQ.refetch()">
          {{ t('community.common.refresh') }}
        </DkButton>
        <DkButton v-if="canManage" variant="filled" size="sm" icon="plus" @click="openCreateBot">
          {{ t('community.bots.createBtn') }}
        </DkButton>
      </template>

      <DkBanner v-if="revealedSecret" tone="warning" icon="key-round" :title="t('community.bots.secretOnceHint')">
        <DkText as="code" variant="mono">{{ revealedSecret }}</DkText>
      </DkBanner>

      <DkDataTable
        :rows="botsQ.data.value?.items ?? []"
        :columns="botColumns"
        row-key="id"
        :failed="botsQ.isError.value"
        :loading="botsQ.isFetching.value"
        :stale="botsQ.isPlaceholderData.value"
        :max-height="320"
        :empty-title="t('community.bots.emptyTitle')"
        :row-action-label="t('community.common.edit')"
        @retry="botsQ.refetch()"
        @row-click="openEditBot"
      >
        <template #cell-name="{ row }">
          <DkCellMeta :primary="row.name || row.handle" :secondary="`@${row.handle}`" mono-secondary />
        </template>
        <template #cell-allowedCommands="{ row }">
          <DkText as="code" variant="mono">{{ row.allowedCommands.map(c => `/${c}`).join(', ') }}</DkText>
        </template>
        <template #cell-active="{ row }">
          <DkBadge :tone="row.active ? 'success' : 'neutral'" size="sm">
            {{ row.active ? t('community.common.enabled') : t('community.common.disabled') }}
          </DkBadge>
        </template>
        <template #cell-updatedAt="{ row }">
          <DkText variant="caption" tone="muted" tabular>{{ formatDateTime(row.updatedAt) }}</DkText>
        </template>
        <template #cell-actions="{ row }">
          <DkStack v-if="canManage" direction="row" gap="xs" align="center" justify="end" @click.stop>
            <DkButton variant="tonal" size="sm" icon="sliders" @click="openEditBot(row)">
              {{ t('community.common.edit') }}
            </DkButton>
            <DkIconButton icon="trash" :label="t('community.common.delete')" @click="() => { deleteBotTarget = row; deleteBotOpen = true }" />
          </DkStack>
        </template>
      </DkDataTable>
    </DkSection>

    <!-- Syndication Feed Seed Card -->
    <DkSection
      v-if="canManage"
      :title="t('community.bots.feedSeedTitle')"
      :description="t('community.bots.feedSeedDesc')"
    >
      <DkStack gap="md">
        <DkGrid min-item-width="170px" gap="md">
          <DkSelect v-model="feedForm.scope" :label="t('community.bots.feedScopeLabel')" :options="scopeOptions" />
          <DkField v-model="feedForm.scopeRef" :label="t('community.bots.feedScopeRefLabel')" :required="true" />
          <DkField v-model="feedForm.authorName" :label="t('community.common.author')" />
        </DkGrid>
        <DkField v-model="feedForm.title" :label="t('community.common.title')" :required="true" />
        <DkField v-model="feedForm.summary" type="textarea" :rows="2" :label="t('community.common.summary')" />
        <DkGrid min-item-width="170px" gap="md">
          <DkField v-model="feedForm.linkPath" :label="t('community.broadcasts.linkPathLabel')" />
          <DkField v-model="feedForm.videoRef" :label="t('community.bots.videoRefOptional')" />
        </DkGrid>
      </DkStack>
      <template #footer>
        <DkButton
          variant="filled"
          size="sm"
          icon="upload"
          :loading="seedingFeed"
          :disabled="!feedForm.scopeRef.trim() || !feedForm.title.trim()"
          @click="submitFeedItem"
        >
          {{ t('community.bots.feedSeedBtn') }}
        </DkButton>
      </template>
    </DkSection>

    <DkDialog
      v-model:open="botDialogOpen"
      :title="editingBotId ? t('community.bots.editTitle') : t('community.bots.createBtn')"
      size="md"
    >
      <DkStack gap="md">
        <DkGrid min-item-width="170px" gap="md">
          <DkField v-model="botForm.handle" :label="t('community.bots.handleLabel')" :disabled="Boolean(editingBotId)" :required="true" />
          <DkField v-model="botForm.name" :label="t('community.bots.nameLabel')" :maxlength="100" />
        </DkGrid>
        <DkField v-model="botForm.description" :label="t('community.common.description')" :maxlength="500" />
        <DkField v-model="botForm.callbackUrl" type="url" :label="t('community.bots.callbackUrlLabel')" />
        <DkField v-if="!editingBotId" v-model="botForm.signingSecret" :label="t('community.bots.signingSecretOptional')" />
        <DkField
          v-model="botForm.allowedCommandsCsv"
          :label="t('community.bots.colCommands')"
          placeholder="ping, status, summarize"
          :required="true"
        />
        <DkSwitch v-model="botForm.active" :label="t('community.common.enabled')" />
      </DkStack>
      <template #footer>
        <DkButton variant="text" @click="botDialogOpen = false">{{ t('community.common.cancel') }}</DkButton>
        <DkButton variant="filled" icon="check" :loading="botSaving" @click="saveBot">
          {{ t('community.common.save') }}
        </DkButton>
      </template>
    </DkDialog>

    <DkConfirmDangerDialog
      v-model:open="deleteBotOpen"
      :title="t('community.bots.deleteTitle')"
      :impact-summary="deleteBotTarget ? t('community.bots.deleteImpact', { handle: deleteBotTarget.handle }) : undefined"
      :require-reason="false"
      :confirm-label="t('community.common.delete')"
      :cancel-label="t('community.common.cancel')"
      :loading="botDeleting"
      @confirm="confirmDeleteBot"
    />
  </DkStack>
</template>
