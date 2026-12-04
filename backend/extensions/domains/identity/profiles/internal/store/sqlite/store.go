package sqlite

import (
	"bytes"
	"context"
	"crypto/rand"
	"database/sql"
	"encoding/hex"
	"encoding/json"
	"errors"
	"maps"
	"regexp"
	"strings"

	"github.com/reina0721/dokidoki/backend/contracts/infra/clock"
	"github.com/reina0721/dokidoki/backend/contracts/infra/maintenance"
	"github.com/reina0721/dokidoki/backend/contracts/infra/media"
	"github.com/reina0721/dokidoki/backend/contracts/infra/transaction"
	"github.com/reina0721/dokidoki/backend/extensions/domains/identity/profiles/internal/identity"
	"github.com/reina0721/dokidoki/backend/extensions/domains/identity/profiles/internal/profile"
	"modernc.org/sqlite"
	lib "modernc.org/sqlite/lib"
)

type Runner = interface {
	ExecContext(context.Context, string, ...any) (sql.Result, error)
	QueryContext(context.Context, string, ...any) (*sql.Rows, error)
	QueryRowContext(context.Context, string, ...any) *sql.Row
}
type Database interface {
	Runner(context.Context) (Runner, error)
}
type Joined interface{ RequireJoined(context.Context) error }
type Store struct {
	DB           Database
	Transactions transaction.Transactor
	Boundary     Joined
	Clock        clock.Source
	AccountFacts profile.AccountSource
	Subjects     identity.Accounts
	Blocking     identity.Blocking
	Following    identity.Following
	References   profile.References
}

const basic = "username userNickname avatar userBannerImage signature"
const ui = "enableCookie themeType themeColor themeColorCustom wallpaper coloredSideBar dataSaverMode noSearchRecommendations noRelatedVideos noRecentSearch noViewHistory openInNewWindow currentLocale timezone unitSystemType devMode sharpAppearanceMode flatAppearanceMode"

func Schema() []string {
	return []string{
		`CREATE TABLE profiles(uuid TEXT UNIQUE COLLATE BINARY,uid INTEGER UNIQUE,username TEXT UNIQUE COLLATE BINARY,doc_json TEXT NOT NULL CHECK(json_valid(doc_json) AND json_type(doc_json)='object'),revision INTEGER NOT NULL DEFAULT 1) STRICT`,
		`CREATE UNIQUE INDEX profiles_one_null_uuid ON profiles((1)) WHERE uuid IS NULL`,
		`CREATE UNIQUE INDEX profiles_one_null_uid ON profiles((1)) WHERE uid IS NULL`,
		`CREATE UNIQUE INDEX profiles_one_null_username ON profiles((1)) WHERE username IS NULL`,
		`CREATE TABLE profile_settings(uuid TEXT UNIQUE COLLATE BINARY,uid INTEGER UNIQUE,doc_json TEXT NOT NULL CHECK(json_valid(doc_json) AND json_type(doc_json)='object')) STRICT`,
		`CREATE UNIQUE INDEX settings_one_null_uuid ON profile_settings((1)) WHERE uuid IS NULL`,
		`CREATE UNIQUE INDEX settings_one_null_uid ON profile_settings((1)) WHERE uid IS NULL`,
		`CREATE VIEW profile_rbac_identity AS SELECT uuid,username,json_extract(doc_json,'$.userNickname') AS nickname,json_extract(doc_json,'$.avatar') AS avatar FROM profiles`,
	}
}
func (Store) RoleIdentitySourceV1() string         { return "profile_rbac_identity" }
func (Store) NormalizeUsername(name string) string { return profile.NormalizeUsername(name) }
func newID() string                                { var id [12]byte; rand.Read(id[:]); return hex.EncodeToString(id[:]) }
func (s Store) Seed(ctx context.Context, uuid string, uid int64, name string, nick *string, created int64) error {
	if err := s.Boundary.RequireJoined(ctx); err != nil {
		return err
	}
	run, err := s.DB.Runner(ctx)
	if err != nil {
		return err
	}
	info := profile.Fields{"_publicDetailRevision": int64(1), "_id": newID(), "UUID": uuid, "uid": uid, "username": name, "label": []any{}, "userLinkedAccounts": []any{}, "isUpdatedAfterReview": true, "editDateTime": created, "createDateTime": created, "__v": 0}
	if nick != nil {
		info["userNickname"] = *nick
	}
	data, err := json.Marshal(info)
	if err != nil {
		return err
	}
	if _, err := run.ExecContext(ctx, "INSERT INTO profiles(uuid,uid,username,doc_json) VALUES(?,?,?,?)", uuid, uid, name, string(data)); err != nil {
		return err
	}
	if err = recordAliases(ctx, run, uuid, true, nil); err != nil {
		return err
	}
	opts := profile.Fields{"_id": newID(), "UUID": uuid, "uid": uid, "userPrivaryVisibilitiesSetting": []any{}, "userLinkedAccountsVisibilitiesSetting": []any{}, "editDateTime": created, "createDateTime": created, "__v": 0}
	data, err = json.Marshal(opts)
	if err != nil {
		return err
	}
	_, err = run.ExecContext(ctx, "INSERT INTO profile_settings(uuid,uid,doc_json) VALUES(?,?,?)", uuid, uid, string(data))
	return err
}
func decode(raw []byte) (profile.Fields, error) {
	var row profile.Fields
	d := json.NewDecoder(bytes.NewReader(raw))
	d.UseNumber()
	err := d.Decode(&row)
	return row, err
}
func pick(row profile.Fields, keys string) profile.Fields {
	out := profile.Fields{}
	for _, k := range strings.Fields(keys) {
		if v, ok := row[k]; ok {
			out[k] = v
		}
	}
	return out
}
func (s Store) read(ctx context.Context, stmt string, arg any) (profile.Fields, error) {
	run, err := s.DB.Runner(ctx)
	if err != nil {
		return nil, err
	}
	var raw []byte
	err = run.QueryRowContext(ctx, stmt, arg).Scan(&raw)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, errors.Join(profile.ErrMissing, transaction.ErrNotFound, err)
	}
	if err != nil {
		return nil, err
	}
	return decode(raw)
}
func (s Store) Settings(ctx context.Context, uuid string) (profile.Fields, error) {
	row, err := s.read(ctx, "SELECT doc_json FROM profile_settings WHERE uuid=?", uuid)
	if err != nil {
		return nil, err
	}
	return pick(row, "_id "+ui+" uid editDateTime showCssDoodle userPrivaryVisibilitiesSetting userLinkedAccountsVisibilitiesSetting userWebsitePrivacySetting"), nil
}
func (s Store) PrivateFields(ctx context.Context, uuid string, bootstrap bool) (map[string]any, error) {
	info, err := s.read(ctx, "SELECT doc_json FROM profiles WHERE uuid=?", uuid)
	if err != nil && !errors.Is(err, profile.ErrMissing) {
		return nil, err
	}
	if !bootstrap {
		return pick(info, basic+" gender label userBirthday"), nil
	}
	out := pick(info, basic)
	settings, err := s.read(ctx, "SELECT doc_json FROM profile_settings WHERE uuid=?", uuid)
	if err != nil && !errors.Is(err, profile.ErrMissing) {
		return nil, err
	}
	maps.Copy(out, pick(settings, ui))
	return out, nil
}
func (s Store) Exists(ctx context.Context, uid int64) (bool, error) {
	run, err := s.DB.Runner(ctx)
	if err != nil {
		return false, err
	}
	var exists bool
	err = run.QueryRowContext(ctx, "SELECT EXISTS(SELECT 1 FROM profiles WHERE uid=?)", uid).Scan(&exists)
	return exists, err
}
func (s Store) NameAvailable(ctx context.Context, name, exclude string) (bool, error) {
	pattern, err := regexp.Compile(`(?i)\b` + name + `\b`)
	if err != nil {
		return false, err
	}
	run, err := s.DB.Runner(ctx)
	if err != nil {
		return false, err
	}
	rows, err := run.QueryContext(ctx, "SELECT username FROM profiles WHERE username IS NOT NULL AND (?='' OR uuid<>?)", exclude, exclude)
	if err != nil {
		return false, err
	}
	defer rows.Close()
	for rows.Next() {
		var current string
		if err := rows.Scan(&current); err != nil {
			return false, err
		}
		if pattern.MatchString(current) {
			return false, nil
		}
	}
	return true, rows.Err()
}
func (s Store) PublicProfile(ctx context.Context, uid int64, viewer, token string) (profile.Fields, profile.Visibility, error) {
	pub := profile.PublicView{AuthFields: s.AccountFacts, Accounts: s.Subjects, Blocking: s.Blocking, Following: s.Following, Read: func(ctx context.Context, uid int64) (profile.Fields, error) {
		row, err := s.read(ctx, "SELECT doc_json FROM profiles WHERE uid=?", uid)
		return pick(row, "_id "+basic+" label gender"), err
	}}
	return pub.PublicProfile(ctx, uid, viewer, token)
}

type nameConflict struct{ error }

func (e nameConflict) Unwrap() error           { return e.error }
func (nameConflict) ProfileNameConflict() bool { return true }
func markUnique(err error) error {
	var native *sqlite.Error
	if errors.As(err, &native) && (native.Code() == lib.SQLITE_CONSTRAINT_UNIQUE || native.Code() == lib.SQLITE_CONSTRAINT_PRIMARYKEY) {
		return nameConflict{err}
	}
	return err
}
func children(patch profile.Fields, create bool) (profile.Fields, error) {
	out := maps.Clone(patch)
	for key, val := range patch {
		items, ok := val.([]map[string]any)
		if !ok {
			continue
		}
		cloned := make([]map[string]any, 0, len(items))
		for _, item := range items {
			child := maps.Clone(item)
			if id, ok := child["_id"].(string); ok {
				if b, err := hex.DecodeString(id); err != nil || len(b) != 12 {
					return nil, errors.New("invalid child identifier")
				}
				child["_id"] = strings.ToLower(id)
			} else if _, ok := child["_id"]; create && !ok {
				child["_id"] = newID()
			}
			cloned = append(cloned, child)
		}
		out[key] = cloned
	}
	return out, nil
}
func (s Store) SaveProfile(ctx context.Context, uuid string, uid int64, patch profile.Fields) (profile.Fields, error) {
	return s.save(ctx, uuid, uid, patch, false)
}
func (s Store) SaveUpdatedProfile(ctx context.Context, uuid string, uid int64, patch profile.Fields) (profile.Fields, error) {
	return s.save(ctx, uuid, uid, patch, true)
}
func (s Store) save(ctx context.Context, uuid string, uid int64, patch profile.Fields, create bool) (profile.Fields, error) {
	values, err := children(patch, create)
	if err != nil {
		return nil, err
	}
	return (profile.AvatarWrite{Tx: s.Transactions, References: s.References, Write: s.write}).Save(ctx, uuid, uid, values)
}

// Acquire the write reservation before reading a document. Merge in Go because
// json_patch deletes an explicit null, which the established HTTP contract keeps.
func (s Store) mutate(ctx context.Context, uuid string, uid int64, patch profile.Fields, settings bool) (profile.Fields, error) {
	var saved profile.Fields
	err := s.Transactions.Within(ctx, func(tx context.Context) error {
		run, err := s.DB.Runner(tx)
		if err != nil {
			return err
		}
		table := "profiles"
		if settings {
			table = "profile_settings"
		}
		if _, err := run.ExecContext(tx, "UPDATE "+table+" SET uuid=uuid WHERE 0"); err != nil {
			return err
		}
		var raw []byte
		var previousUUID string
		err = run.QueryRowContext(tx, "SELECT uuid,doc_json FROM "+table+" WHERE uid=?", uid).Scan(&previousUUID, &raw)
		missing := errors.Is(err, sql.ErrNoRows)
		if err != nil && !missing {
			return err
		}
		if missing {
			saved = profile.Fields{"_id": newID(), "UUID": uuid, "uid": uid, "createDateTime": clock.Now(s.Clock).UnixMilli()}
		} else {
			if !settings && uuid != previousUUID {
				return nameConflict{transaction.ErrUnique}
			}
			saved, err = decode(raw)
			if err != nil {
				return err
			}
		}
		maps.Copy(saved, patch)
		if !settings {
			var revision int64
			if current, ok := saved["_publicDetailRevision"].(json.Number); ok {
				revision, err = current.Int64()
				if err != nil {
					return err
				}
			}
			saved["_publicDetailRevision"] = revision + 1
		}
		data, err := json.Marshal(saved)
		if err != nil {
			return err
		}
		if settings {
			_, err = run.ExecContext(tx, "INSERT INTO profile_settings(uuid,uid,doc_json) VALUES(?,?,?) ON CONFLICT(uid) DO UPDATE SET doc_json=excluded.doc_json", saved["UUID"], uid, string(data))
		} else {
			_, err = run.ExecContext(tx, "INSERT INTO profiles(uuid,uid,username,doc_json,revision) VALUES(?,?,?,?,1) ON CONFLICT(uid) DO UPDATE SET username=excluded.username,doc_json=excluded.doc_json,revision=profiles.revision+1", uuid, uid, saved["username"], string(data))
		}
		if err == nil && !settings {
			return recordAliases(tx, run, uuid, missing, patch)
		}
		return markUnique(err)
	})
	if err != nil {
		return nil, err
	}
	delete(saved, "_publicDetailRevision")
	return saved, nil
}
func (s Store) write(ctx context.Context, uuid string, uid int64, patch profile.Fields) (profile.Fields, error) {
	return s.mutate(ctx, uuid, uid, patch, false)
}
func (s Store) SaveSettings(ctx context.Context, uuid string, uid int64, patch profile.Fields) error {
	values, err := children(patch, true)
	if err != nil {
		return err
	}
	_, err = s.mutate(ctx, uuid, uid, values, true)
	return err
}
func (s Store) Approve(ctx context.Context, uuid string) error {
	run, err := s.DB.Runner(ctx)
	if err != nil {
		return err
	}
	res, err := run.ExecContext(ctx, `UPDATE profiles SET doc_json=json_set(doc_json,'$.isUpdatedAfterReview',json('false'),'$.editDateTime',?) WHERE uuid=?`, clock.Now(s.Clock).UnixMilli(), uuid)
	if err != nil {
		return err
	}
	n, err := res.RowsAffected()
	if err == nil && n == 0 {
		return profile.ErrMissing
	}
	return err
}

type absentPrivacy struct{ error }

func (absentPrivacy) PrivacySettingsAbsent() bool { return true }
func (s Store) RelationshipPrivacy(ctx context.Context, uuid string) ([]struct{ Key, Visibility string }, error) {
	row, err := s.read(ctx, "SELECT doc_json FROM profile_settings WHERE uuid=?", uuid)
	if errors.Is(err, profile.ErrMissing) {
		return nil, absentPrivacy{err}
	}
	if err != nil {
		return nil, err
	}
	raw, err := json.Marshal(row["userPrivaryVisibilitiesSetting"])
	if err != nil {
		return nil, err
	}
	var list []struct {
		K string `json:"privaryId"`
		V string `json:"visibilitiesType"`
	}
	if err = json.Unmarshal(raw, &list); err != nil {
		return nil, err
	}
	out := make([]struct{ Key, Visibility string }, len(list))
	for i, v := range list {
		out[i].Key, out[i].Visibility = v.K, v.V
	}
	return out, nil
}
func (s Store) CommentSender(ctx context.Context, uid int64) (map[string]any, error) {
	row, err := s.read(ctx, "SELECT doc_json FROM profiles WHERE uid=?", uid)
	if errors.Is(err, profile.ErrMissing) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	data := pick(row, "_id "+basic+" gender")
	for k := range data {
		data[k] = profile.ProjectValue(data, k)
	}
	return data, nil
}
func (s Store) HasUploader(ctx context.Context, uuid string) (bool, error) {
	run, err := s.DB.Runner(ctx)
	if err != nil {
		return false, err
	}
	var exists bool
	err = run.QueryRowContext(ctx, "SELECT EXISTS(SELECT 1 FROM profiles WHERE uuid=?)", uuid).Scan(&exists)
	return exists, err
}
func (s Store) AssetUses(ctx context.Context, limit int, visit media.Visit) error {
	return media.ReadPages(ctx, limit, visit, func(emit func(media.Use) error) error {
		run, err := s.DB.Runner(ctx)
		if err != nil {
			return err
		}
		cur, err := run.QueryContext(ctx, `SELECT uuid,json_extract(doc_json,'$.avatar') FROM profiles WHERE json_type(doc_json,'$.avatar')='text' AND json_extract(doc_json,'$.avatar')<>'' ORDER BY json_extract(doc_json,'$._id'),uuid`)
		if err != nil {
			return err
		}
		defer cur.Close()
		for cur.Next() {
			var id, name string
			if err := cur.Scan(&id, &name); err != nil {
				return err
			}
			if err := emit(media.Use{Entity: "profile/" + id, Slot: "avatar", Fingerprint: media.Fingerprint(name)}); err != nil {
				return err
			}
		}
		return cur.Err()
	})
}
func (s Store) Inspection() maintenance.Inspection {
	return maintenance.Inspection{ID: "profiles", Version: 1, Inspect: func(ctx context.Context) ([]maintenance.Finding, error) {
		run, err := s.DB.Runner(ctx)
		if err != nil {
			return nil, err
		}
		type target struct{ id, table, field string }
		var out []maintenance.Finding
		for _, idx := range []target{{"profiles.profile-uid", "profiles", "uid"}, {"profiles.profile-uuid", "profiles", "uuid"}, {"profiles.profile-username", "profiles", "username"}, {"profiles.settings-uid", "profile_settings", "uid"}, {"profiles.settings-uuid", "profile_settings", "uuid"}} {
			var n int64
			err := run.QueryRowContext(ctx, `SELECT count(*) FROM pragma_index_list(?) i WHERE i."unique"=1 AND i.partial=0 AND (SELECT count(*) FROM pragma_index_info(i.name))=1 AND (SELECT name FROM pragma_index_info(i.name) LIMIT 1)=?`, idx.table, idx.field).Scan(&n)
			if err != nil {
				return nil, err
			}
			out = append(out, maintenance.Finding{ID: idx.id, Class: "sqlite.unique-index", Dimension: idx.field, Count: n})
		}
		return out, nil
	}}
}
