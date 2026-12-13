<script setup lang="ts">
import { reportApiErrorToast } from '@dokidoki/platform-data'
import { useConsoleI18n } from '@dokidoki/platform-i18n'
import {
  DkBadge,
  DkButton,
  DkIconButton,
  DkConfirmDangerDialog,
  DkDataTable,
  DkDrawer,
  DkField,
  DkFilterBar,
  DkSelect,
  DkSwitch,
  useToast,
  type DkSelectOption,
  type DkTableColumn,
} from '@dokidoki/ui'
import { keepPreviousData, useQuery } from '@tanstack/vue-query'
import { computed, reactive, ref } from 'vue'
import { useSiteApi } from '../composables/useSiteApi.ts'
import type { EditorialDocType, SiteOperationsEditorialDoc } from '../types/site.ts'

const { t, formatDateTime } = useConsoleI18n()
const toast = useToast()
const api = useSiteApi()

const page = ref(1)
const pageSize = ref(20)
const searchQuery = ref('')
const filterDocType = ref('')
const filterPublished = ref('')
const filterLocale = ref('')

const docsQ = useQuery({
  queryKey: ['site', 'ops', 'docs', page, pageSize, searchQuery, filterDocType, filterPublished, filterLocale],
  placeholderData: keepPreviousData,
  queryFn: ({ signal }) =>
    api.listSiteDocs(
      {
        docType: filterDocType.value || undefined,
        published: filterPublished.value === '' ? undefined : filterPublished.value === 'true',
        locale: filterLocale.value.trim() || undefined,
        q: searchQuery.value.trim() || undefined,
        page: page.value,
        pageSize: pageSize.value,
      },
      signal,
    ),
})

const docTypeFilterOptions = computed<DkSelectOption[]>(() => [
  { label: t('site.common.all'), value: '' },
  { label: 'announcement', value: 'announcement' },
  { label: 'changelog', value: 'changelog' },
  { label: 'help_doc', value: 'help_doc' },
])

const docTypeFormOptions: readonly DkSelectOption[] = [
  { label: 'announcement', value: 'announcement' },
  { label: 'changelog', value: 'changelog' },
  { label: 'help_doc', value: 'help_doc' },
]

const publishedFilterOptions = computed<DkSelectOption[]>(() => [
  { label: t('site.common.all'), value: '' },
  { label: t('site.ops.docs.published'), value: 'true' },
  { label: t('site.ops.docs.draft'), value: 'false' },
])

const columns = computed<DkTableColumn<SiteOperationsEditorialDoc>[]>(() => [
  { key: 'title', label: t('site.ops.docs.colTitle'), minWidth: '200px' },
  { key: 'docType', label: t('site.ops.docs.colType'), width: '130px' },
  { key: 'locale', label: t('site.ops.docs.colLocale'), width: '90px' },
  { key: 'published', label: t('site.ops.docs.colState'), width: '120px' },
  { key: 'updatedAt', label: t('site.ops.docs.colUpdatedAt'), width: '160px' },
  { key: 'actions', label: t('site.common.actions'), width: '145px', align: 'right' },
])

const drawerOpen = ref(false)
const editingId = ref<string | null>(null)
const saving = ref(false)
const form = reactive({
  docType: 'announcement' as EditorialDocType,
  slug: '',
  category: '',
  versionTag: '',
  title: '',
  summary: '',
  bodyMarkdown: '',
  pinned: false,
  published: false,
  locale: 'zh-Hans',
})

function openCreate() {
  editingId.value = null
  form.docType = 'announcement'
  form.slug = ''
  form.category = ''
  form.versionTag = ''
  form.title = ''
  form.summary = ''
  form.bodyMarkdown = ''
  form.pinned = false
  form.published = false
  form.locale = 'zh-Hans'
  drawerOpen.value = true
}

function openEdit(doc: SiteOperationsEditorialDoc) {
  editingId.value = doc.id
  form.docType = doc.docType
  form.slug = doc.slug ?? ''
  form.category = doc.category ?? ''
  form.versionTag = doc.versionTag ?? ''
  form.title = doc.title
  form.summary = doc.summary ?? ''
  form.bodyMarkdown = doc.bodyMarkdown
  form.pinned = doc.pinned
  form.published = doc.published
  form.locale = doc.locale || 'zh-Hans'
  drawerOpen.value = true
}

async function saveDoc() {
  if (!form.title.trim() || !form.bodyMarkdown.trim()) return
  saving.value = true
  const payload = {
    docType: form.docType,
    slug: form.slug.trim() || undefined,
    category: form.category.trim() || undefined,
    versionTag: form.versionTag.trim() || undefined,
    title: form.title.trim(),
    summary: form.summary.trim() || undefined,
    bodyMarkdown: form.bodyMarkdown,
    pinned: form.pinned,
    published: form.published,
    locale: form.locale.trim() || 'zh-Hans',
  }
  try {
    if (editingId.value) {
      await api.updateSiteDoc(editingId.value, payload)
      toast.success(t('site.ops.docs.updateSuccess'))
    } else {
      await api.createSiteDoc(payload)
      toast.success(t('site.ops.docs.createSuccess'))
    }
    drawerOpen.value = false
    await docsQ.refetch()
  } catch (err) {
    reportApiErrorToast(err, t('site.ops.docs.saveFailed'))
  } finally {
    saving.value = false
  }
}

const deleteOpen = ref(false)
const deleteTarget = ref<SiteOperationsEditorialDoc | null>(null)
const deleting = ref(false)

function openDelete(doc: SiteOperationsEditorialDoc) {
  deleteTarget.value = doc
  deleteOpen.value = true
}

async function confirmDelete() {
  if (!deleteTarget.value) return
  deleting.value = true
  try {
    await api.deleteSiteDoc(deleteTarget.value.id)
    toast.success(t('site.ops.docs.deleteSuccess'))
    deleteOpen.value = false
    deleteTarget.value = null
    await docsQ.refetch()
  } catch (err) {
    reportApiErrorToast(err, t('site.ops.docs.deleteFailed'))
  } finally {
    deleting.value = false
  }
}
</script>

<template>
  <div class="dk-tab-pane">
    <DkDataTable
      :rows="[...(docsQ.data.value?.items ?? [])]"
      :columns="columns"
      row-key="id"
      :loading="docsQ.isFetching.value"
      :stale="docsQ.isPlaceholderData.value"
      :failed="docsQ.isError.value"
      @retry="docsQ.refetch()"
      :page="page"
      :page-size="pageSize"
      :page-meta="
        docsQ.data.value
          ? {
            page: docsQ.data.value.page,
            pageSize: docsQ.data.value.pageSize,
            total: docsQ.data.value.total,
            hasMore: docsQ.data.value.hasMore,
          }
          : null
      "
      :empty-title="t('site.ops.docs.empty')"
      @update:page="p => { page = p }"
      @update:page-size="s => { pageSize = s; page = 1 }"
      :row-action-label="t('site.common.edit')"
      @row-click="openEdit"
    >
      <template #toolbar>
        <DkFilterBar
          v-model:search="searchQuery"
          :search-placeholder="t('site.ops.docs.searchPlaceholder')"
          :show-reset="Boolean(searchQuery || filterDocType || filterPublished || filterLocale)"
          :loading="docsQ.isFetching.value"
          :reset-label="t('site.common.reset')"
          :refresh-label="t('site.common.refresh')"
          @reset="() => { searchQuery = ''; filterDocType = ''; filterPublished = ''; filterLocale = ''; page = 1 }"
          @refresh="docsQ.refetch()"
        >
          <DkSelect v-model="filterDocType" :label="t('site.ops.docs.colType')" :options="docTypeFilterOptions" />
          <DkSelect v-model="filterPublished" :label="t('site.ops.docs.colState')" :options="publishedFilterOptions" />
          <DkField v-model="filterLocale" :label="t('site.ops.docs.colLocale')" placeholder="zh-Hans" />
          <template #actions>
            <DkButton variant="filled" size="sm" icon="plus" @click="openCreate">
              {{ t('site.ops.docs.createButton') }}
            </DkButton>
          </template>
        </DkFilterBar>
      </template>
      <template #cell-docType="{ row }">
        <DkBadge tone="primary" size="sm">{{ row.docType }}</DkBadge>
      </template>
      <template #cell-published="{ row }">
        <div class="dk-inline">
          <DkBadge :tone="row.published ? 'success' : 'neutral'" size="sm">
            {{ row.published ? t('site.ops.docs.published') : t('site.ops.docs.draft') }}
          </DkBadge>
          <DkBadge v-if="row.pinned" tone="warning" size="sm">pin</DkBadge>
        </div>
      </template>
      <template #cell-updatedAt="{ row }">
        <span class="dk-tabular">{{ formatDateTime(row.updatedAt) }}</span>
      </template>
      <template #cell-actions="{ row }">
        <div class="dk-row-actions" @click.stop>
          <DkButton variant="tonal" size="sm" icon="sliders" @click="openEdit(row)">
            {{ t('site.common.edit') }}
          </DkButton>
          <DkIconButton icon="trash" :label="t('site.common.delete')" @click="openDelete(row)" />
        </div>
      </template>
    </DkDataTable>

    <DkDrawer
      v-model:open="drawerOpen"
      :title="editingId ? t('site.ops.docs.editTitle') : t('site.ops.docs.createButton')"
      width="xl"
    >
      <div class="dk-form-stack">
        <div class="dk-form-row">
          <DkSelect v-model="form.docType" :label="t('site.ops.docs.colType')" :options="docTypeFormOptions" />
          <DkField v-model="form.locale" :label="t('site.ops.docs.colLocale')" />
          <DkField v-model="form.slug" :label="t('site.ops.docs.fieldSlug')" placeholder="getting-started" />
        </div>
        <div class="dk-form-row">
          <DkField v-model="form.category" :label="t('site.ops.docs.fieldCategory')" />
          <DkField v-model="form.versionTag" :label="t('site.ops.docs.fieldVersionTag')" placeholder="v2.4.0" />
        </div>
        <DkField v-model="form.title" :label="t('site.ops.docs.colTitle')" :required="true" />
        <DkField v-model="form.summary" :label="t('site.ops.docs.fieldSummary')" />
        <DkField
          v-model="form.bodyMarkdown"
          type="textarea"
          :rows="12"
          :label="t('site.ops.docs.fieldBodyMarkdown')"
          :required="true"
        />
        <div class="dk-form-row">
          <DkSwitch v-model="form.published" :label="t('site.ops.docs.published')" />
          <DkSwitch v-model="form.pinned" :label="t('site.ops.docs.fieldPinned')" />
        </div>
      </div>

      <template #footer>
        <DkButton variant="text" @click="drawerOpen = false">{{ t('site.common.cancel') }}</DkButton>
        <DkButton
          variant="filled"
          icon="check"
          :loading="saving"
          :disabled="!form.title.trim() || !form.bodyMarkdown.trim()"
          @click="saveDoc"
        >
          {{ t('site.common.save') }}
        </DkButton>
      </template>
    </DkDrawer>

    <DkConfirmDangerDialog
      v-model:open="deleteOpen"
      :title="t('site.ops.docs.deleteTitle')"
      :impact-summary="
        deleteTarget ? t('site.ops.docs.deleteImpact', { title: deleteTarget.title }) : undefined
      "
      :require-reason="false"
      :confirm-label="t('site.common.delete')"
      :cancel-label="t('site.common.cancel')"
      :loading="deleting"
      @confirm="confirmDelete"
    />
  </div>
</template>

<style scoped>
.dk-tab-pane {
  display: flex;
  flex-direction: column;
  gap: 14px;
}

.dk-inline {
  display: inline-flex;
  align-items: center;
  gap: 6px;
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
  align-items: center;
}
</style>
