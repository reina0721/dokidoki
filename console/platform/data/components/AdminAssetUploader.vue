<script setup lang="ts">
import type { components } from '~/sdk'
import { useConsoleI18n } from '~/platform/i18n'
import { DkButton, DkField, DkMediaThumb, DkMeter, DkStack, DkText, useToast } from '~/ui'
import { ref } from 'vue'
import { reportApiErrorToast, useApiClient } from '../composables/useApiClient.ts'

type InitMultipartData = components['schemas']['MediaEdgeInitMultipartData']
type BatchPartGrantsData = components['schemas']['MediaEdgeBatchPartGrantsData']
type CompleteMultipartData = components['schemas']['MediaEdgeCompleteMultipartData']
export type AdminAssetUploadPurpose = components['schemas']['MediaEdgeInitMultipartRequest']['purpose']

const props = withDefaults(
  defineProps<{
    modelValue?: string
    purpose: AdminAssetUploadPurpose
    label?: string
    accept?: string
    disabled?: boolean
    allowManualKey?: boolean
  }>(),
  {
    modelValue: '',
    label: undefined,
    accept: 'image/*',
    disabled: false,
    allowManualKey: true,
  },
)

const emit = defineEmits<{
  'update:modelValue': [value: string]
  uploaded: [assetKey: string]
}>()

const { t } = useConsoleI18n()
const toast = useToast()
const client = useApiClient()

const fileInputRef = ref<HTMLInputElement | null>(null)
const uploading = ref(false)
const progressPct = ref(0)
const showManualInput = ref(false)

function openPicker() {
  if (props.disabled || uploading.value) return
  fileInputRef.value?.click()
}

async function onFileSelected(event: Event) {
  const input = event.target as HTMLInputElement | null
  const file = input?.files?.[0]
  if (input) input.value = ''
  if (!file) return

  uploading.value = true
  progressPct.value = 5
  let uploadId = ''
  try {
    const contentType = file.type || 'application/octet-stream'
    const init = await client.requestData<InitMultipartData>('/api/v1/media/multipart-uploads', {
      method: 'POST',
      body: {
        purpose: props.purpose,
        contentType,
        fileSizeBytes: file.size,
      },
    })
    uploadId = init.uploadId
    const partSize = Math.max(init.partSizeBytes || 8 * 1024 * 1024, 1024 * 1024)
    const totalParts = Math.max(1, Math.ceil(file.size / partSize))
    const partNumbers = Array.from({ length: totalParts }, (_, i) => i + 1)

    const grantsRes = await client.requestData<BatchPartGrantsData>(
      `/api/v1/media/multipart-uploads/${encodeURIComponent(uploadId)}/parts/batch`,
      {
        method: 'POST',
        body: { partNumbers },
      },
    )

    const completedParts: Array<{ partNumber: number; etag: string }> = []
    for (let i = 0; i < grantsRes.items.length; i++) {
      const grant = grantsRes.items[i]!
      const start = (grant.partNumber - 1) * partSize
      const chunk = file.slice(start, Math.min(file.size, start + partSize))
      const putRes = await fetch(grant.uploadUrl, {
        method: grant.method || 'PUT',
        headers: grant.headers ?? undefined,
        body: chunk,
        credentials: grant.uploadUrl.startsWith('/') ? 'include' : 'omit',
      })
      if (!putRes.ok) {
        throw new Error(`Upload chunk ${grant.partNumber} failed (${putRes.status})`)
      }
      let etag = putRes.headers.get('etag') ?? ''
      if (!etag) {
        try {
          const json = (await putRes.json()) as { data?: { etag?: string } }
          etag = json?.data?.etag ?? ''
        } catch {
          // Ignore non-JSON S3 empty body responses
        }
      }
      completedParts.push({ partNumber: grant.partNumber, etag })
      progressPct.value = Math.min(92, Math.round(((i + 1) / totalParts) * 85) + 5)
    }

    const done = await client.requestData<CompleteMultipartData>(
      `/api/v1/media/multipart-uploads/${encodeURIComponent(uploadId)}/complete`,
      {
        method: 'POST',
        body: { parts: completedParts },
      },
    )
    progressPct.value = 100
    emit('update:modelValue', done.assetKey)
    emit('uploaded', done.assetKey)
    toast.success(t('data.mediaUploadSuccess'))
  } catch (err) {
    if (uploadId) {
      void client
        .request(`/api/v1/media/multipart-uploads/${encodeURIComponent(uploadId)}`, { method: 'DELETE' })
        .catch(() => {})
    }
    reportApiErrorToast(err, t('data.mediaUploadFailed'))
  } finally {
    uploading.value = false
    progressPct.value = 0
  }
}

function clearValue() {
  emit('update:modelValue', '')
}
</script>

<template>
  <DkStack gap="xs" class="dk-asset-uploader">
    <DkText v-if="label" variant="caption" tone="muted">{{ label }}</DkText>
    <div class="dk-asset-uploader__row">
      <DkMediaThumb
        v-if="modelValue"
        :src="modelValue"
        :alt="label || purpose"
        :width="72"
        :height="54"
        rounded="md"
      />
      <DkStack gap="xs" class="dk-asset-uploader__controls">
        <DkStack direction="row" gap="xs" align="center" wrap>
          <DkButton
            size="sm"
            variant="tonal"
            icon="upload"
            :disabled="disabled"
            :loading="uploading"
            @click="openPicker"
          >
            {{ uploading ? t('data.mediaUploading', { pct: progressPct }) : t('data.mediaUploadBtn') }}
          </DkButton>
          <DkButton
            v-if="modelValue && !disabled"
            size="sm"
            variant="text"
            icon="x"
            @click="clearValue"
          >
            {{ t('data.mediaClear') }}
          </DkButton>
          <DkButton
            v-if="allowManualKey"
            size="sm"
            variant="text"
            @click="showManualInput = !showManualInput"
          >
            {{ t('data.mediaManualKeyToggle') }}
          </DkButton>
        </DkStack>
        <DkText v-if="modelValue && !showManualInput" as="code" variant="mono" tone="muted" truncate>
          {{ modelValue }}
        </DkText>
      </DkStack>
    </div>

    <DkMeter v-if="uploading" :value="progressPct" :max="100" :value-text="`${progressPct}%`" />

    <DkField
      v-if="showManualInput"
      :model-value="modelValue"
      :disabled="disabled || uploading"
      placeholder="assetKey / https://..."
      @update:model-value="v => emit('update:modelValue', v)"
    />

    <input
      ref="fileInputRef"
      type="file"
      :accept="accept"
      class="dk-asset-uploader__input"
      @change="onFileSelected"
    />
  </DkStack>
</template>

<style scoped>
.dk-asset-uploader__row {
  display: flex;
  align-items: center;
  gap: var(--dk-space-3);
}

.dk-asset-uploader__controls {
  flex: 1 1 auto;
  min-width: 0;
}

.dk-asset-uploader__input {
  display: none;
}
</style>
