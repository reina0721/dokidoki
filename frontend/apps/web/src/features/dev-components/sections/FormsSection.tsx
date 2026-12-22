import { useAppShell } from '@dokidoki/app-shell'
import {
  Calendar,
  CountdownCodeButton,
  DatePicker,
  DateTimePicker,
  EmojiKaomojiPicker,
  Field,
  FileDropzone,
  NumberField,
  OtpInput,
  RichCommentBox,
  SectionHeader,
  Smile,
  SoftIconButton,
  TagInput,
  TextField,
  Textarea,
  TimecodePicker,
  formatTimecode,
} from '@dokidoki/design-system'
import { useState } from 'react'
import {
  CREATOR_OPTIONS,
  STRESS_CREATOR_OPTIONS,
  TAG_SUGGESTIONS,
  type PlaygroundSectionProps,
} from './shared.ts'

export function FormsSection({ globalDisabled, stressMode }: PlaygroundSectionProps) {
  const { t, locale, pushToast } = useAppShell()
  const activeCreatorOptions = stressMode ? STRESS_CREATOR_OPTIONS : CREATOR_OPTIONS

  const [handleText, setHandleText] = useState('hoshino_erika')
  const [passwordText, setPasswordText] = useState('DokiSakura2026!')
  const [invalidSlug, setInvalidSlug] = useState('admin')
  const [otpCode, setOtpCode] = useState('28')
  const [commentDraft, setCommentDraft] = useState('这段海边列车驶过花瓣雨的分镜节奏太灵动了！ ')
  const [richComment, setRichComment] = useState(
    '高能空降 02:15 ！列车冲出隧道时的 **水彩体积光** 与 ||片尾第十七封回信彩蛋|| 太戳人了 @星野绘梨香 (≧∇≦)ﾉ',
  )
  const [chapterSeconds, setChapterSeconds] = useState(83)
  const [scheduleDate, setScheduleDate] = useState('2026-12-24')
  const [scheduleDateTime, setScheduleDateTime] = useState('2026-12-31T20:00')
  const [coinCount, setCoinCount] = useState(2)
  const [tags, setTags] = useState<string[]>(['手书动画', '原创编曲', '夏日海风'])
  const [pickedFile, setPickedFile] = useState<File | null>(null)

  return (
    <section id="section-forms" data-testid="section-forms" className="dkf-pg-section">
      <SectionHeader
        icon={<Calendar size={18} />}
        title="全链路 Field 绑定、统一 InputShell 聚焦底条、时间码滚轮与多标签联想"
        watermark="FORMS & TIME"
        badge="10 项原语"
      />

      <div className="dkf-pg-grid-2">
        <div className="dkf-pg-card">
          <Field
            label="创作者主页标识（点击标题自动聚焦输入框）"
            required
            description="支持字母、数字与下划线"
            counter={`${handleText.length}/24`}
          >
            <TextField
              value={handleText}
              onValueChange={setHandleText}
              prefix="dokidoki.moe/@"
              maxLength={24}
              disabled={globalDisabled}
              clearLabel={t('common.clearInput')}
              trailingAction={
                <EmojiKaomojiPicker
                  onSelect={token => setHandleText(prev => `${prev}${token}`.slice(0, 24))}
                  trigger={
                    <SoftIconButton size="xs" label="插入表情">
                      <Smile size={14} />
                    </SoftIconButton>
                  }
                />
              }
            />
          </Field>

          <div className="dkf-pg-grid-2">
            <Field label="账号安全密码">
              <TextField
                type="password"
                value={passwordText}
                onValueChange={setPasswordText}
                disabled={globalDisabled}
                showPasswordLabel={t('common.showPassword')}
                hidePasswordLabel={t('common.hidePassword')}
                testId="playground-password-field"
              />
            </Field>

            <Field label="保留短链校验（自动传导红底条 + 内联气泡）" required error="该系统保留标识不可注册">
              <TextField
                size="md"
                showInlineErrorIcon
                value={invalidSlug}
                onValueChange={setInvalidSlug}
                suffix=".moe"
                disabled={globalDisabled}
                testId="playground-invalid-field"
              />
            </Field>
          </div>

          <div className="dkf-pg-grid-3">
            <Field label={`章节时间码（${formatTimecode(chapterSeconds)}）`}>
              <TimecodePicker
                valueSeconds={chapterSeconds}
                onValueSecondsChange={setChapterSeconds}
                disabled={globalDisabled}
                testId="playground-timecode-picker"
              />
            </Field>

            <Field label="纪念日选择（日历/滚轮）">
              <DatePicker
                locale={locale}
                value={scheduleDate}
                onValueChange={setScheduleDate}
                disabled={globalDisabled}
                testId="playground-date-picker"
              />
            </Field>

            <Field label="定时投稿排期">
              <DateTimePicker
                locale={locale}
                value={scheduleDateTime}
                onValueChange={setScheduleDateTime}
                disabled={globalDisabled}
                testId="playground-datetime-picker"
              />
            </Field>
          </div>

          <Field label="六位安全验证码（支持整串粘贴与倒计时重发）">
            <div className="dkf-otp-row">
              <OtpInput
                value={otpCode}
                onValueChange={setOtpCode}
                disabled={globalDisabled}
                testId="playground-otp"
                onValueComplete={code => pushToast(`验证码输入完成：${code}`, 'success')}
              />
              <CountdownCodeButton
                cooldownSeconds={60}
                sendLabel={t('common.sendCode')}
                resendLabel={t('common.resendCode')}
                disabled={globalDisabled}
                testId="playground-send-code-btn"
                onSendCode={async () => {
                  await new Promise<void>(r => setTimeout(r, 260))
                  pushToast('验证码已发送至绑定邮箱', 'info')
                }}
              />
            </div>
          </Field>
        </div>

        <div className="dkf-pg-card">
          <Field label="社区评论富文本微排版框（粗斜体 / 黑幕 / @提及 / 时间码空降 / 实时预览）">
            <RichCommentBox
              value={richComment}
              onValueChange={setRichComment}
              mentionOptions={activeCreatorOptions}
              disabled={globalDisabled}
              testId="playground-rich-comment"
              onTimecodeClick={secs =>
                pushToast(`已空降跳转至 ${formatTimecode(secs, false)}`, 'info')
              }
              onSubmit={text => {
                pushToast(`已发布评论（${text.length} 字）`, 'success')
              }}
            />
          </Field>

          <Field label="基础多行输入（自动长高 + 校验摇头）">
            <Textarea
              value={commentDraft}
              onValueChange={setCommentDraft}
              minRows={2}
              maxRows={5}
              maxLength={200}
              disabled={globalDisabled}
              testId="playground-textarea"
              onSubmitShortcut={() => pushToast('已通过快捷键发送评论', 'success')}
            />
          </Field>

          <div className="dkf-pg-row" style={{ justifyContent: 'space-between' }}>
            <Field label="投币 / 电池数">
              <NumberField
                value={coinCount}
                onValueChange={next => setCoinCount(next ?? 1)}
                min={1}
                max={99}
                disabled={globalDisabled}
                testId="playground-number-field"
              />
            </Field>
            <div style={{ flex: 1, minWidth: '220px' }}>
              <Field label="自由多标签编辑（Portal 浮层 + 批量粘贴 + 原位改名）">
                <TagInput
                  tags={tags}
                  onTagsChange={setTags}
                  suggestions={TAG_SUGGESTIONS}
                  editableTags
                  disabled={globalDisabled}
                  testId="playground-tag-input"
                />
              </Field>
            </div>
          </div>

          <Field label="投稿封面或举证多图拖拽区">
            <FileDropzone
              multiple
              fileName={pickedFile?.name ?? null}
              onFilesSelected={files => setPickedFile(files[0] ?? null)}
              onClear={() => setPickedFile(null)}
              hintText={t('common.dropFileHint')}
              subHintText="支持 PNG / WebP / AVIF 高清多图网格预览，零外框柔和内衬"
              rechooseLabel={t('common.rechooseFile')}
              removeLabel={t('common.removeFile')}
              disabled={globalDisabled}
              testId="playground-dropzone"
            />
          </Field>
        </div>
      </div>
    </section>
  )
}
