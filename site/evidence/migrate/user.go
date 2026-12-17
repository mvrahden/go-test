// Package user stores users, tested by a testify suite the recorder migrates.
package user

import "errors"

// ErrNotFound reports an unknown id.
var ErrNotFound = errors.New("user not found")

// Store holds names by id.
type Store struct{ names map[string]string }

// NewStore returns an empty store.
func NewStore() *Store { return &Store{names: map[string]string{}} }

// Add stores a name.
func (s *Store) Add(id, name string) { s.names[id] = name }

// Find returns the name stored under id.
func (s *Store) Find(id string) (string, error) {
	if name, ok := s.names[id]; ok {
		return name, nil
	}
	return "", ErrNotFound
}
