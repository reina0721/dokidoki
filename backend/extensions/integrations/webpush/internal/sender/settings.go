package sender

import (
	"context"
	"net/url"
	"strconv"
	"strings"

	configport "github.com/reina0721/dokidoki/backend/contracts/infra/config"
	"github.com/reina0721/dokidoki/backend/contracts/infra/runtimecfg"
)

const (
	Namespace = "integrations.webpush"

	defaultFCMTokenURL = "https://oauth2.googleapis.com/token"
	defaultFCMAPIBase  = "https://fcm.googleapis.com"
)

type Settings struct {
	VAPIDPublicKey  string `json:"vapid_public_key"`
	VAPIDPrivateKey string `json:"vapid_private_key"`
	VAPIDSubject    string `json:"vapid_subject"`

	APNsKeyID      string `json:"apns_key_id"`
	APNsTeamID     string `json:"apns_team_id"`
	APNsBundleID   string `json:"apns_bundle_id"`
	APNsAuthKeyPEM string `json:"apns_auth_key_pem"`
	APNsProduction bool   `json:"apns_production"`

	FCMProjectID     string `json:"fcm_project_id"`
	FCMClientEmail   string `json:"fcm_client_email"`
	FCMPrivateKeyPEM string `json:"fcm_private_key_pem"`
	FCMTokenURL      string `json:"fcm_token_url"`
	FCMAPIBase       string `json:"fcm_api_base"`
}

func SchemaSpec() runtimecfg.SchemaSpec {
	return runtimecfg.SchemaSpec{
		Namespace: Namespace,
		Owner:     Namespace,
		Fields: []runtimecfg.FieldSpec{
			{Key: "vapid_public_key", Type: runtimecfg.TypeString, Default: "", Group: "vapid", HotReload: true, ReloadMode: runtimecfg.ReloadHot, DescriptionKey: "integrations.webpush.vapid_public_key"},
			{Key: "vapid_private_key", Type: runtimecfg.TypeString, Default: "", Sensitive: true, Group: "vapid", HotReload: true, ReloadMode: runtimecfg.ReloadHot, DescriptionKey: "integrations.webpush.vapid_private_key"},
			{Key: "vapid_subject", Type: runtimecfg.TypeString, Default: "", Group: "vapid", HotReload: true, ReloadMode: runtimecfg.ReloadHot, DescriptionKey: "integrations.webpush.vapid_subject"},
			{Key: "apns_key_id", Type: runtimecfg.TypeString, Default: "", Group: "apns", HotReload: true, ReloadMode: runtimecfg.ReloadHot, DescriptionKey: "integrations.webpush.apns_key_id"},
			{Key: "apns_team_id", Type: runtimecfg.TypeString, Default: "", Group: "apns", HotReload: true, ReloadMode: runtimecfg.ReloadHot, DescriptionKey: "integrations.webpush.apns_team_id"},
			{Key: "apns_bundle_id", Type: runtimecfg.TypeString, Default: "", Group: "apns", HotReload: true, ReloadMode: runtimecfg.ReloadHot, DescriptionKey: "integrations.webpush.apns_bundle_id"},
			{Key: "apns_auth_key_pem", Type: runtimecfg.TypeString, Default: "", Sensitive: true, Group: "apns", HotReload: true, ReloadMode: runtimecfg.ReloadHot, DescriptionKey: "integrations.webpush.apns_auth_key_pem"},
			{Key: "apns_production", Type: runtimecfg.TypeBool, Default: false, Group: "apns", HotReload: true, ReloadMode: runtimecfg.ReloadHot, DescriptionKey: "integrations.webpush.apns_production"},
			{Key: "fcm_project_id", Type: runtimecfg.TypeString, Default: "", Group: "fcm", HotReload: true, ReloadMode: runtimecfg.ReloadHot, DescriptionKey: "integrations.webpush.fcm_project_id"},
			{Key: "fcm_client_email", Type: runtimecfg.TypeString, Default: "", Group: "fcm", HotReload: true, ReloadMode: runtimecfg.ReloadHot, DescriptionKey: "integrations.webpush.fcm_client_email"},
			{Key: "fcm_private_key_pem", Type: runtimecfg.TypeString, Default: "", Sensitive: true, Group: "fcm", HotReload: true, ReloadMode: runtimecfg.ReloadHot, DescriptionKey: "integrations.webpush.fcm_private_key_pem"},
			{Key: "fcm_token_url", Type: runtimecfg.TypeString, Default: defaultFCMTokenURL, Group: "fcm", HotReload: true, ReloadMode: runtimecfg.ReloadHot, DescriptionKey: "integrations.webpush.fcm_token_url"},
			{Key: "fcm_api_base", Type: runtimecfg.TypeString, Default: defaultFCMAPIBase, Group: "fcm", HotReload: true, ReloadMode: runtimecfg.ReloadHot, DescriptionKey: "integrations.webpush.fcm_api_base"},
		},
	}
}

func normalizeSettings(s Settings) Settings {
	s.VAPIDPublicKey = strings.TrimSpace(s.VAPIDPublicKey)
	s.VAPIDPrivateKey = strings.TrimSpace(s.VAPIDPrivateKey)
	s.VAPIDSubject = strings.TrimSpace(s.VAPIDSubject)
	s.APNsKeyID = strings.TrimSpace(s.APNsKeyID)
	s.APNsTeamID = strings.TrimSpace(s.APNsTeamID)
	s.APNsBundleID = strings.TrimSpace(s.APNsBundleID)
	s.APNsAuthKeyPEM = normalizePEM(s.APNsAuthKeyPEM)
	s.FCMProjectID = strings.TrimSpace(s.FCMProjectID)
	s.FCMClientEmail = strings.TrimSpace(s.FCMClientEmail)
	s.FCMPrivateKeyPEM = normalizePEM(s.FCMPrivateKeyPEM)
	s.FCMTokenURL = strings.TrimSpace(s.FCMTokenURL)
	if s.FCMTokenURL == "" || !validHTTPURL(s.FCMTokenURL) {
		s.FCMTokenURL = defaultFCMTokenURL
	}
	s.FCMAPIBase = strings.TrimRight(strings.TrimSpace(s.FCMAPIBase), "/")
	if s.FCMAPIBase == "" || !validHTTPURL(s.FCMAPIBase) {
		s.FCMAPIBase = defaultFCMAPIBase
	}
	return s
}

func Load(ctx context.Context, s configport.Section) (Settings, error) {
	if err := ctx.Err(); err != nil {
		return Settings{}, err
	}
	if s == nil {
		return Settings{
			FCMTokenURL: defaultFCMTokenURL,
			FCMAPIBase:  defaultFCMAPIBase,
		}, nil
	}

	vapidPublic, _ := s.Lookup("PUSH_VAPID_PUBLIC_KEY")
	vapidPrivate, _ := s.Lookup("PUSH_VAPID_PRIVATE_KEY")
	vapidSubject, _ := s.Lookup("PUSH_VAPID_SUBJECT")

	apnsKeyID, _ := s.Lookup("PUSH_APNS_KEY_ID")
	apnsTeamID, _ := s.Lookup("PUSH_APNS_TEAM_ID")
	apnsBundleID, _ := s.Lookup("PUSH_APNS_BUNDLE_ID")
	apnsAuthKeyPEM, _ := s.Lookup("PUSH_APNS_AUTH_KEY_PEM")
	apnsProdRaw, _ := s.Lookup("PUSH_APNS_PRODUCTION")

	apnsProd := false
	if trimmed := strings.TrimSpace(apnsProdRaw); trimmed != "" {
		parsed, err := strconv.ParseBool(trimmed)
		if err != nil {
			return Settings{}, configport.InvalidField(s, "PUSH_APNS_PRODUCTION")
		}
		apnsProd = parsed
	}

	fcmProjectID, _ := s.Lookup("PUSH_FCM_PROJECT_ID")
	fcmClientEmail, _ := s.Lookup("PUSH_FCM_CLIENT_EMAIL")
	fcmPrivateKeyPEM, _ := s.Lookup("PUSH_FCM_PRIVATE_KEY_PEM")
	fcmTokenURL, _ := s.Lookup("PUSH_FCM_TOKEN_URL")
	fcmAPIBase, _ := s.Lookup("PUSH_FCM_API_BASE")

	fcmTokenURL = strings.TrimSpace(fcmTokenURL)
	if fcmTokenURL == "" {
		fcmTokenURL = defaultFCMTokenURL
	} else if !validHTTPURL(fcmTokenURL) {
		return Settings{}, configport.InvalidField(s, "PUSH_FCM_TOKEN_URL")
	}

	fcmAPIBase = strings.TrimRight(strings.TrimSpace(fcmAPIBase), "/")
	if fcmAPIBase == "" {
		fcmAPIBase = defaultFCMAPIBase
	} else if !validHTTPURL(fcmAPIBase) {
		return Settings{}, configport.InvalidField(s, "PUSH_FCM_API_BASE")
	}

	return Settings{
		VAPIDPublicKey:   strings.TrimSpace(vapidPublic),
		VAPIDPrivateKey:  strings.TrimSpace(vapidPrivate),
		VAPIDSubject:     strings.TrimSpace(vapidSubject),
		APNsKeyID:        strings.TrimSpace(apnsKeyID),
		APNsTeamID:       strings.TrimSpace(apnsTeamID),
		APNsBundleID:     strings.TrimSpace(apnsBundleID),
		APNsAuthKeyPEM:   normalizePEM(apnsAuthKeyPEM),
		APNsProduction:   apnsProd,
		FCMProjectID:     strings.TrimSpace(fcmProjectID),
		FCMClientEmail:   strings.TrimSpace(fcmClientEmail),
		FCMPrivateKeyPEM: normalizePEM(fcmPrivateKeyPEM),
		FCMTokenURL:      fcmTokenURL,
		FCMAPIBase:       fcmAPIBase,
	}, ctx.Err()
}

func normalizePEM(raw string) string {
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" {
		return ""
	}
	return strings.ReplaceAll(trimmed, `\n`, "\n")
}

func validHTTPURL(raw string) bool {
	if strings.ContainsAny(raw, " \\\r\n\t#") {
		return false
	}
	u, err := url.Parse(raw)
	if err != nil || u.Opaque != "" || u.User != nil || u.Fragment != "" {
		return false
	}
	return (u.Scheme == "http" || u.Scheme == "https") && u.Host != ""
}
