// Package mailcopy renders localized multi-language HTML and plain-text email
// digests for offline unread notifications across en, zh-Hans, zh-Hant, ja, and ko.
package mailcopy

import (
	"bytes"
	"fmt"
	"html/template"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/reina0721/dokidoki/backend/contracts/expression"
	"github.com/reina0721/dokidoki/backend/extensions/domains/community/notifications/api"
)

// RenderedDigest aliases api.RenderedDigest for email digest rendering.
type RenderedDigest = api.RenderedDigest

// Renderer implements the digest email rendering port injected into the engine from extension.go.
type Renderer struct{}

// RenderDigest renders a localized HTML and plain-text digest email.
func (Renderer) RenderDigest(locale, timezone string, items []api.Notification) RenderedDigest {
	return RenderDigest(locale, timezone, items)
}

type digestCopy struct {
	SubjectFmt   string
	Heading      string
	IntroFmt     string
	TimezoneFmt  string
	EmptyNote    string
	ActorMoreFmt string
	Footer       string
	CatReply     string
	CatMention   string
	CatInteract  string
	CatFollow    string
	CatSubscribe string
	CatSystem    string
}

// ResolveLocale maps an ordered list of preferred BCP-47 tags to one of the
// five supported digest locales (en, zh-Hans, zh-Hant, ja, ko), defaulting to en.
func ResolveLocale(preferred ...string) string {
	for _, raw := range preferred {
		norm := expression.NormalizeLocale(raw)
		switch norm {
		case "en", "zh-Hans", "zh-Hant", "ja", "ko":
			return norm
		}
		if strings.HasPrefix(norm, "en-") {
			return "en"
		}
		if strings.HasPrefix(norm, "zh-Hans") || norm == "zh" {
			return "zh-Hans"
		}
		if strings.HasPrefix(norm, "zh-Hant") {
			return "zh-Hant"
		}
		if strings.HasPrefix(norm, "ja-") {
			return "ja"
		}
		if strings.HasPrefix(norm, "ko-") {
			return "ko"
		}
	}
	return "en"
}

func copyForLocale(locale string) digestCopy {
	switch locale {
	case "zh-Hans":
		return digestCopy{
			SubjectFmt:   "DokiDoki 未读通知摘要（%d 条新消息）",
			Heading:      "你在 DokiDoki 有新的未读通知",
			IntroFmt:     "以下是你离线期间收到的 %d 条未读通知摘要：",
			TimezoneFmt:  "本地时区：%s",
			EmptyNote:    "当前暂无新的未读通知。",
			ActorMoreFmt: "（共 %d 位用户互动）",
			Footer:       "你可以随时在 DokiDoki 通知设置中调整推送频道、摘要频率与免打扰时段。",
			CatReply:     "回复",
			CatMention:   "提及",
			CatInteract:  "互动",
			CatFollow:    "关注",
			CatSubscribe: "订阅更新",
			CatSystem:    "系统通知",
		}
	case "zh-Hant":
		return digestCopy{
			SubjectFmt:   "DokiDoki 未讀通知摘要（%d 則新訊息）",
			Heading:      "你在 DokiDoki 有新的未讀通知",
			IntroFmt:     "以下是你離線期間收到的 %d 則未讀通知摘要：",
			TimezoneFmt:  "本地時區：%s",
			EmptyNote:    "目前暫無新的未讀通知。",
			ActorMoreFmt: "（共 %d 位用戶互動）",
			Footer:       "你可以隨時在 DokiDoki 通知設定中調整推播頻道、摘要頻率與勿擾時段。",
			CatReply:     "回覆",
			CatMention:   "提及",
			CatInteract:  "互動",
			CatFollow:    "關注",
			CatSubscribe: "訂閱更新",
			CatSystem:    "系統通知",
		}
	case "ja":
		return digestCopy{
			SubjectFmt:   "DokiDoki 未読通知ダイジェスト（新着 %d 件）",
			Heading:      "DokiDoki に新しい未読通知があります",
			IntroFmt:     "オフライン中に届いた %d 件の未読通知をお届けします。",
			TimezoneFmt:  "ローカルタイムゾーン: %s",
			EmptyNote:    "現在、新しい未読通知はありません。",
			ActorMoreFmt: "（合計 %d 人のリアクション）",
			Footer:       "通知チャンネル、ダイジェスト頻度、おやすみモードは DokiDoki の通知設定からいつでも変更できます。",
			CatReply:     "返信",
			CatMention:   "メンション",
			CatInteract:  "リアクション",
			CatFollow:    "フォロー",
			CatSubscribe: "購読更新",
			CatSystem:    "システム通知",
		}
	case "ko":
		return digestCopy{
			SubjectFmt:   "DokiDoki 읽지 않은 알림 요약 (새 알림 %d건)",
			Heading:      "DokiDoki에 읽지 않은 새 알림이 있습니다",
			IntroFmt:     "오프라인 동안 도착한 %d건의 읽지 않은 알림 요약입니다.",
			TimezoneFmt:  "현지 시간대: %s",
			EmptyNote:    "현재 새로운 읽지 않은 알림이 없습니다.",
			ActorMoreFmt: " (총 %d명 참여)",
			Footer:       "DokiDoki 알림 설정에서 채널별 수신 여부, 요약 주기 및 방해 금지 시간을 언제든 변경할 수 있습니다.",
			CatReply:     "답글",
			CatMention:   "멘션",
			CatInteract:  "반응",
			CatFollow:    "팔로우",
			CatSubscribe: "구독 업데이트",
			CatSystem:    "시스템 알림",
		}
	default:
		return digestCopy{
			SubjectFmt:   "DokiDoki Unread Notification Digest (%d new)",
			Heading:      "You have unread notifications on DokiDoki",
			IntroFmt:     "Here is a summary of %d unread notifications received while you were away:",
			TimezoneFmt:  "Local timezone: %s",
			EmptyNote:    "You currently have no new unread notifications.",
			ActorMoreFmt: " (%d people total)",
			Footer:       "You can adjust notification channels, digest frequency, and quiet hours anytime in your DokiDoki notification settings.",
			CatReply:     "Reply",
			CatMention:   "Mention",
			CatInteract:  "Interaction",
			CatFollow:    "Follow",
			CatSubscribe: "Subscription",
			CatSystem:    "System",
		}
	}
}

func (c digestCopy) categoryLabel(cat string) string {
	switch cat {
	case api.CategoryReply:
		return c.CatReply
	case api.CategoryMention:
		return c.CatMention
	case api.CategoryInteraction:
		return c.CatInteract
	case api.CategoryFollow:
		return c.CatFollow
	case api.CategorySubscription:
		return c.CatSubscribe
	case api.CategorySystem:
		return c.CatSystem
	default:
		return cat
	}
}

const digestHTMLTemplateSource = `<!DOCTYPE html>
<html lang="{{.Lang}}">
<head><meta charset="utf-8"><title>{{.Subject}}</title></head>
<body style="font-family:sans-serif;color:#1f2328;line-height:1.5;max-width:640px;margin:0 auto;padding:24px;">
  <h2 style="margin:0 0 12px 0;">{{.Heading}}</h2>
  <p style="margin:0 0 8px 0;">{{.Intro}}</p>
  <p style="margin:0 0 16px 0;color:#656d76;font-size:13px;">{{.TimezoneLine}}</p>
  {{if .Items}}
  <ul style="list-style:none;padding:0;margin:0 0 20px 0;">
  {{range .Items}}
    <li style="border:1px solid #d0d7de;border-radius:8px;padding:12px 14px;margin-bottom:10px;">
      <div style="font-size:12px;color:#57606a;margin-bottom:4px;">[{{.CategoryLabel}}] · {{.Timestamp}}</div>
      <div style="font-weight:600;margin-bottom:4px;">{{.Title}}{{.ActorSuffix}}</div>
      {{if .Summary}}<div style="font-size:14px;color:#24292f;">{{.Summary}}</div>{{end}}
      {{if .LinkPath}}<div style="font-size:12px;color:#0969da;margin-top:6px;">{{.LinkPath}}</div>{{end}}
    </li>
  {{end}}
  </ul>
  {{else}}
  <p style="color:#656d76;">{{.EmptyNote}}</p>
  {{end}}
  <hr style="border:none;border-top:1px solid #d8dee4;margin:20px 0;">
  <p style="font-size:12px;color:#656d76;">{{.Footer}}</p>
</body>
</html>`

var digestHTMLTemplate = sync.OnceValue(func() *template.Template {
	return template.Must(template.New("notifications-digest").Parse(digestHTMLTemplateSource))
})

type htmlDigestItem struct {
	CategoryLabel string
	Timestamp     string
	Title         string
	ActorSuffix   string
	Summary       string
	LinkPath      string
}

type htmlDigestData struct {
	Lang         string
	Subject      string
	Heading      string
	Intro        string
	TimezoneLine string
	EmptyNote    string
	Footer       string
	Items        []htmlDigestItem
}

// RenderDigest formats a localized HTML and plain-text offline notification digest
// using the recipient's resolved locale and IANA timezone.
func RenderDigest(locale, timezone string, items []api.Notification) RenderedDigest {
	resolvedLocale := ResolveLocale(locale)
	loc, tzName := loadLocation(timezone)
	cp := copyForLocale(resolvedLocale)
	count := len(items)

	subject := fmt.Sprintf(cp.SubjectFmt, count)
	intro := fmt.Sprintf(cp.IntroFmt, count)
	tzLine := fmt.Sprintf(cp.TimezoneFmt, tzName)

	renderedItems := make([]htmlDigestItem, 0, len(items))
	var textBuf strings.Builder
	textBuf.WriteString(cp.Heading)
	textBuf.WriteString("\n")
	textBuf.WriteString(intro)
	textBuf.WriteString("\n")
	textBuf.WriteString(tzLine)
	textBuf.WriteString("\n\n")

	if len(items) == 0 {
		textBuf.WriteString(cp.EmptyNote)
		textBuf.WriteString("\n")
	} else {
		for idx, it := range items {
			catLabel := cp.categoryLabel(it.Category)
			ts := time.UnixMilli(it.UpdatedAt).In(loc).Format("2006-01-02 15:04 MST")
			title := strings.TrimSpace(it.Title)
			if title == "" {
				title = catLabel
			}
			actorSuffix := ""
			if it.ActorCount > 1 {
				actorSuffix = fmt.Sprintf(cp.ActorMoreFmt, it.ActorCount)
			}
			summary := strings.TrimSpace(it.Summary)
			linkPath := strings.TrimSpace(it.LinkPath)

			renderedItems = append(renderedItems, htmlDigestItem{
				CategoryLabel: catLabel,
				Timestamp:     ts,
				Title:         title,
				ActorSuffix:   actorSuffix,
				Summary:       summary,
				LinkPath:      linkPath,
			})

			textBuf.WriteString(strconv.Itoa(idx + 1))
			textBuf.WriteString(". [")
			textBuf.WriteString(catLabel)
			textBuf.WriteString("] ")
			textBuf.WriteString(title)
			textBuf.WriteString(actorSuffix)
			textBuf.WriteString(" (")
			textBuf.WriteString(ts)
			textBuf.WriteString(")\n")
			if summary != "" {
				textBuf.WriteString("   ")
				textBuf.WriteString(summary)
				textBuf.WriteString("\n")
			}
			if linkPath != "" {
				textBuf.WriteString("   ")
				textBuf.WriteString(linkPath)
				textBuf.WriteString("\n")
			}
		}
	}
	textBuf.WriteString("\n---\n")
	textBuf.WriteString(cp.Footer)
	textBuf.WriteString("\n")

	var htmlBuf bytes.Buffer
	data := htmlDigestData{
		Lang:         resolvedLocale,
		Subject:      subject,
		Heading:      cp.Heading,
		Intro:        intro,
		TimezoneLine: tzLine,
		EmptyNote:    cp.EmptyNote,
		Footer:       cp.Footer,
		Items:        renderedItems,
	}
	if err := digestHTMLTemplate().Execute(&htmlBuf, data); err != nil {
		// Fallback to escaped minimal HTML only on unexpected template error.
		htmlBuf.Reset()
		htmlBuf.WriteString("<p>")
		htmlBuf.WriteString(template.HTMLEscapeString(subject))
		htmlBuf.WriteString("</p>")
	}

	return RenderedDigest{
		Locale:  resolvedLocale,
		Subject: subject,
		Text:    textBuf.String(),
		HTML:    htmlBuf.String(),
	}
}

func loadLocation(timezone string) (*time.Location, string) {
	tz := strings.TrimSpace(timezone)
	if tz == "" {
		return time.UTC, "UTC"
	}
	loc, err := time.LoadLocation(tz)
	if err != nil {
		return time.UTC, "UTC"
	}
	return loc, tz
}
