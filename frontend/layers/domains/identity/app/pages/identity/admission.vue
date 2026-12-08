<script setup lang="ts">
import { usePermission } from '@dokidoki/platform-auth'
import { reportApiErrorToast } from '@dokidoki/platform-data'
import { useConsoleI18n } from '@dokidoki/platform-i18n'
import {
  DkBadge,
  DkButton,
  DkElevatedCard,
  DkEmptyState,
  DkField,
  DkIcon,
  DkIconButton,
  DkSwitch,
  useToast,
  vRipple,
} from '@dokidoki/ui'
import { computed, ref, watch } from 'vue'
import type { EntranceQuizQuestionInput, RegistrationPolicyMode } from '../../api/identityApi.ts'
import {
  useIdentityApi,
  usePublicEntranceQuizQuery,
  useRegistrationPolicyQuery,
} from '../../composables/useIdentityQueries.ts'

const { t, formatDateTime } = useConsoleI18n()
const { can } = usePermission()
const toast = useToast()
const api = useIdentityApi()

const canModerate = computed(() => can({ allOf: ['admin.accounts.moderate'] }))

// --- Registration Policy ---
const policyQ = useRegistrationPolicyQuery()
const selectedMode = ref<RegistrationPolicyMode>('invite_only')
const policyUpdatedAt = ref<string | undefined>(undefined)
const policySaving = ref(false)

watch(
  () => policyQ.data.value,
  (data) => {
    if (data?.mode) {
      selectedMode.value = data.mode
      policyUpdatedAt.value = data.updatedAt
    }
  },
  { immediate: true },
)

const modeOptions = computed<
  readonly { mode: RegistrationPolicyMode; icon: string; title: string; desc: string }[]
>(() => [
  {
    mode: 'open',
    icon: 'globe',
    title: t('identity.admission.modeOpen'),
    desc: t('identity.admission.modeOpenDesc'),
  },
  {
    mode: 'invite_only',
    icon: 'ticket',
    title: t('identity.admission.modeInviteOnly'),
    desc: t('identity.admission.modeInviteOnlyDesc'),
  },
  {
    mode: 'quiz_pass',
    icon: 'list-checks',
    title: t('identity.admission.modeQuizPass'),
    desc: t('identity.admission.modeQuizPassDesc'),
  },
])

async function saveRegistrationPolicy() {
  policySaving.value = true
  try {
    const updated = await api.updateRegistrationPolicy(selectedMode.value)
    selectedMode.value = updated.mode
    policyUpdatedAt.value = updated.updatedAt
    toast.success(t('identity.admission.policySaved'))
    void policyQ.refetch()
  } catch (err) {
    reportApiErrorToast(err, t('identity.admission.policySaveFailed'))
  } finally {
    policySaving.value = false
  }
}

// --- Entrance Quiz Bank Editor ---
const quizQ = usePublicEntranceQuizQuery()
const questions = ref<EntranceQuizQuestionInput[]>([])
const hydratedFromPublic = ref(false)
const quizSaving = ref(false)

watch(
  () => quizQ.data.value,
  (data) => {
    if (!data || questions.value.length > 0) return
    if (data.questions.length > 0) {
      questions.value = data.questions.map(q => ({
        questionId: q.questionId,
        prompt: q.prompt,
        options: q.options.length >= 2 ? [...q.options] : ['', ''],
        correctIndex: 0,
        active: true,
      }))
      hydratedFromPublic.value = true
    }
  },
  { immediate: true },
)

function addQuestion() {
  const nextNum = questions.value.length + 1
  questions.value.push({
    questionId: `q_${nextNum}_${Date.now().toString(36).slice(-4)}`,
    prompt: '',
    options: ['', ''],
    correctIndex: 0,
    active: true,
  })
}

function removeQuestion(index: number) {
  questions.value.splice(index, 1)
}

function moveQuestion(index: number, delta: -1 | 1) {
  const target = index + delta
  if (target < 0 || target >= questions.value.length) return
  const [moved] = questions.value.splice(index, 1)
  if (moved) {
    questions.value.splice(target, 0, moved)
  }
}

function addOption(qIndex: number) {
  const q = questions.value[qIndex]
  if (!q || q.options.length >= 10) return
  q.options.push('')
}

function removeOption(qIndex: number, optIndex: number) {
  const q = questions.value[qIndex]
  if (!q || q.options.length <= 2) return
  q.options.splice(optIndex, 1)
  if (q.correctIndex >= q.options.length) {
    q.correctIndex = q.options.length - 1
  } else if (optIndex < q.correctIndex) {
    q.correctIndex -= 1
  }
}

function setOptionText(qIndex: number, optIndex: number, value: string) {
  const q = questions.value[qIndex]
  if (!q) return
  q.options[optIndex] = value
}

const quizValidationError = computed<string | null>(() => {
  if (questions.value.length === 0) return t('identity.admission.quizErrEmpty')
  if (questions.value.length > 100) return t('identity.admission.quizErrTooMany')
  const seenIds = new Set<string>()
  let activeCount = 0
  for (let i = 0; i < questions.value.length; i++) {
    const q = questions.value[i]!
    const qid = q.questionId.trim()
    if (!qid || qid.length > 64) {
      return t('identity.admission.quizErrId', { index: i + 1 })
    }
    if (seenIds.has(qid)) {
      return t('identity.admission.quizErrDuplicateId', { id: qid })
    }
    seenIds.add(qid)
    if (!q.prompt.trim()) {
      return t('identity.admission.quizErrPrompt', { index: i + 1 })
    }
    if (q.options.length < 2 || q.options.length > 10 || q.options.some(o => !o.trim())) {
      return t('identity.admission.quizErrOptions', { index: i + 1 })
    }
    if (q.correctIndex < 0 || q.correctIndex >= q.options.length) {
      return t('identity.admission.quizErrCorrectIndex', { index: i + 1 })
    }
    if (q.active) activeCount += 1
  }
  if (activeCount === 0) return t('identity.admission.quizErrNoActive')
  return null
})

async function saveEntranceQuiz() {
  if (quizValidationError.value) {
    toast.warning(quizValidationError.value)
    return
  }
  quizSaving.value = true
  try {
    const normalized = questions.value.map(q => ({
      questionId: q.questionId.trim(),
      prompt: q.prompt.trim(),
      options: q.options.map(o => o.trim()),
      correctIndex: q.correctIndex,
      active: q.active,
    }))
    const saved = await api.updateEntranceQuiz(normalized)
    questions.value = saved.questions.map(q => ({
      questionId: q.questionId,
      prompt: q.prompt,
      options: [...q.options],
      correctIndex: q.correctIndex,
      active: q.active,
    }))
    hydratedFromPublic.value = false
    toast.success(t('identity.admission.quizSaved', { count: saved.questions.length }))
  } catch (err) {
    reportApiErrorToast(err, t('identity.admission.quizSaveFailed'))
  } finally {
    quizSaving.value = false
  }
}
</script>

<template>
  <div class="dk-admission-page">
    <header class="dk-page-header">
      <div>
        <h1 class="dk-page-title">{{ t('identity.admission.title') }}</h1>
        <p class="dk-page-subtitle">{{ t('identity.admission.subtitle') }}</p>
      </div>
      <div class="dk-page-actions">
        <DkButton
          variant="tonal"
          size="sm"
          icon="refresh"
          :loading="policyQ.isFetching.value || quizQ.isFetching.value"
          @click="() => { void policyQ.refetch(); void quizQ.refetch() }"
        >
          {{ t('identity.common.refresh') }}
        </DkButton>
      </div>
    </header>

    <!-- Registration Policy Card -->
    <DkElevatedCard padding="lg">
      <div class="dk-card-head">
        <div class="dk-card-head__title">
          <DkIcon name="key-round" :size="18" />
          <h2>{{ t('identity.admission.policyCardTitle') }}</h2>
        </div>
        <span v-if="policyUpdatedAt" class="dk-muted-copy">
          {{ t('identity.users.colUpdated') }}: {{ formatDateTime(policyUpdatedAt) }}
        </span>
      </div>

      <div class="dk-mode-grid">
        <button
          v-for="opt in modeOptions"
          :key="opt.mode"
          v-ripple
          type="button"
          class="dk-mode-tile"
          :class="{ 'dk-mode-tile--selected': selectedMode === opt.mode }"
          :disabled="!canModerate"
          @click="selectedMode = opt.mode"
        >
          <div class="dk-mode-tile__top">
            <DkIcon :name="opt.icon" :size="18" />
            <span class="dk-mode-tile__name">{{ opt.title }}</span>
            <DkBadge v-if="selectedMode === opt.mode" tone="primary" size="sm">
              {{ t('identity.admission.activeMode') }}
            </DkBadge>
          </div>
          <p class="dk-mode-tile__desc">{{ opt.desc }}</p>
        </button>
      </div>

      <div v-if="canModerate" class="dk-card-footer">
        <DkButton
          variant="filled"
          icon="check"
          :loading="policySaving"
          @click="saveRegistrationPolicy"
        >
          {{ t('identity.admission.savePolicy') }}
        </DkButton>
      </div>
    </DkElevatedCard>

    <!-- Entrance Quiz Bank Editor -->
    <DkElevatedCard padding="lg">
      <div class="dk-card-head">
        <div class="dk-card-head__title">
          <DkIcon name="list-checks" :size="18" />
          <h2>{{ t('identity.admission.quizCardTitle') }}</h2>
          <DkBadge tone="primary" size="sm">{{ questions.length }}</DkBadge>
        </div>
        <div class="dk-page-actions">
          <DkButton
            v-if="canModerate"
            variant="tonal"
            size="sm"
            icon="plus"
            :disabled="questions.length >= 100"
            @click="addQuestion"
          >
            {{ t('identity.admission.addQuestion') }}
          </DkButton>
          <DkButton
            v-if="canModerate"
            variant="filled"
            size="sm"
            icon="check"
            :loading="quizSaving"
            :disabled="Boolean(quizValidationError)"
            @click="saveEntranceQuiz"
          >
            {{ t('identity.admission.saveQuiz') }}
          </DkButton>
        </div>
      </div>

      <div v-if="hydratedFromPublic" class="dk-info-callout">
        <DkIcon name="info" :size="16" />
        <span>{{ t('identity.admission.publicHydrationNotice') }}</span>
      </div>

      <div v-if="quizValidationError && questions.length > 0" class="dk-warn-callout">
        <DkIcon name="alert-triangle" :size="16" />
        <span>{{ quizValidationError }}</span>
      </div>

      <DkEmptyState
        v-if="questions.length === 0"
        icon="list-checks"
        :title="t('identity.admission.quizEmptyTitle')"
        :description="t('identity.admission.quizEmptyDesc')"
        :action-label="canModerate ? t('identity.admission.addQuestion') : undefined"
        @action="addQuestion"
      />

      <div v-else class="dk-quiz-list">
        <DkElevatedCard
          v-for="(q, qIdx) in questions"
          :key="qIdx"
          padding="md"
          tone="low"
        >
          <div class="dk-quiz-item-head">
            <div class="dk-quiz-item-title">
              <DkBadge tone="primary" size="sm">#{{ qIdx + 1 }}</DkBadge>
              <DkSwitch
                v-model="q.active"
                :label="q.active ? t('identity.admission.questionActive') : t('identity.admission.questionInactive')"
                :disabled="!canModerate"
              />
            </div>
            <div v-if="canModerate" class="dk-quiz-item-actions">
              <DkIconButton
                icon="chevron-left"
                :label="t('identity.admission.moveUp')"
                :disabled="qIdx === 0"
                @click="moveQuestion(qIdx, -1)"
              />
              <DkIconButton
                icon="chevron-right"
                :label="t('identity.admission.moveDown')"
                :disabled="qIdx === questions.length - 1"
                @click="moveQuestion(qIdx, 1)"
              />
              <DkIconButton
                icon="trash"
                :label="t('identity.common.delete')"
                @click="removeQuestion(qIdx)"
              />
            </div>
          </div>

          <div class="dk-quiz-fields">
            <DkField
              v-model="q.questionId"
              :label="t('identity.admission.questionId')"
              :maxlength="64"
              :disabled="!canModerate"
            />
            <DkField
              v-model="q.prompt"
              type="textarea"
              :rows="2"
              :label="t('identity.admission.questionPrompt')"
              :maxlength="500"
              :disabled="!canModerate"
            />
          </div>

          <div class="dk-options-section">
            <div class="dk-options-head">
              <span class="dk-options-label">{{ t('identity.admission.optionsTitle') }}</span>
              <DkButton
                v-if="canModerate && q.options.length < 10"
                variant="text"
                size="sm"
                icon="plus"
                @click="addOption(qIdx)"
              >
                {{ t('identity.admission.addOption') }}
              </DkButton>
            </div>

            <div class="dk-options-list">
              <div
                v-for="(opt, optIdx) in q.options"
                :key="optIdx"
                class="dk-option-row"
                :class="{ 'dk-option-row--correct': q.correctIndex === optIdx }"
              >
                <button
                  type="button"
                  class="dk-correct-pill"
                  :class="{ 'dk-correct-pill--active': q.correctIndex === optIdx }"
                  :disabled="!canModerate"
                  @click="q.correctIndex = optIdx"
                >
                  <DkIcon :name="q.correctIndex === optIdx ? 'check-circle' : 'circle-dot'" :size="15" />
                  <span>{{ q.correctIndex === optIdx ? t('identity.admission.correctAnswer') : `#${optIdx + 1}` }}</span>
                </button>
                <DkField
                  :model-value="opt"
                  :placeholder="t('identity.admission.optionPlaceholder', { index: optIdx + 1 })"
                  :maxlength="300"
                  :disabled="!canModerate"
                  @update:model-value="v => setOptionText(qIdx, optIdx, v)"
                />
                <DkIconButton
                  v-if="canModerate && q.options.length > 2"
                  icon="x"
                  :label="t('identity.common.delete')"
                  @click="removeOption(qIdx, optIdx)"
                />
              </div>
            </div>
          </div>
        </DkElevatedCard>
      </div>
    </DkElevatedCard>
  </div>
</template>

<style scoped>
.dk-admission-page {
  display: flex;
  flex-direction: column;
  gap: 18px;
}

.dk-page-header {
  display: flex;
  flex-wrap: wrap;
  align-items: flex-start;
  justify-content: space-between;
  gap: 12px;
}

.dk-page-title {
  margin: 0;
  font-size: 22px;
  font-weight: 700;
  letter-spacing: -0.02em;
}

.dk-page-subtitle {
  margin: 4px 0 0;
  font-size: 13px;
  color: var(--md-sys-color-on-surface-variant);
}

.dk-page-actions {
  display: flex;
  align-items: center;
  gap: 8px;
}

.dk-card-head {
  display: flex;
  flex-wrap: wrap;
  align-items: center;
  justify-content: space-between;
  gap: 12px;
  margin-bottom: 16px;
}

.dk-card-head__title {
  display: flex;
  align-items: center;
  gap: 9px;
}

.dk-card-head__title h2 {
  margin: 0;
  font-size: 15.5px;
  font-weight: 600;
}

.dk-muted-copy {
  font-size: 12px;
  color: var(--md-sys-color-on-surface-variant);
}

.dk-mode-grid {
  display: grid;
  grid-template-columns: repeat(3, minmax(0, 1fr));
  gap: 12px;
}

.dk-mode-tile {
  display: flex;
  flex-direction: column;
  align-items: flex-start;
  gap: 8px;
  padding: 16px;
  border: none;
  border-radius: var(--dk-radius-lg);
  background: var(--md-sys-color-surface-container-low);
  color: var(--md-sys-color-on-surface);
  text-align: left;
  font-family: inherit;
  cursor: pointer;
  transition:
    background-color 180ms var(--dk-ease-out-smooth),
    transform 180ms var(--dk-ease-out-smooth),
    box-shadow 180ms var(--dk-ease-out-smooth);
}

.dk-mode-tile:hover:not(:disabled) {
  background: var(--md-sys-color-surface-container);
  transform: translateY(-1px);
}

.dk-mode-tile--selected {
  background: color-mix(in srgb, var(--md-sys-color-primary-container) 55%, var(--md-sys-color-surface-container-low));
  box-shadow: var(--dk-shadow-card);
}

.dk-mode-tile__top {
  display: flex;
  align-items: center;
  gap: 8px;
  width: 100%;
}

.dk-mode-tile__name {
  font-size: 14px;
  font-weight: 600;
  margin-right: auto;
}

.dk-mode-tile__desc {
  margin: 0;
  font-size: 12.5px;
  line-height: 1.45;
  color: var(--md-sys-color-on-surface-variant);
}

.dk-card-footer {
  margin-top: 16px;
  display: flex;
  justify-content: flex-end;
}

.dk-info-callout,
.dk-warn-callout {
  display: flex;
  align-items: center;
  gap: 8px;
  padding: 10px 14px;
  border-radius: var(--dk-radius-md);
  font-size: 12.5px;
  margin-bottom: 14px;
}

.dk-info-callout {
  background: var(--dk-color-info-container);
  color: var(--dk-color-info);
}

.dk-warn-callout {
  background: var(--dk-color-warning-container);
  color: var(--dk-color-warning);
}

.dk-quiz-list {
  display: flex;
  flex-direction: column;
  gap: 14px;
}

.dk-quiz-item-head {
  display: flex;
  flex-wrap: wrap;
  align-items: center;
  justify-content: space-between;
  gap: 10px;
  margin-bottom: 12px;
}

.dk-quiz-item-title {
  display: flex;
  align-items: center;
  gap: 12px;
}

.dk-quiz-item-actions {
  display: flex;
  align-items: center;
  gap: 2px;
}

.dk-quiz-fields {
  display: grid;
  grid-template-columns: 220px minmax(0, 1fr);
  gap: 12px;
}

.dk-options-section {
  margin-top: 14px;
  display: flex;
  flex-direction: column;
  gap: 8px;
}

.dk-options-head {
  display: flex;
  align-items: center;
  justify-content: space-between;
}

.dk-options-label {
  font-size: 12.5px;
  font-weight: 600;
  color: var(--md-sys-color-on-surface-variant);
}

.dk-options-list {
  display: flex;
  flex-direction: column;
  gap: 8px;
}

.dk-option-row {
  display: flex;
  align-items: center;
  gap: 10px;
  padding: 6px 10px;
  border-radius: var(--dk-radius-md);
  background: var(--md-sys-color-surface-container-lowest);
}

.dk-option-row--correct {
  background: color-mix(in srgb, var(--md-sys-color-primary-container) 38%, var(--md-sys-color-surface-container-lowest));
}

.dk-correct-pill {
  display: inline-flex;
  align-items: center;
  gap: 5px;
  height: 30px;
  padding: 0 10px;
  border: none;
  border-radius: var(--dk-radius-pill);
  background: var(--md-sys-color-surface-container);
  color: var(--md-sys-color-on-surface-variant);
  font-family: inherit;
  font-size: 12px;
  font-weight: 500;
  white-space: nowrap;
  cursor: pointer;
}

.dk-correct-pill--active {
  background: var(--md-sys-color-primary-container);
  color: var(--md-sys-color-on-primary-container);
}

@media (max-width: 960px) {
  .dk-mode-grid,
  .dk-quiz-fields {
    grid-template-columns: minmax(0, 1fr);
  }
}
</style>
