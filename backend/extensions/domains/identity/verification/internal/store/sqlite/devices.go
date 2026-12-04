package sqlite

import (
	"context"
	"database/sql"
	"encoding/json"
	"time"

	"github.com/reina0721/dokidoki/backend/extensions/domains/identity/verification/api"
)

const deviceColumns = "id,uuid,enabled,secret,otp_auth,(SELECT json_group_array(hash ORDER BY position) FROM verification_totp_backups WHERE device_id=verification_totp_devices.id),recovery,created_ms"

func scanDevice(row *sql.Row) (api.TOTPDevice, error) {
	var d api.TOTPDevice
	var raw string
	err := row.Scan(&d.ID, &d.UUID, &d.Enabled, &d.Secret, &d.OTPAuth, &raw, &d.Recovery, &d.Created)
	if err == nil {
		err = json.Unmarshal([]byte(raw), &d.Backups)
	}
	return d, classify(err)
}
func (r *Repository) ClaimTOTP(ctx context.Context, uuid, uri string, now time.Time, max int, lock time.Duration) (api.TOTPDevice, error) {
	run, err := r.DB.Runner(ctx)
	if err != nil {
		return api.TOTPDevice{}, err
	}
	return scanDevice(run.QueryRowContext(ctx, `WITH candidate AS (SELECT min(id) AS id FROM verification_totp_devices WHERE uuid=? AND enabled=? AND (?='' OR otp_auth=?) HAVING count(*)=1)
 UPDATE verification_totp_devices SET attempts=(CASE WHEN last_attempt_ms<=? THEN 0 ELSE attempts END)+1,last_attempt_ms=? WHERE id=(SELECT id FROM candidate) AND (CASE WHEN last_attempt_ms<=? THEN 0 ELSE attempts END)<? RETURNING `+deviceColumns, uuid, uri == "", uri, uri, now.Add(-lock).UnixMilli(), now.UnixMilli(), now.Add(-lock).UnixMilli(), max))
}
func (r *Repository) EnabledTOTP(ctx context.Context, uuid string) (api.TOTPDevice, error) {
	run, err := r.DB.Runner(ctx)
	if err != nil {
		return api.TOTPDevice{}, err
	}
	return scanDevice(run.QueryRowContext(ctx, "SELECT "+deviceColumns+" FROM verification_totp_devices WHERE uuid=? AND enabled=1 LIMIT 1", uuid))
}
func (r *Repository) HasEnabledTOTP(ctx context.Context, uuid string) (bool, error) {
	run, err := r.DB.Runner(ctx)
	if err != nil {
		return false, err
	}
	var exists bool
	err = run.QueryRowContext(ctx, "SELECT EXISTS (SELECT 1 FROM verification_totp_devices WHERE uuid=? AND enabled=1)", uuid).Scan(&exists)
	return exists, err
}
func (r *Repository) SavePendingTOTP(ctx context.Context, uuid, secret, uri string, now int64) error {
	return r.exec(ctx, `INSERT INTO verification_totp_devices(id,uuid,enabled,secret,otp_auth,created_ms,edited_ms,last_attempt_ms) VALUES(?,?,0,?,?,?,?,?)`, newID(), uuid, secret, uri, now, now, now)
}
func (r *Repository) EnableEmail(ctx context.Context, uuid, token string, now int64) error {
	return classify(r.Accounts.EnrollFactor(ctx, uuid, token, "email", now))
}
func (r *Repository) ConfirmTOTP(ctx context.Context, uuid, token string, d api.TOTPDevice, hashes []string, recovery string, now int64) error {
	return classify(r.Tx.Within(ctx, func(tx context.Context) error {
		if err := r.Accounts.EnrollFactor(tx, uuid, token, "totp", now); err != nil {
			return err
		}
		if err := r.exec(tx, "UPDATE verification_totp_devices SET enabled=1,recovery=?,attempts=0,edited_ms=? WHERE id=? AND uuid=? AND enabled=0", recovery, now, d.ID, uuid); err != nil {
			return err
		}
		run, err := r.DB.Runner(tx)
		if err != nil {
			return err
		}
		for i, hash := range hashes {
			if _, err := run.ExecContext(tx, "INSERT INTO verification_totp_backups(device_id,position,hash) VALUES(?,?,?)", d.ID, i, hash); err != nil {
				return err
			}
		}
		_, err = run.ExecContext(tx, "DELETE FROM verification_totp_devices WHERE uuid=? AND enabled=0", uuid)
		return err
	}))
}
func (r *Repository) ResetTOTP(ctx context.Context, p api.VerifiedTOTP, now int64) error {
	reset := func(ctx context.Context) error {
		return r.exec(ctx, "UPDATE verification_totp_devices SET attempts=0,edited_ms=? WHERE id=? AND enabled=?", now, p.Device.ID, p.Device.Enabled)
	}
	if p.BackupHash == "" {
		return reset(ctx)
	}
	return r.Tx.Within(ctx, func(tx context.Context) error {
		run, err := r.DB.Runner(tx)
		if err != nil {
			return err
		}
		res, err := run.ExecContext(tx, "DELETE FROM verification_totp_backups WHERE device_id=? AND hash=?", p.Device.ID, p.BackupHash)
		if err != nil {
			return err
		}
		n, err := res.RowsAffected()
		if err != nil {
			return err
		}
		if n == 0 {
			return absent{sql.ErrNoRows}
		}
		return reset(tx)
	})
}
func (r *Repository) remove(ctx context.Context, d api.TOTPDevice) error {
	return r.exec(ctx, "DELETE FROM verification_totp_devices WHERE id=? AND uuid=? AND enabled=1", d.ID, d.UUID)
}
func (r *Repository) CompleteTOTPLogin(ctx context.Context, uuid, token string, p api.VerifiedTOTP, now func() time.Time) error {
	return classify(r.Tx.Within(ctx, func(tx context.Context) error {
		if p.Recovery {
			if err := r.remove(tx, p.Device); err != nil {
				return err
			}
		}
		if err := r.Accounts.FinishTOTPLogin(tx, uuid, token, p.Recovery, now().UnixMilli()); err != nil {
			return err
		}
		if p.Recovery {
			return nil
		}
		return r.ResetTOTP(tx, p, now().UnixMilli())
	}))
}
func (r *Repository) DisableTOTP(ctx context.Context, a api.FactorAccount, token string, p api.VerifiedTOTP, now func() time.Time) error {
	return classify(r.Tx.Within(ctx, func(tx context.Context) error {
		if p.BackupHash != "" {
			if err := r.ResetTOTP(tx, p, now().UnixMilli()); err != nil {
				return err
			}
		}
		if err := r.remove(tx, p.Device); err != nil {
			return err
		}
		return r.Accounts.DisableFactor(tx, a.UUID, token, a.Password, a.Type, now().UnixMilli())
	}))
}
func (r *Repository) DisableEmail(ctx context.Context, a api.FactorAccount, token string, c api.EmailChallenge, now func() time.Time) error {
	return classify(r.Tx.Within(ctx, func(tx context.Context) error {
		if err := r.ConsumeEmail(tx, true, c); err != nil {
			return err
		}
		return r.Accounts.DisableFactor(tx, a.UUID, token, a.Password, a.Type, now().UnixMilli())
	}))
}
