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
  DkFilterBar,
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
import { keepPreviousData, useQuery } from '@tanstack/vue-query'
import { computed, reactive, ref } from 'vue'
import type {
  OpenPlatformAdminWebhook,
  OpenPlatformBot,
  OpenPlatformFeedItem,
  OpenPlatformFeedScope,
} from '../api/communityApi.ts'
import { parseCsvStrings, useCommunityApi } from '../composables/useCommunityApi.ts'

const { t, te, formatDateTime, formatNumber } = useConsoleI18n()
const { can } = usePermission()
const toast = useToast()
const api = useCommunityApi()

const canManage = computed(() => can({ allOf: ['admin.openplatform.manage'] }))

// ---------------------------------------------------------------------------
// 1. Official Bots CRUD (with rotateSecret support)
// ---------------------------------------------------------------------------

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
  rotateSecret: false,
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
  botForm.rotateSecret = false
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
  botForm.rotateSecret = false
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
      const updated = await api.updateAdminBot(editingBotId.value, {
        name: botForm.name.trim() || undefined,
        description: botForm.description.trim() || undefined,
        callbackUrl: botForm.callbackUrl.trim() || undefined,
        allowedCommands,
        active: botForm.active,
        rotateSecret: botForm.rotateSecret || undefined,
      })
      if (updated.signingSecret) {
        revealedSecret.value = updated.signingSecret
      }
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

// ---------------------------------------------------------------------------
// 2. Outbound Webhooks Delivery Health & Circuit Breaker (GET/PATCH /api/v1/admin/webhooks)
// ---------------------------------------------------------------------------

const webhookOwnerType = ref<'all' | 'creator' | 'circle'>('all')
const webhookSearch = ref('')
const webhookPage = ref(1)
const webhookOwnerOptions = computed<DkSelectOption[]>(() => [
  { value: 'all', label: t('community.common.all') },
  { value: 'creator', label: t('community.bots.webhookOwnerCreator') },
  { value: 'circle', label: t('community.bots.webhookOwnerCircle') },
])

const webhooksQ = useQuery({
  queryKey: ['community', 'openplatform', 'webhooks', webhookOwnerType, webhookSearch, webhookPage],
  placeholderData: keepPreviousData,
  queryFn: ({ signal }) =>
    api.listAdminWebhooks(
      {
        ownerType: webhookOwnerType.value,
        q: webhookSearch.value,
        page: webhookPage.value,
        pageSize: 20,
      },
      signal,
    ),
})

const webhookColumns = computed<DkTableColumn<OpenPlatformAdminWebhook>[]>(() => [
  { key: 'name', label: t('community.bots.colWebhook'), minWidth: '220px' },
  { key: 'ownerType', label: t('community.bots.colOwnerType'), width: '110px' },
  { key: 'health', label: t('community.bots.colDeliveryHealth'), width: '180px' },
  { key: 'enabled', label: t('community.common.status'), width: '100px' },
  { key: 'actions', label: t('community.common.actions'), width: '140px', align: 'right' },
])

const togglingWebhookId = ref<string | null>(null)

async function toggleWebhookEnabled(wh: OpenPlatformAdminWebhook) {
  togglingWebhookId.value = wh.id
  try {
    await api.patchAdminWebhook(wh.id, { enabled: !wh.enabled })
    toast.success(wh.enabled ? t('community.bots.webhookDisabled') : t('community.bots.webhookEnabled'))
    await webhooksQ.refetch()
  } catch (err) {
    reportApiErrorToast(err, t('community.bots.webhookToggleFailed'))
  } finally {
    togglingWebhookId.value = null
  }
}

// ---------------------------------------------------------------------------
// 3. Syndication Feed Items Ledger & Live Preview (GET/POST/DELETE /api/v1/admin/feeds/items)
// ---------------------------------------------------------------------------

const scopeOptions = computed<DkSelectOption[]>(() => [
  { value: 'user', label: t('community.bots.scope_user') },
  { value: 'anthology', label: t('community.bots.scope_anthology') },
  { value: 'circle', label: t('community.bots.scope_circle') },
  { value: 'tag', label: t('community.bots.scope_tag') },
])

const scopeFilterOptions = computed<DkSelectOption[]>(() => [
  { value: 'all', label: t('community.common.all') },
  ...scopeOptions.value,
])

const feedFilterScope = ref<'all' | OpenPlatformFeedScope>('all')
const feedSearch = ref('')
const feedPage = ref(1)

const feedsQ = useQuery({
  queryKey: ['community', 'openplatform', 'feeds', feedFilterScope, feedSearch, feedPage],
  placeholderData: keepPreviousData,
  queryFn: ({ signal }) =>
    api.listAdminFeedItems(
      {
        scope: feedFilterScope.value,
        q: feedSearch.value,
        page: feedPage.value,
        pageSize: 20,
      },
      signal,
    ),
})

const feedColumns = computed<DkTableColumn<OpenPlatformFeedItem>[]>(() => [
  { key: 'title', label: t('community.common.title'), minWidth: '220px' },
  { key: 'scope', label: t('community.bots.feedScopeLabel'), width: '150px' },
  { key: 'publishedAt', label: t('community.common.createdAt'), width: '155px' },
  { key: 'actions', label: t('community.common.actions'), width: '190px', align: 'right' },
])

function buildFeedPreviewUrl(scope: OpenPlatformFeedScope, scopeRef: string, format: 'rss' | 'atom' | 'json'): string {
  const seg = scope === 'user' ? 'users' : scope === 'anthology' ? 'anthologies' : scope === 'circle' ? 'circles' : 'tags'
  return `/api/v1/feeds/${seg}/${encodeURIComponent(scopeRef)}/${format}`
}

const seedDialogOpen = ref(false)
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
    seedDialogOpen.value = false
    feedForm.title = ''
    feedForm.summary = ''
    await feedsQ.refetch()
  } catch (err) {
    reportApiErrorToast(err, t('community.bots.feedSeedFailed'))
  } finally {
    seedingFeed.value = false
  }
}

const deleteFeedTarget = ref<OpenPlatformFeedItem | null>(null)
const deleteFeedOpen = ref(false)
const feedDeleting = ref(false)

async function confirmDeleteFeedItem() {
  if (!deleteFeedTarget.value) return
  feedDeleting.value = true
  try {
    await api.deleteAdminFeedItem(deleteFeedTarget.value.itemId)
    toast.success(t('community.bots.feedDeleteSuccess'))
    deleteFeedOpen.value = false
    deleteFeedTarget.value = null
    await feedsQ.refetch()
  } catch (err) {
    reportApiErrorToast(err, t('community.bots.feedDeleteFailed'))
  } finally {
    feedDeleting.value = false
  }
}
</script>

<template>
  <DkStack gap="lg">
    <!-- 1. Official Bots Card -->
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
        :max-height="280"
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

    <!-- 2. Outbound Webhooks Troubleshooting -->
    <DkSection
      :title="t('community.bots.webhooksTitle')"
      :description="t('community.bots.webhooksDesc')"
    >
      <DkDataTable
        :rows="webhooksQ.data.value?.items ?? []"
        :columns="webhookColumns"
        row-key="id"
        :failed="webhooksQ.isError.value"
        :loading="webhooksQ.isFetching.value"
        :stale="webhooksQ.isPlaceholderData.value"
        :page="webhookPage"
        :max-height="280"
        :page-meta="
          webhooksQ.data.value
            ? {
              page: webhooksQ.data.value.page,
              pageSize: webhooksQ.data.value.pageSize,
              total: webhooksQ.data.value.total,
              hasMore: webhooksQ.data.value.hasMore,
            }
            : null
        "
        :empty-title="t('community.bots.emptyWebhooks')"
        @retry="webhooksQ.refetch()"
        @update:page="p => { webhookPage = p }"
      >
        <template #toolbar>
          <DkFilterBar
            v-model:search="webhookSearch"
            :search-placeholder="t('community.bots.webhookSearchPlaceholder')"
            :show-reset="Boolean(webhookSearch || webhookOwnerType !== 'all')"
            :loading="webhooksQ.isFetching.value"
            :reset-label="t('community.common.reset')"
            :refresh-label="t('community.common.refresh')"
            @reset="() => { webhookSearch = ''; webhookOwnerType = 'all'; webhookPage = 1 }"
            @refresh="webhooksQ.refetch()"
          >
            <DkSelect v-model="webhookOwnerType" :label="t('community.bots.colOwnerType')" :options="webhookOwnerOptions" @update:model-value="webhookPage = 1" />
          </DkFilterBar>
        </template>

        <template #cell-name="{ row }">
          <DkCellMeta :primary="row.name" :secondary="row.targetUrl" mono-secondary />
        </template>
        <template #cell-ownerType="{ row }">
          <DkBadge tone="info" size="sm">{{ te(null, row.ownerType) }}</DkBadge>
        </template>
        <template #cell-health="{ row }">
          <DkStack direction="row" gap="xs" align="center" wrap>
            <DkBadge tone="success" size="sm">✓ {{ formatNumber(row.succeededCount) }}</DkBadge>
            <DkBadge v-if="row.retryingCount > 0" tone="warning" size="sm">↻ {{ formatNumber(row.retryingCount) }}</DkBadge>
            <DkBadge v-if="row.failedCount > 0" tone="danger" size="sm">✕ {{ formatNumber(row.failedCount) }}</DkBadge>
          </DkStack>
        </template>
        <template #cell-enabled="{ row }">
          <DkBadge :tone="row.enabled ? 'success' : 'neutral'" size="sm">
            {{ row.enabled ? t('community.common.enabled') : t('community.common.disabled') }}
          </DkBadge>
        </template>
        <template #cell-actions="{ row }">
          <DkButton
            v-if="canManage"
            :variant="row.enabled ? 'danger' : 'tonal'"
            size="sm"
            :icon="row.enabled ? 'ban' : 'check'"
            :loading="togglingWebhookId === row.id"
            @click.stop="toggleWebhookEnabled(row)"
          >
            {{ row.enabled ? t('community.common.disabled') : t('community.common.enabled') }}
          </DkButton>
        </template>
      </DkDataTable>
    </DkSection>

    <!-- 3. Syndication Feed Items Ledger & Live Preview -->
    <DkSection
      :title="t('community.bots.feedSeedTitle')"
      :description="t('community.bots.feedSeedDesc')"
    >
      <DkDataTable
        :rows="feedsQ.data.value?.items ?? []"
        :columns="feedColumns"
        row-key="itemId"
        :failed="feedsQ.isError.value"
        :loading="feedsQ.isFetching.value"
        :stale="feedsQ.isPlaceholderData.value"
        :page="feedPage"
        :max-height="280"
        :page-meta="
          feedsQ.data.value
            ? {
              page: feedsQ.data.value.page,
              pageSize: feedsQ.data.value.pageSize,
              total: feedsQ.data.value.total,
              hasMore: feedsQ.data.value.hasMore,
            }
            : null
        "
        :empty-title="t('community.bots.emptyFeeds')"
        @retry="feedsQ.refetch()"
        @update:page="p => { feedPage = p }"
      >
        <template #toolbar>
          <DkFilterBar
            v-model:search="feedSearch"
            :search-placeholder="t('community.bots.feedSearchPlaceholder')"
            :show-reset="Boolean(feedSearch || feedFilterScope !== 'all')"
            :loading="feedsQ.isFetching.value"
            :reset-label="t('community.common.reset')"
            :refresh-label="t('community.common.refresh')"
            @reset="() => { feedSearch = ''; feedFilterScope = 'all'; feedPage = 1 }"
            @refresh="feedsQ.refetch()"
          >
            <DkSelect v-model="feedFilterScope" :label="t('community.bots.feedScopeLabel')" :options="scopeFilterOptions" @update:model-value="feedPage = 1" />
            <template #actions>
              <DkButton v-if="canManage" variant="filled" size="sm" icon="plus" @click="seedDialogOpen = true">
                {{ t('community.bots.feedSeedBtn') }}
              </DkButton>
            </template>
          </DkFilterBar>
        </template>

        <template #cell-title="{ row }">
          <DkCellMeta :primary="row.title" :secondary="row.linkPath || row.itemId" mono-secondary />
        </template>
        <template #cell-scope="{ row }">
          <DkStack direction="row" gap="xs" align="center">
            <DkBadge tone="info" size="sm">{{ t(`community.bots.scope_${row.scope}`) }}</DkBadge>
            <DkText as="code" variant="mono" tone="muted">{{ row.scopeRef }}</DkText>
          </DkStack>
        </template>
        <template #cell-publishedAt="{ row }">
          <DkText variant="caption" tone="muted" tabular>{{ formatDateTime(row.publishedAt) }}</DkText>
        </template>
        <template #cell-actions="{ row }">
          <DkStack direction="row" gap="xs" align="center" justify="end" @click.stop>
            <DkButton
              variant="text"
              size="sm"
              icon="external-link"
              :href="buildFeedPreviewUrl(row.scope, row.scopeRef, 'rss')"
              target="_blank"
              rel="noopener noreferrer"
            >
              RSS
            </DkButton>
            <DkButton
              variant="text"
              size="sm"
              :href="buildFeedPreviewUrl(row.scope, row.scopeRef, 'json')"
              target="_blank"
              rel="noopener noreferrer"
            >
              JSON
            </DkButton>
            <DkIconButton
              v-if="canManage"
              icon="trash"
              :label="t('community.common.delete')"
              @click="() => { deleteFeedTarget = row; deleteFeedOpen = true }"
            />
          </DkStack>
        </template>
      </DkDataTable>
    </DkSection>

    <!-- Create / Edit Bot Dialog (with rotateSecret) -->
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
        <DkSwitch v-else v-model="botForm.rotateSecret" :label="t('community.bots.rotateSecretLabel')" />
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

    <!-- Seed Feed Item Dialog -->
    <DkDialog v-model:open="seedDialogOpen" :title="t('community.bots.feedSeedBtn')" size="md">
      <DkStack gap="md">
        <DkGrid min-item-width="170px" gap="md">
          <DkSelect v-model="feedForm.scope" :label="t('community.bots.feedScopeLabel')" :options="scopeOptions" />
          <DkField v-model="feedForm.scopeRef" :label="t('community.bots.feedScopeRefLabel')" :required="true" />
        </DkGrid>
        <DkField v-model="feedForm.title" :label="t('community.common.title')" :required="true" />
        <DkField v-model="feedForm.summary" type="textarea" :rows="2" :label="t('community.common.summary')" />
        <DkGrid min-item-width="170px" gap="md">
          <DkField v-model="feedForm.linkPath" :label="t('community.broadcasts.linkPathLabel')" />
          <DkField v-model="feedForm.authorName" :label="t('community.common.author')" />
          <DkField v-model="feedForm.videoRef" :label="t('community.bots.videoRefOptional')" />
        </DkGrid>
      </DkStack>
      <template #footer>
        <DkButton variant="text" @click="seedDialogOpen = false">{{ t('community.common.cancel') }}</DkButton>
        <DkButton
          variant="filled"
          icon="upload"
          :loading="seedingFeed"
          :disabled="!feedForm.scopeRef.trim() || !feedForm.title.trim()"
          @click="submitFeedItem"
        >
          {{ t('community.bots.feedSeedBtn') }}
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

    <DkConfirmDangerDialog
      v-model:open="deleteFeedOpen"
      :title="t('community.bots.feedDeleteTitle')"
      :impact-summary="deleteFeedTarget ? t('community.bots.feedDeleteImpact', { title: deleteFeedTarget.title }) : undefined"
      :require-reason="false"
      :confirm-label="t('community.common.delete')"
      :cancel-label="t('community.common.cancel')"
      :loading="feedDeleting"
      @confirm="confirmDeleteFeedItem"
    />
  </DkStack>
</template>
