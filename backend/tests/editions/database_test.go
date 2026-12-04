package editions_test

import (
	"context"
	"crypto/rand"
	"database/sql"
	"encoding/hex"
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"testing"
	"time"

	"github.com/reina0721/dokidoki/backend/tests/support/testcheckout"
	_ "modernc.org/sqlite"
)

type folder struct {
	ID     string
	Number int64
	Title  string
	At     int64
}
type observed struct {
	Counter int64
	Rows    []folder
}
type database struct {
	settings []string
	seed     func(*testing.T)
	state    func(*testing.T) observed
}

func mongoWitness(t *testing.T, token string) database {
	t.Helper()
	uri := os.Getenv("DOKIDOKI_TEST_MONGODB_URI")
	if uri == "" {
		t.Fatal("Mongo edition requires the dedicated test replica set")
	}
	var id [16]byte
	if _, err := rand.Read(id[:]); err != nil {
		t.Fatal(err)
	}
	name := "edition_" + hex.EncodeToString(id[:])
	bin := executable(t.TempDir(), "mongo-witness")
	goCommand(t, filepath.Join("..", ".."), "", "build", "-mod=readonly", "-buildvcs=false", "-trimpath", "-o", bin, "./tests/editions/testdata/mongo-witness")
	call := func(t *testing.T, action string) []byte {
		t.Helper()
		ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
		defer cancel()
		cmd := exec.CommandContext(ctx, bin, action)
		cmd.Env = append(testcheckout.RuntimeEnv(), "EDITION_DATABASE="+name, "EDITION_MONGO_URI="+uri, "EDITION_TOKEN="+token)
		data, err := cmd.Output()
		if err != nil {
			t.Fatalf("independent Mongo %s failed: %v", action, err)
		}
		return data
	}
	t.Cleanup(func() { call(t, "drop") })
	return database{settings: []string{"MONGODB_NAME=" + name, "MONGODB_URI=" + uri}, seed: func(t *testing.T) { call(t, "seed") }, state: func(t *testing.T) observed {
		t.Helper()
		var sample observed
		if err := json.Unmarshal(call(t, "state"), &sample); err != nil {
			t.Fatal(err)
		}
		return sample
	}}
}

func sqliteWitness(t *testing.T, token string) database {
	t.Helper()
	path := filepath.Join(t.TempDir(), "edition.db")
	open := func(t *testing.T) *sql.DB {
		t.Helper()
		db, err := sql.Open("sqlite", path)
		if err != nil {
			t.Fatal(err)
		}
		return db
	}
	return database{settings: []string{"SQLITE_PATH=" + path}, seed: func(t *testing.T) {
		t.Helper()
		db := open(t)
		defer db.Close()
		if _, err := db.Exec("INSERT INTO accounts(uuid,uid,token) VALUES ('Member',7,?)", token); err != nil {
			t.Fatal(err)
		}
		if _, err := db.Exec(`INSERT INTO favorites(wire_id,favorites_id,creator,title) VALUES ('"legacy"',22,8,'hidden')`); err != nil {
			t.Fatal(err)
		}
		if _, err := db.Exec(`CREATE TRIGGER edition_abort BEFORE INSERT ON favorites WHEN NEW.title = 'abort' BEGIN SELECT RAISE(ABORT,'fixture'); END`); err != nil {
			t.Fatal(err)
		}
	}, state: func(t *testing.T) observed {
		t.Helper()
		db := open(t)
		defer db.Close()
		var state observed
		if err := db.QueryRow("SELECT coalesce(max(value),0) FROM favorites_sequence").Scan(&state.Counter); err != nil {
			t.Fatal(err)
		}
		rows, err := db.Query("SELECT wire_id,favorites_id,title,opened_at FROM favorites WHERE creator=7 ORDER BY favorites_id")
		if err != nil {
			t.Fatal(err)
		}
		defer rows.Close()
		for rows.Next() {
			var row folder
			var wire string
			if err := rows.Scan(&wire, &row.Number, &row.Title, &row.At); err != nil {
				t.Fatal(err)
			}
			if err := json.Unmarshal([]byte(wire), &row.ID); err != nil {
				t.Fatal(err)
			}
			state.Rows = append(state.Rows, row)
		}
		if err := rows.Err(); err != nil {
			t.Fatal(err)
		}
		return state
	}}
}
