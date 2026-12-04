package feed

const Name = "video_feed_public_v1"

type Source struct{}

func (Source) FeedVideoSourceV1() string { return Name }

// The publishing owner stores the logical video, its current authorization state,
// and the stable order in which a legacy window would have seen it.
// An importer can supply the original upload sort class and value when JSON
// alone cannot distinguish e.g. a BSON date from its rendered string.
func Schema() []string {
	return []string{
		`CREATE TABLE videos (
 kvid INTEGER PRIMARY KEY, uploader_uuid TEXT NOT NULL COLLATE BINARY,
 pending_review INTEGER NOT NULL CHECK(pending_review IN (0,1)),
 compat_ordinal INTEGER NOT NULL UNIQUE,
 upload_sort_class INTEGER, upload_sort_value ANY,
 doc_json TEXT NOT NULL CHECK(json_valid(doc_json) AND json_type(doc_json)='object'),
 invalid_feed_fields TEXT NOT NULL DEFAULT '{}' CHECK(json_valid(invalid_feed_fields) AND json_type(invalid_feed_fields)='object'),
 CHECK((upload_sort_class IS NULL AND upload_sort_value IS NULL) OR
       (upload_sort_class IS NOT NULL AND upload_sort_value IS NOT NULL))
) STRICT`,
		`CREATE INDEX videos_feed_author_order ON videos(uploader_uuid,compat_ordinal) WHERE pending_review=0`,
		`CREATE VIEW video_feed_public_v1 AS SELECT compat_ordinal,uploader_uuid,
  CASE WHEN invalid_feed_fields -> '$._id' IS NOT NULL THEN '' ELSE doc_json -> '$._id' END AS id_json,
  CASE WHEN invalid_feed_fields -> '$.description' IS NOT NULL THEN '' ELSE doc_json -> '$.description' END AS description_json,
  CASE WHEN invalid_feed_fields -> '$.duration' IS NOT NULL THEN '' ELSE doc_json -> '$.duration' END AS duration_json,
  CASE WHEN invalid_feed_fields -> '$.editDateTime' IS NOT NULL THEN '' ELSE doc_json -> '$.editDateTime' END AS edited_json,
  CASE WHEN invalid_feed_fields -> '$.image' IS NOT NULL THEN '' ELSE doc_json -> '$.image' END AS image_json,
  CASE WHEN invalid_feed_fields -> '$.title' IS NOT NULL THEN '' ELSE doc_json -> '$.title' END AS title_json,
  CASE WHEN invalid_feed_fields -> '$.uploadDate' IS NOT NULL THEN '' ELSE doc_json -> '$.uploadDate' END AS uploaded_json,
  CASE WHEN invalid_feed_fields -> '$.uploaderId' IS NOT NULL THEN '' ELSE doc_json -> '$.uploaderId' END AS uploader_id_json,
  CASE WHEN invalid_feed_fields -> '$.videoId' IS NOT NULL THEN '' ELSE doc_json -> '$.videoId' END AS video_id_json,
  CASE WHEN invalid_feed_fields -> '$.watchedCount' IS NOT NULL THEN '' ELSE doc_json -> '$.watchedCount' END AS watched_json,
  coalesce(upload_sort_class,CASE json_type(doc_json,'$.uploadDate') WHEN 'integer' THEN 2 WHEN 'real' THEN 2 WHEN 'text' THEN 3
    WHEN 'object' THEN 4 WHEN 'array' THEN 5 WHEN 'true' THEN 8 WHEN 'false' THEN 8 ELSE 1 END) AS upload_sort_kind,
  coalesce(upload_sort_value,json_extract(doc_json,'$.uploadDate')) AS upload_order
 FROM videos WHERE pending_review=0`,
	}
}
