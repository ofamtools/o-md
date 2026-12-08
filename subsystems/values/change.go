package values

import "time"

// Query describes a collection traversal; nil pagination means all matches.
type Query struct {
	Roots, Projects            []string
	ArchivedOnly, WithArchived bool
	Text                       string
}

// Change describes an atomic metadata transition. Record property names are data.
type Change struct {
	Operation, Ref, Destination string
	Properties                  map[string]any
	Rollback                    func() error
	Effects                     []Effect
}

// Effect is a schema-selected atomic filesystem transition.
type Effect struct {
	Operation, From, To string
	Content             []byte
	Modified            time.Time
}
