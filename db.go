package main

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"math"
	"net/url"
	"path/filepath"
	"time"

	_ "modernc.org/sqlite"
)

const doorCount = 24

type Beer struct {
	ID      int64   `json:"id"`
	Number  string  `json:"number"`
	Name    string  `json:"name"`
	Style   string  `json:"style"`
	Country string  `json:"country"`
	ABV     float64 `json:"abv"`
	Cl      float64 `json:"cl"`
	Color   string  `json:"color"`
	Text    string  `json:"text"`
	Fact    string  `json:"fact"`
}

type Taster struct {
	ID   int64  `json:"id"`
	Name string `json:"name"`
}

type Rating struct {
	TasterID int64     `json:"tasterId"`
	Taster   string    `json:"taster"`
	Score    float64   `json:"score"`
	Comment  string    `json:"comment"`
	Updated  time.Time `json:"updated"`
}

type beerRow struct {
	Beer
	Door    *int     `json:"door"`
	Ratings []Rating `json:"ratings"`
	Avg     *float64 `json:"avg,omitempty"`
}

var errNotFound = errors.New("hittades inte")

type store struct{ db *sql.DB }

func openStore(dir string) (*store, error) {
	q := url.Values{}
	q.Add("_pragma", "foreign_keys(1)")
	q.Add("_pragma", "journal_mode(WAL)")
	q.Add("_pragma", "busy_timeout(5000)")
	db, err := sql.Open("sqlite", "file:"+filepath.Join(dir, "kalender.db")+"?"+q.Encode())
	if err != nil {
		return nil, err
	}
	db.SetMaxOpenConns(1)
	s := &store{db: db}
	if err := s.migrate(context.Background()); err != nil {
		db.Close()
		return nil, fmt.Errorf("migrering: %w", err)
	}
	return s, nil
}

func (s *store) migrate(ctx context.Context) error {
	var version int
	if err := s.db.QueryRowContext(ctx, "PRAGMA user_version").Scan(&version); err != nil {
		return err
	}
	steps := []func(context.Context, *sql.Tx) error{migrateV1, migrateV2, migrateV3, migrateV4, migrateV5}
	for v := version; v < len(steps); v++ {
		tx, err := s.db.BeginTx(ctx, nil)
		if err != nil {
			return err
		}
		if err := steps[v](ctx, tx); err != nil {
			tx.Rollback()
			return fmt.Errorf("version %d: %w", v+1, err)
		}
		if _, err := tx.ExecContext(ctx, fmt.Sprintf("PRAGMA user_version = %d", v+1)); err != nil {
			tx.Rollback()
			return err
		}
		if err := tx.Commit(); err != nil {
			return err
		}
	}
	return nil
}

func migrateV1(ctx context.Context, tx *sql.Tx) error {
	_, err := tx.ExecContext(ctx, `
		CREATE TABLE beers (
			id      INTEGER PRIMARY KEY,
			number  TEXT NOT NULL DEFAULT '',
			name    TEXT NOT NULL,
			style   TEXT NOT NULL DEFAULT '',
			country TEXT NOT NULL DEFAULT '',
			abv     REAL NOT NULL DEFAULT 0,
			cl      REAL NOT NULL DEFAULT 0,
			color   TEXT NOT NULL DEFAULT '#d9a441',
			text    TEXT NOT NULL DEFAULT '',
			fact    TEXT NOT NULL DEFAULT '',
			door    INTEGER UNIQUE CHECK (door BETWEEN 1 AND 24)
		);
		CREATE TABLE ratings (
			beer_id INTEGER PRIMARY KEY REFERENCES beers(id) ON DELETE CASCADE,
			score   REAL NOT NULL CHECK (score BETWEEN 0 AND 5),
			comment TEXT NOT NULL DEFAULT '',
			updated TEXT NOT NULL
		);`)
	if err != nil {
		return err
	}
	for i, b := range seedBeers {
		_, err := tx.ExecContext(ctx,
			`INSERT INTO beers (number, name, style, country, abv, cl, color, text, fact, door) VALUES (?,?,?,?,?,?,?,?,?,?)`,
			b.Number, b.Name, b.Style, b.Country, b.ABV, b.Cl, b.Color, b.Text, b.Fact, i+1)
		if err != nil {
			return err
		}
	}
	return nil
}

func migrateV2(ctx context.Context, tx *sql.Tx) error {
	_, err := tx.ExecContext(ctx, `CREATE TABLE settings (key TEXT PRIMARY KEY, value TEXT NOT NULL)`)
	return err
}

func (s *store) setting(ctx context.Context, key string) (string, error) {
	var v string
	err := s.db.QueryRowContext(ctx, "SELECT value FROM settings WHERE key = ?", key).Scan(&v)
	if errors.Is(err, sql.ErrNoRows) {
		return "", nil
	}
	return v, err
}

func (s *store) setSetting(ctx context.Context, key, value string) error {
	if value == "" {
		_, err := s.db.ExecContext(ctx, "DELETE FROM settings WHERE key = ?", key)
		return err
	}
	_, err := s.db.ExecContext(ctx, `INSERT INTO settings (key, value) VALUES (?, ?)
		ON CONFLICT (key) DO UPDATE SET value = excluded.value`, key, value)
	return err
}

// migrateV3 lets several people rate each beer; existing ratings become Tony's.
func migrateV3(ctx context.Context, tx *sql.Tx) error {
	now := time.Now().UTC().Format(time.RFC3339Nano)
	_, err := tx.ExecContext(ctx, `
		CREATE TABLE tasters (
			id      INTEGER PRIMARY KEY,
			name    TEXT NOT NULL UNIQUE COLLATE NOCASE,
			created TEXT NOT NULL
		);
		INSERT INTO tasters (name, created) VALUES ('Tony', ?);
		CREATE TABLE ratings_v3 (
			beer_id   INTEGER NOT NULL REFERENCES beers(id) ON DELETE CASCADE,
			taster_id INTEGER NOT NULL REFERENCES tasters(id) ON DELETE CASCADE,
			score     REAL NOT NULL CHECK (score BETWEEN 0 AND 5),
			comment   TEXT NOT NULL DEFAULT '',
			updated   TEXT NOT NULL,
			PRIMARY KEY (beer_id, taster_id)
		);
		INSERT INTO ratings_v3 (beer_id, taster_id, score, comment, updated)
			SELECT beer_id, (SELECT id FROM tasters WHERE name = 'Tony'), score, comment, updated FROM ratings;
		DROP TABLE ratings;
		ALTER TABLE ratings_v3 RENAME TO ratings;`, now)
	return err
}

const beerCols = `id, number, name, style, country, abv, cl, color, text, fact, door`

func (s *store) beers(ctx context.Context) ([]beerRow, error) {
	rows, err := s.db.QueryContext(ctx, `SELECT `+beerCols+` FROM beers ORDER BY door IS NULL, door, name COLLATE NOCASE`)
	if err != nil {
		return nil, err
	}
	var out []beerRow
	idx := map[int64]int{}
	for rows.Next() {
		var row beerRow
		var door sql.NullInt64
		if err := rows.Scan(&row.ID, &row.Number, &row.Name, &row.Style, &row.Country, &row.ABV, &row.Cl, &row.Color, &row.Text, &row.Fact, &door); err != nil {
			rows.Close()
			return nil, err
		}
		if door.Valid {
			d := int(door.Int64)
			row.Door = &d
		}
		row.Ratings = []Rating{}
		idx[row.ID] = len(out)
		out = append(out, row)
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return nil, err
	}

	rr, err := s.db.QueryContext(ctx, `SELECT r.beer_id, r.taster_id, t.name, r.score, r.comment, r.updated
		FROM ratings r JOIN tasters t ON t.id = r.taster_id ORDER BY t.name COLLATE NOCASE`)
	if err != nil {
		return nil, err
	}
	defer rr.Close()
	for rr.Next() {
		var beerID int64
		var r Rating
		var updated string
		if err := rr.Scan(&beerID, &r.TasterID, &r.Taster, &r.Score, &r.Comment, &updated); err != nil {
			return nil, err
		}
		r.Updated, _ = time.Parse(time.RFC3339Nano, updated)
		if i, ok := idx[beerID]; ok {
			out[i].Ratings = append(out[i].Ratings, r)
		}
	}
	if err := rr.Err(); err != nil {
		return nil, err
	}
	for i := range out {
		if n := len(out[i].Ratings); n > 0 {
			sum := 0.0
			for _, r := range out[i].Ratings {
				sum += r.Score
			}
			avg := math.Round(sum/float64(n)*100) / 100
			out[i].Avg = &avg
		}
	}
	return out, nil
}

// doors returns index 0..23 for doors 1..24; nil means an empty door.
func (s *store) doors(ctx context.Context) ([doorCount]*beerRow, error) {
	var out [doorCount]*beerRow
	all, err := s.beers(ctx)
	if err != nil {
		return out, err
	}
	for i := range all {
		if d := all[i].Door; d != nil {
			out[*d-1] = &all[i]
		}
	}
	return out, nil
}

func (s *store) beerIDAtDoor(ctx context.Context, day int) (int64, error) {
	var id int64
	err := s.db.QueryRowContext(ctx, "SELECT id FROM beers WHERE door = ?", day).Scan(&id)
	if errors.Is(err, sql.ErrNoRows) {
		return 0, errNotFound
	}
	return id, err
}

func (s *store) tasters(ctx context.Context) ([]Taster, error) {
	rows, err := s.db.QueryContext(ctx, "SELECT id, name FROM tasters ORDER BY name COLLATE NOCASE")
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []Taster{}
	for rows.Next() {
		var t Taster
		if err := rows.Scan(&t.ID, &t.Name); err != nil {
			return nil, err
		}
		out = append(out, t)
	}
	return out, rows.Err()
}

var (
	errTasterExists = errors.New("det finns redan någon med det namnet")
	errSameTaster   = errors.New("välj en annan person att slå ihop med")
)

func (s *store) createTaster(ctx context.Context, name string) (Taster, error) {
	var t Taster
	err := s.db.QueryRowContext(ctx, "SELECT id, name FROM tasters WHERE name = ? COLLATE NOCASE", name).Scan(&t.ID, &t.Name)
	if err == nil {
		return t, errTasterExists
	}
	if !errors.Is(err, sql.ErrNoRows) {
		return t, err
	}
	res, err := s.db.ExecContext(ctx, "INSERT INTO tasters (name, created) VALUES (?, ?)", name, time.Now().UTC().Format(time.RFC3339Nano))
	if err != nil {
		return t, err
	}
	t.ID, err = res.LastInsertId()
	t.Name = name
	return t, err
}

func (s *store) deleteTaster(ctx context.Context, id int64) error {
	res, err := s.db.ExecContext(ctx, "DELETE FROM tasters WHERE id = ?", id)
	return oneRow(res, err)
}

func (s *store) renameTaster(ctx context.Context, id int64, name string) error {
	var other int64
	err := s.db.QueryRowContext(ctx, "SELECT id FROM tasters WHERE name = ? COLLATE NOCASE AND id != ?", name, id).Scan(&other)
	if err == nil {
		return errTasterExists
	}
	if !errors.Is(err, sql.ErrNoRows) {
		return err
	}
	res, err := s.db.ExecContext(ctx, "UPDATE tasters SET name = ? WHERE id = ?", name, id)
	return oneRow(res, err)
}

// mergeTasters moves every rating from one person to another and removes the first.
// Where both have rated the same beer, the most recent rating wins.
func (s *store) mergeTasters(ctx context.Context, from, into int64) error {
	if from == into {
		return errSameTaster
	}
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	var n int
	if err := tx.QueryRowContext(ctx, "SELECT COUNT(*) FROM tasters WHERE id IN (?, ?)", from, into).Scan(&n); err != nil {
		return err
	}
	if n != 2 {
		return errNotFound
	}

	type clash struct {
		beer           int64
		fromAt, intoAt string
	}
	rows, err := tx.QueryContext(ctx, `SELECT f.beer_id, f.updated, t.updated FROM ratings f
		JOIN ratings t ON t.beer_id = f.beer_id AND t.taster_id = ? WHERE f.taster_id = ?`, into, from)
	if err != nil {
		return err
	}
	var clashes []clash
	for rows.Next() {
		var c clash
		if err := rows.Scan(&c.beer, &c.fromAt, &c.intoAt); err != nil {
			rows.Close()
			return err
		}
		clashes = append(clashes, c)
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return err
	}
	for _, c := range clashes {
		fromAt, _ := time.Parse(time.RFC3339Nano, c.fromAt)
		intoAt, _ := time.Parse(time.RFC3339Nano, c.intoAt)
		loser := from
		if fromAt.After(intoAt) {
			loser = into
		}
		if _, err := tx.ExecContext(ctx, "DELETE FROM ratings WHERE beer_id = ? AND taster_id = ?", c.beer, loser); err != nil {
			return err
		}
	}
	if _, err := tx.ExecContext(ctx, "UPDATE ratings SET taster_id = ? WHERE taster_id = ?", into, from); err != nil {
		return err
	}
	if _, err := tx.ExecContext(ctx, "DELETE FROM tasters WHERE id = ?", from); err != nil {
		return err
	}
	return tx.Commit()
}

func (s *store) tasterExists(ctx context.Context, id int64) (bool, error) {
	var n int
	err := s.db.QueryRowContext(ctx, "SELECT COUNT(*) FROM tasters WHERE id = ?", id).Scan(&n)
	return n > 0, err
}

func (s *store) setRating(ctx context.Context, beerID int64, r Rating) error {
	_, err := s.db.ExecContext(ctx, `INSERT INTO ratings (beer_id, taster_id, score, comment, updated) VALUES (?,?,?,?,?)
		ON CONFLICT (beer_id, taster_id) DO UPDATE SET score = excluded.score, comment = excluded.comment, updated = excluded.updated`,
		beerID, r.TasterID, r.Score, r.Comment, r.Updated.Format(time.RFC3339Nano))
	return err
}

func (s *store) deleteRatings(ctx context.Context, beerID int64) error {
	_, err := s.db.ExecContext(ctx, "DELETE FROM ratings WHERE beer_id = ?", beerID)
	return err
}

func (s *store) clearRatings(ctx context.Context) error {
	_, err := s.db.ExecContext(ctx, "DELETE FROM ratings")
	return err
}

func (s *store) createBeer(ctx context.Context, b Beer) (int64, error) {
	res, err := s.db.ExecContext(ctx,
		`INSERT INTO beers (number, name, style, country, abv, cl, color, text, fact) VALUES (?,?,?,?,?,?,?,?,?)`,
		b.Number, b.Name, b.Style, b.Country, b.ABV, b.Cl, b.Color, b.Text, b.Fact)
	if err != nil {
		return 0, err
	}
	return res.LastInsertId()
}

func (s *store) updateBeer(ctx context.Context, b Beer) error {
	res, err := s.db.ExecContext(ctx,
		`UPDATE beers SET number=?, name=?, style=?, country=?, abv=?, cl=?, color=?, text=?, fact=? WHERE id=?`,
		b.Number, b.Name, b.Style, b.Country, b.ABV, b.Cl, b.Color, b.Text, b.Fact, b.ID)
	return oneRow(res, err)
}

func (s *store) deleteBeer(ctx context.Context, id int64) error {
	res, err := s.db.ExecContext(ctx, "DELETE FROM beers WHERE id = ?", id)
	return oneRow(res, err)
}

// setDoors assigns beers to doors; doors[i] == 0 leaves door i+1 empty. Beers not listed go to the reserve.
func (s *store) setDoors(ctx context.Context, doors [doorCount]int64) error {
	seen := map[int64]bool{}
	for _, id := range doors {
		if id != 0 && seen[id] {
			return fmt.Errorf("ett öl kan bara ligga i en lucka")
		}
		seen[id] = true
	}
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	if _, err := tx.ExecContext(ctx, "UPDATE beers SET door = NULL"); err != nil {
		return err
	}
	for i, id := range doors {
		if id == 0 {
			continue
		}
		res, err := tx.ExecContext(ctx, "UPDATE beers SET door = ? WHERE id = ?", i+1, id)
		if err := oneRow(res, err); err != nil {
			return fmt.Errorf("lucka %d: %w", i+1, err)
		}
	}
	return tx.Commit()
}

func (s *store) backupTo(ctx context.Context, path string) error {
	_, err := s.db.ExecContext(ctx, "VACUUM INTO ?", path)
	return err
}

func oneRow(res sql.Result, err error) error {
	if err != nil {
		return err
	}
	n, err := res.RowsAffected()
	if err != nil {
		return err
	}
	if n == 0 {
		return errNotFound
	}
	return nil
}
