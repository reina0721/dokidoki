package sender

import (
	"context"
	"net/url"
	"strconv"
	"strings"

	configport "github.com/reina0721/dokidoki/backend/contracts/infra/config"
)

const (
	defaultFCMTokenURL = "https://oauth2.googleapis.com/token"
	defaultFCMAPIBase  = "https://fcm.googleapis.com"
)

type Settings struct {
	VAPIDPublicKey  string
	VAPIDPrivateKey string
	VAPIDSubject    string

	APNsKeyID      string
	APNsTeamID     string
	APNsBundleID   string
	APNsAuthKeyPEM string
	APNsProduction bool

	FCMProjectID     string
	FCMClientEmail   string
	FCMPrivateKeyPEM string
	FCMTokenURL      string
	FCMAPIBase       string
}

func Load(ctx context.Context, s configport.Section) (Settings, error) {
	if err := ctx.Err(); err != nil {
		return Settings{}, err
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
