package publication

import "strings"

// New submissions use an ordered materialization of the wire arrays. SQL
// triggers in the same transaction refresh it on a direct document edit.
// Guards disallow an independent child value or deletion of a live element.
// Imported rows keep their original missing, null and differently typed shapes.
func orderedSchema() []string {
	ddl := []string{
		`CREATE TABLE video_parts(video_key INTEGER NOT NULL,ordinal INTEGER NOT NULL CHECK(ordinal>=0),snapshot TEXT NOT NULL CHECK(json_valid(snapshot)),
  part_id ANY GENERATED ALWAYS AS (json_extract(snapshot,'$.id')) VIRTUAL,
  public_alias ANY GENERATED ALWAYS AS (json_extract(snapshot,'$._id')) VIRTUAL,
  title ANY GENERATED ALWAYS AS (json_extract(snapshot,'$.videoPartTitle')) VIRTUAL,
  link ANY GENERATED ALWAYS AS (json_extract(snapshot,'$.link')) VIRTUAL,
  edited_ms ANY GENERATED ALWAYS AS (json_extract(snapshot,'$.editDateTime')) VIRTUAL,
  PRIMARY KEY(video_key,ordinal)) STRICT`,
		`CREATE TABLE video_tag_snapshot(video_key INTEGER NOT NULL,ordinal INTEGER NOT NULL CHECK(ordinal>=0),snapshot TEXT NOT NULL CHECK(json_valid(snapshot)),
  tag_id ANY GENERATED ALWAYS AS (json_extract(snapshot,'$.tagId')) VIRTUAL,
  PRIMARY KEY(video_key,ordinal)) STRICT`,
	}
	for _, array := range []struct{ table, field string }{{"video_parts", "videoPart"}, {"video_tag_snapshot", "videoTagList"}} {
		table, field := array.table, array.field
		// The generated SQL only interpolates the two fixed names above.
		element := func(key, ordinal string) string {
			return "(SELECT v.doc_json -> ('$." + field + "[' || " + ordinal + " || ']') FROM videos v JOIN video_versions m ON m.kvid=v.kvid WHERE v.kvid=" + key + " AND m.ordered=1 AND json_type(v.doc_json,'$." + field + "')='array')"
		}
		old := element("OLD.video_key", "OLD.ordinal")
		want := element("NEW.video_key", "NEW.ordinal")
		ddl = append(ddl,
			"CREATE TRIGGER "+table+"_insert_guard BEFORE INSERT ON "+table+" WHEN NEW.snapshot IS NOT "+want+" BEGIN SELECT RAISE(ABORT,'invalid video child projection'); END",
			"CREATE TRIGGER "+table+"_update_guard BEFORE UPDATE ON "+table+" BEGIN SELECT RAISE(ABORT,'immutable video child projection'); END",
			"CREATE TRIGGER "+table+"_delete_guard BEFORE DELETE ON "+table+" WHEN OLD.snapshot IS "+old+" BEGIN SELECT RAISE(ABORT,'live video child projection'); END",
		)
		sync := "DELETE FROM " + table + " WHERE video_key=NEW.kvid AND snapshot IS NOT " + element(table+".video_key", table+".ordinal") + "; " +
			"INSERT INTO " + table + "(video_key,ordinal,snapshot) SELECT v.kvid,j.key,v.doc_json -> j.fullkey FROM videos v,json_each(v.doc_json,'$." + field + "') j WHERE v.kvid=NEW.kvid AND json_type(v.doc_json,'$." + field + "')='array' ON CONFLICT(video_key,ordinal) DO NOTHING;"
		ddl = append(ddl, "CREATE TRIGGER "+table+"_start AFTER UPDATE OF ordered ON video_versions WHEN OLD.ordered=0 AND NEW.ordered=1 BEGIN "+sync+" END",
			"CREATE TRIGGER "+table+"_refresh AFTER UPDATE OF doc_json ON videos WHEN (SELECT ordered FROM video_versions WHERE kvid=NEW.kvid)=1 AND (OLD.doc_json -> '$."+field+"') IS NOT (NEW.doc_json -> '$."+field+"') BEGIN "+sync+" END",
			"CREATE TRIGGER "+table+"_remove AFTER DELETE ON videos BEGIN DELETE FROM "+table+" WHERE video_key=OLD.kvid; END",
		)
	}
	const parts = "(SELECT json_group_array(json(snapshot) ORDER BY ordinal) FROM video_parts WHERE video_key=v.kvid)"
	const tags = "(SELECT json_group_array(json(snapshot) ORDER BY ordinal) FROM video_tag_snapshot WHERE video_key=v.kvid)"
	return append(ddl, `CREATE VIEW video_publication_documents AS SELECT v.kvid,CASE
 WHEN m.ordered=0 THEN v.doc_json
 WHEN json_type(v.doc_json,'$.videoPart')='array' AND json_type(v.doc_json,'$.videoTagList')='array' THEN json_set(v.doc_json,'$.videoPart',json(`+parts+`),'$.videoTagList',json(`+tags+`))
 WHEN json_type(v.doc_json,'$.videoPart')='array' THEN json_set(v.doc_json,'$.videoPart',json(`+parts+`))
 WHEN json_type(v.doc_json,'$.videoTagList')='array' THEN json_set(v.doc_json,'$.videoTagList',json(`+tags+`))
 ELSE v.doc_json END AS document FROM videos v JOIN video_versions m USING(kvid)`)
}

// Alias paths use SQLite's JSON path notation so that direct edits can remove
// only type proofs whose original wire identifier has actually changed.
func storagePath(path string) string {
	out := "$"
	if path == "" {
		return out
	}
	for _, part := range strings.Split(path, ".") {
		if part[0] >= '0' && part[0] <= '9' {
			out += "[" + part + "]"
		} else {
			out += "." + part
		}
	}
	return out
}
