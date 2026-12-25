package http

import "time"

type CreatedExportData struct {
	ExportID            string `json:"exportId"`
	Status              string `json:"status"`
	ArchivePassword     string `json:"archivePassword"`
	ArchivePasswordHint string `json:"archivePasswordHint,omitempty"`
	RequestedAt         string `json:"requestedAt"`
}

type ExportListItemData struct {
	ExportID            string `json:"exportId"`
	Status              string `json:"status"`
	FileSizeBytes       int64  `json:"fileSizeBytes,omitempty"`
	ArchivePasswordHint string `json:"archivePasswordHint,omitempty"`
	RequestedAt         string `json:"requestedAt"`
	ReadyAt             string `json:"readyAt,omitempty"`
	ExpiresAt           string `json:"expiresAt,omitempty"`
	ErrorCode           string `json:"errorCode,omitempty"`
}

type DownloadGrantData struct {
	DownloadURL   string `json:"downloadUrl"`
	ExpiresAt     string `json:"expiresAt"`
	FileSizeBytes int64  `json:"fileSizeBytes"`
}

type AdminExportsData struct {
	AccountID      string               `json:"accountId"`
	UID            int64                `json:"uid"`
	CooldownActive bool                 `json:"cooldownActive"`
	CooldownEndsAt string               `json:"cooldownEndsAt,omitempty"`
	Items          []ExportListItemData `json:"items"`
}

type AdminResetCooldownData struct {
	AccountID    string `json:"accountId"`
	UID          int64  `json:"uid"`
	ClearedCount int64  `json:"clearedCount"`
}

func formatMillis(ms int64) string {
	if ms <= 0 {
		return ""
	}
	return time.UnixMilli(ms).UTC().Format(time.RFC3339)
}
