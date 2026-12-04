package sqlite

func (Store) VideoDetailSourceV1() string { return "profile_video_detail_v1" }
func (Store) VideoAuthorSourceV1() string { return "profile_video_author_v1" }
func VideoSchema() []string {
	return []string{
		`CREATE TABLE profile_video_incarnations(uuid TEXT PRIMARY KEY,identity TEXT NOT NULL) STRICT`,
		`CREATE TRIGGER profile_video_insert AFTER INSERT ON profiles WHEN NEW.uuid IS NOT NULL BEGIN INSERT INTO profile_video_incarnations(uuid,identity) VALUES(NEW.uuid,lower(hex(randomblob(16)))); END`,
		`CREATE TRIGGER profile_video_delete AFTER DELETE ON profiles BEGIN DELETE FROM profile_video_incarnations WHERE uuid=OLD.uuid; END`,
		`INSERT INTO profile_video_incarnations SELECT uuid,lower(hex(randomblob(16))) FROM profiles WHERE uuid IS NOT NULL`,
		`CREATE VIEW profile_video_detail_v1 AS SELECT p.uuid,p.uid,(SELECT json_group_object(key,json(p.doc_json -> fullkey)) FROM json_each(p.doc_json) WHERE key IN ('_id','UUID','uid','username','userNickname','avatar','userBannerImage','signature')) AS doc_json,
      CASE WHEN json_type(p.doc_json,'$._publicDetailRevision')='integer' AND json_extract(p.doc_json,'$._publicDetailRevision')>0 AND EXISTS(SELECT 1 FROM profile_wire_aliases a WHERE a.uuid=p.uuid AND a.path='$') THEN i.identity END AS identity,
      p.revision AS revision FROM profiles p LEFT JOIN profile_video_incarnations i ON i.uuid=p.uuid`,
		`CREATE VIEW profile_video_author_v1 AS SELECT p.uuid,p.uid,(SELECT json_group_object(key,json(p.doc_json -> fullkey)) FROM json_each(p.doc_json) WHERE key IN ('_id','UUID','uid','username','userNickname','avatar','userBannerImage','signature','_publicDetailRevision','gender','label','userBirthday','userProfileMarkdown','userLinkedAccounts','userWebsite','isUpdatedAfterReview','editOperatorUUID','editDateTime','createDateTime','__v','id')) AS doc_json FROM profiles p`,
	}
}
func (Store) VideoTagPayloadSourceV1() string { return "profile_video_tag_payload_v1" }
func VideoTagPayloadSchema() []string {
	return []string{`CREATE VIEW profile_video_tag_payload_v1 AS SELECT p.uid,
  (WITH RECURSIVE aliases AS (
    SELECT path,row_number() OVER(ORDER BY path) AS n FROM profile_wire_aliases WHERE uuid=p.uuid
  ), rendered(n,doc) AS (
    SELECT 0,p.doc_json UNION ALL SELECT a.n,
      CASE WHEN json_type(r.doc,a.path||'._id') IS NOT NULL AND coalesce(json_type(r.doc,a.path||'.id'),'null')='null'
           THEN json_set(r.doc,a.path||'.id',json(r.doc -> (a.path||'._id'))) ELSE r.doc END
    FROM rendered r JOIN aliases a ON a.n=r.n+1
  ) SELECT doc FROM rendered ORDER BY n DESC LIMIT 1) AS payload FROM profiles p`}
}
