package sqlite

func Schema() []string {
	return []string{
		`CREATE TABLE video_comments(id TEXT PRIMARY KEY DEFAULT(lower(hex(randomblob(12)))),video_id ANY,comment_index INTEGER,comment_route TEXT UNIQUE,doc_json TEXT NOT NULL CHECK(json_valid(doc_json)),vote_revision INTEGER NOT NULL DEFAULT 0) STRICT`,
		`CREATE TABLE removed_video_comments(id TEXT PRIMARY KEY DEFAULT(lower(hex(randomblob(12)))),video_id ANY,comment_index INTEGER,comment_route TEXT UNIQUE,doc_json TEXT NOT NULL CHECK(json_valid(doc_json))) STRICT`,
		`CREATE INDEX comments_list ON video_comments(video_id,comment_index)`,
		`CREATE INDEX comments_archive_floor ON removed_video_comments(video_id,comment_index)`,
		`CREATE TABLE comment_floors(video_id ANY PRIMARY KEY,floor INTEGER NOT NULL) STRICT`,
		`CREATE TABLE comment_ballots(ballot_id INTEGER PRIMARY KEY,video_id ANY,comment_id TEXT,uid INTEGER,uuid TEXT,down INTEGER NOT NULL CHECK(down IN (0,1)),invalid INTEGER,deleted INTEGER,edited_ms INTEGER) STRICT`,
		`CREATE INDEX comment_ballot_lookup ON comment_ballots(comment_id,uuid,invalid,down)`,
		`CREATE INDEX comment_ballot_active ON comment_ballots(video_id,comment_id COLLATE NOCASE,invalid,deleted,uid,down)`,
		`CREATE VIEW comment_retention AS SELECT typeof(video_id) IN ('integer','real') AS numeric_video,typeof(comment_index)='integer' AS numeric_floor,COALESCE(json_type(doc_json,'$._operatorUUID_')='text' AND json_extract(doc_json,'$._operatorUUID_')<>'',0) AS operator_present,COALESCE(json_type(doc_json,'$._operatorUid_') IN ('integer','real'),0) AS numeric_operator,(typeof(comment_route)='text' AND comment_route<>'') AS route_present,COALESCE(json_type(doc_json,'$.text')='text' AND json_extract(doc_json,'$.text')<>'',0) AS content_present FROM removed_video_comments`,
	}
}
