package history

type Source struct{}

func (Source) HistoryVideoSourceV1() string { return "video_history_v1" }
func Schema() []string {
	return []string{`CREATE VIEW video_history_v1 AS SELECT kvid,
 CASE WHEN invalid_feed_fields -> '$.uploaderId' IS NOT NULL THEN '' ELSE doc_json -> '$.uploaderId' END AS uploader_id_json,
 CASE WHEN invalid_feed_fields -> '$.videoId' IS NOT NULL THEN '' ELSE doc_json -> '$.videoId' END AS video_id_json,
 CASE WHEN invalid_feed_fields -> '$.title' IS NOT NULL THEN '' ELSE doc_json -> '$.title' END AS title_json,
 CASE WHEN invalid_feed_fields -> '$.image' IS NOT NULL THEN '' ELSE doc_json -> '$.image' END AS image_json,
 CASE WHEN invalid_feed_fields -> '$.uploadDate' IS NOT NULL THEN '' ELSE doc_json -> '$.uploadDate' END AS uploaded_json,
 CASE WHEN invalid_feed_fields -> '$.watchedCount' IS NOT NULL THEN '' ELSE doc_json -> '$.watchedCount' END AS watched_json,
 CASE WHEN invalid_feed_fields -> '$.duration' IS NOT NULL THEN '' ELSE doc_json -> '$.duration' END AS duration_json,
 CASE WHEN invalid_feed_fields -> '$.description' IS NOT NULL THEN '' ELSE doc_json -> '$.description' END AS description_json FROM videos`}
}
