package store

// CacheHealth is inspected on the already-open connection. These queries never
// create a cache, migrate a schema, trigger ingestion or remove cached data.
type CacheHealth struct {
	Schema         int `json:"schema"`
	ExpectedSchema int `json:"expectedSchema"`
	Files          int `json:"files"`
}

func (s *Store) Health() (CacheHealth, error) {
	out := CacheHealth{ExpectedSchema: schemaVersion}
	if err := s.db.QueryRow("PRAGMA user_version").Scan(&out.Schema); err != nil {
		return out, err
	}
	if err := s.db.QueryRow("SELECT COUNT(*) FROM files").Scan(&out.Files); err != nil {
		return out, err
	}
	return out, nil
}
