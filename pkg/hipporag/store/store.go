package store

import (
	"context"
	"database/sql"
	"encoding/hex"
	"fmt"
	"strings"
	"sync"
	"time"

	"sqlite-p2p/pkg/p2p"
)

// StoreOptions contains configuration options for HippoRAG SQLite storage.
type StoreOptions struct {
	DBPath     string
	EnableWAL  bool
	SwarmTopic string
	SwarmPort  int
	Bootstrap  []string
}

// Store provides transaction-safe SQLite persistence for HippoRAG entities,
// relation edges, passages, and bipartite associations, with optional sqlite-p2p replication.
type Store struct {
	engine *p2p.Engine
	db     *sql.DB
	mu     sync.RWMutex
}

// OpenStore initializes the SQLite storage engine and ensures tables exist.
func OpenStore(opts StoreOptions) (*Store, error) {
	dbPath := opts.DBPath
	if dbPath == "" {
		dbPath = ":memory:"
	}

	p2pOpts := p2p.EngineOptions{
		DBPath:    dbPath,
		EnableWAL: opts.EnableWAL,
		SwarmPort: opts.SwarmPort,
		Bootstrap: opts.Bootstrap,
	}

	if opts.SwarmTopic != "" {
		var topic [32]byte
		cleanTopic := strings.TrimSpace(opts.SwarmTopic)
		if len(cleanTopic) == 64 {
			decoded, err := hex.DecodeString(cleanTopic)
			if err == nil && len(decoded) == 32 {
				copy(topic[:], decoded)
			} else {
				copy(topic[:], []byte(cleanTopic))
			}
		} else {
			copy(topic[:], []byte(cleanTopic))
		}
		p2pOpts.SwarmTopic = topic
	}

	engine, err := p2p.OpenEngine(p2pOpts)
	if err != nil {
		return nil, fmt.Errorf("failed to open p2p engine: %w", err)
	}

	db := engine.DB()
	if db == nil {
		return nil, fmt.Errorf("underlying sql.DB is nil")
	}

	// Initialize tables and indices
	if _, err := db.Exec(DDLStatements); err != nil {
		return nil, fmt.Errorf("failed to execute DDL statements: %w", err)
	}

	return &Store{
		engine: engine,
		db:     db,
	}, nil
}

// DB returns the underlying sql.DB instance.
func (s *Store) DB() *sql.DB {
	return s.db
}

// Engine returns the underlying sqlite-p2p Engine.
func (s *Store) Engine() *p2p.Engine {
	return s.engine
}

// Close closes the underlying store and engine.
func (s *Store) Close() error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.db != nil {
		return s.db.Close()
	}
	return nil
}

// AddPassage inserts or replaces a passage in hr_passages.
func (s *Store) AddPassage(ctx context.Context, p Passage) error {
	s.mu.Lock()
	defer s.mu.Unlock()

	query := `
	INSERT INTO hr_passages (id, content, metadata, created_at)
	VALUES (?, ?, ?, ?)
	ON CONFLICT(id) DO UPDATE SET
		content = excluded.content,
		metadata = excluded.metadata;
	`
	createdAt := p.CreatedAt
	if createdAt.IsZero() {
		createdAt = time.Now()
	}
	metadata := p.Metadata
	if metadata == "" {
		metadata = "{}"
	}

	_, err := s.db.ExecContext(ctx, query, p.ID, p.Content, metadata, createdAt)
	return err
}

// AddPassages batch-inserts multiple passages in a single transaction.
func (s *Store) AddPassages(ctx context.Context, passages []Passage) error {
	s.mu.Lock()
	defer s.mu.Unlock()

	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()

	stmt, err := tx.PrepareContext(ctx, `
	INSERT INTO hr_passages (id, content, metadata, created_at)
	VALUES (?, ?, ?, ?)
	ON CONFLICT(id) DO UPDATE SET
		content = excluded.content,
		metadata = excluded.metadata;
	`)
	if err != nil {
		return err
	}
	defer stmt.Close()

	for _, p := range passages {
		createdAt := p.CreatedAt
		if createdAt.IsZero() {
			createdAt = time.Now()
		}
		metadata := p.Metadata
		if metadata == "" {
			metadata = "{}"
		}
		if _, err := stmt.ExecContext(ctx, p.ID, p.Content, metadata, createdAt); err != nil {
			return err
		}
	}

	return tx.Commit()
}

// GetPassage retrieves a single passage by ID.
func (s *Store) GetPassage(ctx context.Context, id string) (*Passage, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()

	row := s.db.QueryRowContext(ctx, `
		SELECT id, content, metadata, created_at
		FROM hr_passages
		WHERE id = ?;
	`, id)

	var p Passage
	if err := row.Scan(&p.ID, &p.Content, &p.Metadata, &p.CreatedAt); err != nil {
		if err == sql.ErrNoRows {
			return nil, nil
		}
		return nil, err
	}
	return &p, nil
}

// GetPassages retrieves multiple passages by IDs.
func (s *Store) GetPassages(ctx context.Context, ids []string) ([]Passage, error) {
	if len(ids) == 0 {
		return nil, nil
	}

	s.mu.RLock()
	defer s.mu.RUnlock()

	placeholders := make([]string, len(ids))
	args := make([]any, len(ids))
	for i, id := range ids {
		placeholders[i] = "?"
		args[i] = id
	}

	query := fmt.Sprintf(`
		SELECT id, content, metadata, created_at
		FROM hr_passages
		WHERE id IN (%s);
	`, strings.Join(placeholders, ","))

	rows, err := s.db.QueryContext(ctx, query, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var result []Passage
	for rows.Next() {
		var p Passage
		if err := rows.Scan(&p.ID, &p.Content, &p.Metadata, &p.CreatedAt); err != nil {
			return nil, err
		}
		result = append(result, p)
	}
	return result, rows.Err()
}

// ListPassages returns all stored passages.
func (s *Store) ListPassages(ctx context.Context) ([]Passage, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()

	rows, err := s.db.QueryContext(ctx, `
		SELECT id, content, metadata, created_at
		FROM hr_passages
		ORDER BY created_at ASC;
	`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var result []Passage
	for rows.Next() {
		var p Passage
		if err := rows.Scan(&p.ID, &p.Content, &p.Metadata, &p.CreatedAt); err != nil {
			return nil, err
		}
		result = append(result, p)
	}
	return result, rows.Err()
}

// UpsertEntity inserts or increments an entity's frequency count, updating embedding if provided.
func (s *Store) UpsertEntity(ctx context.Context, e Entity) error {
	s.mu.Lock()
	defer s.mu.Unlock()

	name := strings.TrimSpace(e.Name)
	if name == "" {
		return nil
	}

	var embBytes []byte
	if len(e.Embedding) > 0 {
		embBytes = Float32SliceToBytes(e.Embedding)
	}

	query := `
	INSERT INTO hr_entities (name, count, embedding)
	VALUES (?, COALESCE(?, 1), ?)
	ON CONFLICT(name) DO UPDATE SET
		count = hr_entities.count + COALESCE(excluded.count, 1),
		embedding = COALESCE(excluded.embedding, hr_entities.embedding);
	`
	count := e.Count
	if count <= 0 {
		count = 1
	}

	_, err := s.db.ExecContext(ctx, query, name, count, embBytes)
	return err
}

// UpsertEntities batch-upserts multiple entities.
func (s *Store) UpsertEntities(ctx context.Context, entities []Entity) error {
	s.mu.Lock()
	defer s.mu.Unlock()

	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()

	stmt, err := tx.PrepareContext(ctx, `
	INSERT INTO hr_entities (name, count, embedding)
	VALUES (?, COALESCE(?, 1), ?)
	ON CONFLICT(name) DO UPDATE SET
		count = hr_entities.count + COALESCE(excluded.count, 1),
		embedding = COALESCE(excluded.embedding, hr_entities.embedding);
	`)
	if err != nil {
		return err
	}
	defer stmt.Close()

	for _, e := range entities {
		name := strings.TrimSpace(e.Name)
		if name == "" {
			continue
		}
		var embBytes []byte
		if len(e.Embedding) > 0 {
			embBytes = Float32SliceToBytes(e.Embedding)
		}
		count := e.Count
		if count <= 0 {
			count = 1
		}
		if _, err := stmt.ExecContext(ctx, name, count, embBytes); err != nil {
			return err
		}
	}

	return tx.Commit()
}

// UpdateEntityEmbedding updates only the dense vector embedding for an existing entity.
func (s *Store) UpdateEntityEmbedding(ctx context.Context, name string, emb []float32) error {
	s.mu.Lock()
	defer s.mu.Unlock()

	name = strings.TrimSpace(name)
	if name == "" || len(emb) == 0 {
		return nil
	}
	embBytes := Float32SliceToBytes(emb)

	_, err := s.db.ExecContext(ctx, `
		UPDATE hr_entities
		SET embedding = ?
		WHERE name = ?;
	`, embBytes, name)
	return err
}

// GetEntity retrieves an entity by its normalized name.
func (s *Store) GetEntity(ctx context.Context, name string) (*Entity, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()

	row := s.db.QueryRowContext(ctx, `
		SELECT id, name, count, embedding
		FROM hr_entities
		WHERE name = ?;
	`, strings.TrimSpace(name))

	var e Entity
	var embBytes []byte
	if err := row.Scan(&e.ID, &e.Name, &e.Count, &embBytes); err != nil {
		if err == sql.ErrNoRows {
			return nil, nil
		}
		return nil, err
	}
	if len(embBytes) > 0 {
		e.Embedding = BytesToFloat32Slice(embBytes)
	}
	return &e, nil
}

// GetAllEntities retrieves all entities stored in the graph.
func (s *Store) GetAllEntities(ctx context.Context) ([]Entity, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()

	rows, err := s.db.QueryContext(ctx, `
		SELECT id, name, count, embedding
		FROM hr_entities
		ORDER BY count DESC;
	`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var result []Entity
	for rows.Next() {
		var e Entity
		var embBytes []byte
		if err := rows.Scan(&e.ID, &e.Name, &e.Count, &embBytes); err != nil {
			return nil, err
		}
		if len(embBytes) > 0 {
			e.Embedding = BytesToFloat32Slice(embBytes)
		}
		result = append(result, e)
	}
	return result, rows.Err()
}

// GetEntitiesWithEmbeddings returns all entities that have a valid non-empty embedding vector.
func (s *Store) GetEntitiesWithEmbeddings(ctx context.Context) ([]Entity, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()

	rows, err := s.db.QueryContext(ctx, `
		SELECT id, name, count, embedding
		FROM hr_entities
		WHERE embedding IS NOT NULL AND length(embedding) >= 4;
	`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var result []Entity
	for rows.Next() {
		var e Entity
		var embBytes []byte
		if err := rows.Scan(&e.ID, &e.Name, &e.Count, &embBytes); err != nil {
			return nil, err
		}
		e.Embedding = BytesToFloat32Slice(embBytes)
		result = append(result, e)
	}
	return result, rows.Err()
}

// AddEdge inserts or updates a relation edge between source and target entities.
func (s *Store) AddEdge(ctx context.Context, edge Edge) error {
	s.mu.Lock()
	defer s.mu.Unlock()

	src := strings.TrimSpace(edge.Source)
	tgt := strings.TrimSpace(edge.Target)
	rel := strings.TrimSpace(edge.Relation)
	if src == "" || tgt == "" || rel == "" {
		return nil
	}

	weight := edge.Weight
	if weight <= 0 {
		weight = 1.0
	}

	query := `
	INSERT INTO hr_edges (source, target, relation, weight)
	VALUES (?, ?, ?, ?)
	ON CONFLICT(source, target, relation) DO UPDATE SET
		weight = excluded.weight;
	`
	_, err := s.db.ExecContext(ctx, query, src, tgt, rel, weight)
	return err
}

// AddEdges batch-inserts multiple edges.
func (s *Store) AddEdges(ctx context.Context, edges []Edge) error {
	s.mu.Lock()
	defer s.mu.Unlock()

	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()

	stmt, err := tx.PrepareContext(ctx, `
	INSERT INTO hr_edges (source, target, relation, weight)
	VALUES (?, ?, ?, ?)
	ON CONFLICT(source, target, relation) DO UPDATE SET
		weight = excluded.weight;
	`)
	if err != nil {
		return err
	}
	defer stmt.Close()

	for _, edge := range edges {
		src := strings.TrimSpace(edge.Source)
		tgt := strings.TrimSpace(edge.Target)
		rel := strings.TrimSpace(edge.Relation)
		if src == "" || tgt == "" || rel == "" {
			continue
		}
		weight := edge.Weight
		if weight <= 0 {
			weight = 1.0
		}
		if _, err := stmt.ExecContext(ctx, src, tgt, rel, weight); err != nil {
			return err
		}
	}

	return tx.Commit()
}

// GetAllEdges retrieves all directed and synonymy edges in the graph.
func (s *Store) GetAllEdges(ctx context.Context) ([]Edge, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()

	rows, err := s.db.QueryContext(ctx, `
		SELECT id, source, target, relation, weight, created_at
		FROM hr_edges;
	`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var result []Edge
	for rows.Next() {
		var edge Edge
		if err := rows.Scan(&edge.ID, &edge.Source, &edge.Target, &edge.Relation, &edge.Weight, &edge.CreatedAt); err != nil {
			return nil, err
		}
		result = append(result, edge)
	}
	return result, rows.Err()
}

// GetEdgesForEntity retrieves all edges where the entity is either source or target.
func (s *Store) GetEdgesForEntity(ctx context.Context, entity string) ([]Edge, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()

	entity = strings.TrimSpace(entity)
	rows, err := s.db.QueryContext(ctx, `
		SELECT id, source, target, relation, weight, created_at
		FROM hr_edges
		WHERE source = ? OR target = ?;
	`, entity, entity)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var result []Edge
	for rows.Next() {
		var edge Edge
		if err := rows.Scan(&edge.ID, &edge.Source, &edge.Target, &edge.Relation, &edge.Weight, &edge.CreatedAt); err != nil {
			return nil, err
		}
		result = append(result, edge)
	}
	return result, rows.Err()
}

// LinkEntityPassage links an entity to a passage with a given weight.
func (s *Store) LinkEntityPassage(ctx context.Context, entityName, passageID string, weight float64) error {
	s.mu.Lock()
	defer s.mu.Unlock()

	entityName = strings.TrimSpace(entityName)
	passageID = strings.TrimSpace(passageID)
	if entityName == "" || passageID == "" {
		return nil
	}
	if weight <= 0 {
		weight = 1.0
	}

	query := `
	INSERT INTO hr_entity_passages (entity_name, passage_id, weight)
	VALUES (?, ?, ?)
	ON CONFLICT(entity_name, passage_id) DO UPDATE SET
		weight = hr_entity_passages.weight + excluded.weight;
	`
	_, err := s.db.ExecContext(ctx, query, entityName, passageID, weight)
	return err
}

// BatchLinkEntityPassages inserts multiple entity-passage connections in a transaction.
func (s *Store) BatchLinkEntityPassages(ctx context.Context, links []EntityPassage) error {
	s.mu.Lock()
	defer s.mu.Unlock()

	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()

	stmt, err := tx.PrepareContext(ctx, `
	INSERT INTO hr_entity_passages (entity_name, passage_id, weight)
	VALUES (?, ?, ?)
	ON CONFLICT(entity_name, passage_id) DO UPDATE SET
		weight = hr_entity_passages.weight + excluded.weight;
	`)
	if err != nil {
		return err
	}
	defer stmt.Close()

	for _, l := range links {
		ename := strings.TrimSpace(l.EntityName)
		pid := strings.TrimSpace(l.PassageID)
		if ename == "" || pid == "" {
			continue
		}
		weight := l.Weight
		if weight <= 0 {
			weight = 1.0
		}
		if _, err := stmt.ExecContext(ctx, ename, pid, weight); err != nil {
			return err
		}
	}

	return tx.Commit()
}

// GetPassagesForEntity returns all passage associations for a specific entity.
func (s *Store) GetPassagesForEntity(ctx context.Context, entityName string) ([]EntityPassage, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()

	rows, err := s.db.QueryContext(ctx, `
		SELECT entity_name, passage_id, weight
		FROM hr_entity_passages
		WHERE entity_name = ?;
	`, strings.TrimSpace(entityName))
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var result []EntityPassage
	for rows.Next() {
		var ep EntityPassage
		if err := rows.Scan(&ep.EntityName, &ep.PassageID, &ep.Weight); err != nil {
			return nil, err
		}
		result = append(result, ep)
	}
	return result, rows.Err()
}

// GetEntitiesForPassage returns all entity associations for a specific passage.
func (s *Store) GetEntitiesForPassage(ctx context.Context, passageID string) ([]EntityPassage, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()

	rows, err := s.db.QueryContext(ctx, `
		SELECT entity_name, passage_id, weight
		FROM hr_entity_passages
		WHERE passage_id = ?;
	`, strings.TrimSpace(passageID))
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var result []EntityPassage
	for rows.Next() {
		var ep EntityPassage
		if err := rows.Scan(&ep.EntityName, &ep.PassageID, &ep.Weight); err != nil {
			return nil, err
		}
		result = append(result, ep)
	}
	return result, rows.Err()
}

// GetAllEntityPassages returns all bipartite entity-passage associations.
func (s *Store) GetAllEntityPassages(ctx context.Context) ([]EntityPassage, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()

	rows, err := s.db.QueryContext(ctx, `
		SELECT entity_name, passage_id, weight
		FROM hr_entity_passages;
	`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var result []EntityPassage
	for rows.Next() {
		var ep EntityPassage
		if err := rows.Scan(&ep.EntityName, &ep.PassageID, &ep.Weight); err != nil {
			return nil, err
		}
		result = append(result, ep)
	}
	return result, rows.Err()
}
