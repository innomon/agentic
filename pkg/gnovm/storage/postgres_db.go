package storage

import (
	"database/sql"
	"errors"
	"fmt"

	"github.com/gnolang/gno/tm2/pkg/db"
)

// SQLiteDB implements Gno's db.DB interface using *sql.DB (sqlite-p2p).
type PostgresDB struct {
	db    *sql.DB
	table string
}

func NewPostgresDB(sqlDB *sql.DB, table string) *PostgresDB {
	if table == "" {
		table = "filesys"
	}
	if sqlDB != nil {
		_, _ = sqlDB.Exec(fmt.Sprintf(`
			CREATE TABLE IF NOT EXISTS %s (
				path TEXT PRIMARY KEY,
				metadata TEXT DEFAULT '{}',
				content BLOB,
				timestamp DATETIME DEFAULT CURRENT_TIMESTAMP
			)
		`, table))
	}
	return &PostgresDB{db: sqlDB, table: table}
}

func (p *PostgresDB) Get(key []byte) ([]byte, error) {
	var content []byte
	err := p.db.QueryRow(fmt.Sprintf(`SELECT content FROM %s WHERE path = ?`, p.table), string(key)).Scan(&content)
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return nil, nil
		}
		return nil, err
	}
	return content, nil
}

func (p *PostgresDB) Has(key []byte) (bool, error) {
	var count int64
	err := p.db.QueryRow(fmt.Sprintf(`SELECT COUNT(1) FROM %s WHERE path = ?`, p.table), string(key)).Scan(&count)
	if err != nil {
		return false, err
	}
	return count > 0, nil
}

func (p *PostgresDB) Set(key, value []byte) error {
	_, err := p.db.Exec(fmt.Sprintf(`
		INSERT INTO %s (path, content)
		VALUES (?, ?)
		ON CONFLICT(path) DO UPDATE SET content = excluded.content, timestamp = CURRENT_TIMESTAMP
	`, p.table), string(key), value)
	return err
}

func (p *PostgresDB) SetSync(key, value []byte) error {
	return p.Set(key, value)
}

func (p *PostgresDB) Delete(key []byte) error {
	_, err := p.db.Exec(fmt.Sprintf(`DELETE FROM %s WHERE path = ?`, p.table), string(key))
	return err
}

func (p *PostgresDB) DeleteSync(key []byte) error {
	return p.Delete(key)
}

func (p *PostgresDB) Close() error {
	return nil
}

func (p *PostgresDB) Print() error {
	panic("not implemented")
}

func (p *PostgresDB) Stats() map[string]string {
	panic("not implemented")
}

func (p *PostgresDB) NewBatch() db.Batch {
	panic("not implemented")
}

func (p *PostgresDB) NewBatchWithSize(size int) db.Batch {
	return p.NewBatch()
}

func (p *PostgresDB) Iterator(start, end []byte) (db.Iterator, error) {
	panic("not implemented")
}

func (p *PostgresDB) ReverseIterator(start, end []byte) (db.Iterator, error) {
	panic("not implemented")
}

var _ db.DB = (*PostgresDB)(nil)
