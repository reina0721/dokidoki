package sqlite

import (
	"context"
	"github.com/reina0721/dokidoki/backend/contracts/infra/maintenance"
)

// Catalog setup extends the independently installable block-list source. Rebuilding
// each imported document preserves array ordinals and materializes one name claim
// per tag even when that tag repeats a name in multiple languages.
func CatalogSchema() []string {
	languages := `INSERT INTO tag_languages(tag_key,ordinal,wire_id,lang) SELECT NEW.tag_key,lang.key,json_extract(lang.value,'$._id'),json_extract(lang.value,'$.lang') FROM json_each(NEW.doc_json,'$.tagNameList') lang WHERE lang.type='object';`
	names := `INSERT INTO tag_names(tag_key,language_ordinal,ordinal,wire_id,name,name_type,name_json,default_flag,original_flag) SELECT NEW.tag_key,lang.key,n.key,json_extract(n.value,'$._id'),json_extract(n.value,'$.name'),json_type(n.value,'$.name'),n.value -> '$.name',json_extract(n.value,'$.isDefault'),json_extract(n.value,'$.isOriginalTagName') FROM json_each(NEW.doc_json,'$.tagNameList') lang JOIN json_each(lang.value,'$.tagName') n WHERE lang.type='object' AND n.type='object';`
	claims := `INSERT INTO tag_name_owners(name_key,tag_key) SELECT DISTINCT coalesce(name_json,'null'),NEW.tag_key FROM tag_names WHERE tag_key=NEW.tag_key UNION SELECT 'null',NEW.tag_key WHERE NOT EXISTS(SELECT 1 FROM tag_names WHERE tag_key=NEW.tag_key);`
	clear := `DELETE FROM tag_name_owners WHERE tag_key=OLD.tag_key; DELETE FROM tag_names WHERE tag_key=OLD.tag_key; DELETE FROM tag_languages WHERE tag_key=OLD.tag_key;`
	return []string{
		`CREATE UNIQUE INDEX tags_catalog_id ON video_tags(tag_id)`, `CREATE UNIQUE INDEX tags_catalog_null_id ON video_tags((1)) WHERE tag_id IS NULL`,
		`CREATE TABLE tag_catalog_counter(singleton INTEGER PRIMARY KEY CHECK(singleton=1),value INTEGER NOT NULL) STRICT`, `INSERT INTO tag_catalog_counter VALUES(1,0)`,
		`CREATE TABLE tag_languages(tag_key INTEGER NOT NULL,ordinal INTEGER NOT NULL,wire_id ANY,lang ANY,PRIMARY KEY(tag_key,ordinal)) STRICT`,
		`CREATE TABLE tag_names(tag_key INTEGER NOT NULL,language_ordinal INTEGER NOT NULL,ordinal INTEGER NOT NULL,wire_id ANY,name ANY COLLATE BINARY,name_type TEXT,name_json TEXT,default_flag ANY,original_flag ANY,PRIMARY KEY(tag_key,language_ordinal,ordinal)) STRICT`,
		`CREATE TABLE tag_name_owners(name_key TEXT PRIMARY KEY COLLATE BINARY,tag_key INTEGER NOT NULL) STRICT`, `CREATE INDEX tag_name_owner_tag ON tag_name_owners(tag_key)`,
		"CREATE TRIGGER tags_catalog_insert AFTER INSERT ON video_tags BEGIN " + languages + names + claims + " END",
		"CREATE TRIGGER tags_catalog_update AFTER UPDATE OF doc_json,tag_key ON video_tags BEGIN " + clear + languages + names + claims + " END",
		"CREATE TRIGGER tags_catalog_delete AFTER DELETE ON video_tags BEGIN " + clear + " END",
		`UPDATE video_tags SET doc_json=doc_json`,
	}
}
func Inspection(db Database) maintenance.Inspection {
	return maintenance.Inspection{ID: "tags", Version: 1, Inspect: func(ctx context.Context) ([]maintenance.Finding, error) {
		r, err := db.Runner(ctx)
		if err != nil {
			return nil, err
		}
		var out []maintenance.Finding
		for _, v := range []struct{ id, table, col string }{{"tags.id", "video_tags", "tag_id"}, {"tags.name", "tag_name_owners", "name_key"}} {
			var n int64
			err = r.QueryRowContext(ctx, `SELECT count(*) FROM pragma_index_list(?) i WHERE i."unique"=1 AND i.partial=0 AND (SELECT group_concat(name,',' ORDER BY seqno) FROM pragma_index_info(i.name))=?`, v.table, v.col).Scan(&n)
			if err != nil {
				return nil, err
			}
			out = append(out, maintenance.Finding{ID: v.id, Class: "sqlite.unique-index", Dimension: v.col, Count: n})
		}
		return out, nil
	}}
}
