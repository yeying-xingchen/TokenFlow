package redissession

import "context"

// Take reads a session and atomically marks it consumed.
func (s *Store) Take(ctx context.Context, id string, dest any) (bool, error) {
	found, err := s.Get(ctx, id, dest)
	if err != nil || !found {
		return found, err
	}
	return s.TryConsume(ctx, id)
}
