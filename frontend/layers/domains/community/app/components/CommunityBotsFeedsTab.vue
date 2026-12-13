<script setup lang="ts">
import { usePermission } from '@dokidoki/platform-auth'
import { reportApiErrorToast } from '@dokidoki/platform-data'
import { useConsoleI18n } from '@dokidoki/platform-i18n'
import {
  DkBadge,
  DkButton,
  DkIconButton,
  DkConfirmDangerDialog,
  DkDataTable,
  DkDialog,
  DkElevatedCard,
  DkField,
  DkSelect,
  DkSwitch,
  DkTonalRow,
  useToast,
  type DkSelectOption,
  type DkTableColumn,
} from '@dokidoki/ui'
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
const scopeOptions: readonly DkSelectOption[] = [
  { value: 'user', label: 'user' },
  { value: 'anthology', label: 'anthology' },
  { value: 'circle', label: 'circle' },
  { value: 'tag', label: 'tag' },
]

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
  <div class="dk-tab-pane">
    <!-- Bots Card -->
    <DkElevatedCard padding="md">
      <div class="dk-section-header">
        <div>
          <h3 class="dk-card-heading">{{ t('community.bots.title') }}</h3>
          <p class="dk-muted-copy">{{ t('community.bots.desc') }}</p>
        </div>
        <div class="dk-inline-actions">
          <DkButton variant="tonal" size="sm" icon="refresh" :loading="botsQ.isFetching.value" @click="botsQ.refetch()">
            {{ t('community.common.refresh') }}
          </DkButton>
          <DkButton v-if="canManage" variant="filled" size="sm" icon="plus" @click="openCreateBot">
            {{ t('community.bots.createBtn') }}
          </DkButton>
        </div>
      </div>

      <DkTonalRow v-if="revealedSecret" class="dk-mb-sm">
        <span>{{ t('community.bots.secretOnceHint') }}</span>
        <code>{{ revealedSecret }}</code>
      </DkTonalRow>

      <DkDataTable
        :rows="[...(botsQ.data.value?.items ?? [])]"
        :columns="botColumns"
        row-key="id"
        :failed="botsQ.isError.value"
        @retry="botsQ.refetch()"
        :loading="botsQ.isFetching.value"
        :stale="botsQ.isPlaceholderData.value"
        :max-height="320"
        :empty-title="t('community.bots.emptyTitle')"
        :row-action-label="t('community.common.edit')"
        @row-click="openEditBot"
      >
        <template #cell-name="{ row }">
          <div class="dk-cell-stack">
            <strong>{{ row.name || row.handle }}</strong>
            <span class="dk-muted-copy">@{{ row.handle }}</span>
          </div>
        </template>
        <template #cell-allowedCommands="{ row }">
          <span>{{ row.allowedCommands.map(c => `/${c}`).join(', ') }}</span>
        </template>
        <template #cell-active="{ row }">
          <DkBadge :tone="row.active ? 'success' : 'neutral'" size="sm">
            {{ row.active ? t('community.common.enabled') : t('community.common.disabled') }}
          </DkBadge>
        </template>
        <template #cell-updatedAt="{ row }">
          <span class="dk-muted-copy dk-tabular">{{ formatDateTime(row.updatedAt) }}</span>
        </template>
        <template #cell-actions="{ row }">
          <div v-if="canManage" class="dk-row-actions" @click.stop>
            <DkButton variant="tonal" size="sm" icon="sliders" @click="openEditBot(row)">
              {{ t('community.common.edit') }}
            </DkButton>
            <DkIconButton icon="trash" :label="t('community.common.delete')" @click="() => { deleteBotTarget = row; deleteBotOpen = true }" />
          </div>
        </template>
      </DkDataTable>
    </DkElevatedCard>

    <!-- Syndication Feed Seed Card -->
    <DkElevatedCard v-if="canManage" padding="md">
      <h3 class="dk-card-heading">{{ t('community.bots.feedSeedTitle') }}</h3>
      <p class="dk-muted-copy">{{ t('community.bots.feedSeedDesc') }}</p>
      <div class="dk-form-stack">
        <div class="dk-form-row">
          <DkSelect v-model="feedForm.scope" :label="t('community.bots.feedScopeLabel')" :options="scopeOptions" />
          <DkField v-model="feedForm.scopeRef" :label="t('community.bots.feedScopeRefLabel')" :required="true" />
          <DkField v-model="feedForm.authorName" :label="t('community.common.author')" />
        </div>
        <DkField v-model="feedForm.title" :label="t('community.common.title')" :required="true" />
        <DkField v-model="feedForm.summary" type="textarea" :rows="2" :label="t('community.common.summary')" />
        <div class="dk-form-row">
          <DkField v-model="feedForm.linkPath" :label="t('community.broadcasts.linkPathLabel')" />
          <DkField v-model="feedForm.videoRef" :label="t('community.bots.videoRefOptional')" />
        </div>
        <div class="dk-actions-end">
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
        </div>
      </div>
    </DkElevatedCard>

    <DkDialog
      v-model:open="botDialogOpen"
      :title="editingBotId ? t('community.bots.editTitle') : t('community.bots.createBtn')"
      size="md"
    >
      <div class="dk-form-stack">
        <div class="dk-form-row">
          <DkField v-model="botForm.handle" :label="t('community.bots.handleLabel')" :disabled="Boolean(editingBotId)" :required="true" />
          <DkField v-model="botForm.name" :label="t('community.bots.nameLabel')" :maxlength="100" />
        </div>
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
      </div>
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
  </div>
</template>

<style scoped>
.dk-tab-pane {
  display: flex;
  flex-direction: column;
  gap: 16px;
}

.dk-section-header {
  display: flex;
  flex-wrap: wrap;
  align-items: flex-start;
  justify-content: space-between;
  gap: 10px;
  margin-bottom: 12px;
}

.dk-card-heading {
  margin: 0 0 4px;
  font-size: 15px;
  font-weight: 600;
}

.dk-muted-copy {
  margin: 0 0 8px;
  font-size: 12.5px;
  color: var(--md-sys-color-on-surface-variant);
}

.dk-inline-actions {
  display: flex;
  align-items: center;
  gap: 8px;
}

.dk-mb-sm {
  margin-bottom: 10px;
}

.dk-cell-stack {
  display: flex;
  flex-direction: column;
  min-width: 0;
  line-height: 1.3;
}

.dk-row-actions {
  display: inline-flex;
  align-items: center;
  gap: 6px;
}

.dk-form-stack {
  display: flex;
  flex-direction: column;
  gap: 12px;
}

.dk-form-row {
  display: grid;
  grid-template-columns: repeat(auto-fit, minmax(170px, 1fr));
  gap: 10px;
}

.dk-actions-end {
  display: flex;
  justify-content: flex-end;
}
</style>
