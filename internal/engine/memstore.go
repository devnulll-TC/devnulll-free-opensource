package engine

import (
	"context"
	"strconv"
	"sync"
)

// MemStore is an in-memory StateStore for tests and local single-process runs.
type MemStore struct {
	mu sync.Mutex
	m  map[string]UserState
}

func NewMemStore() *MemStore { return &MemStore{m: map[string]UserState{}} }

func (s *MemStore) Get(ctx context.Context, botID string, userID int64) (UserState, bool, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	st, ok := s.m[memKey(botID, userID)]
	if !ok {
		return UserState{}, false, nil
	}
	return cloneState(st), true, nil
}

func (s *MemStore) Set(ctx context.Context, botID string, userID int64, st UserState) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.m[memKey(botID, userID)] = cloneState(st)
	return nil
}

func cloneState(st UserState) UserState {
	cp := UserState{CurrentNodeID: st.CurrentNodeID, Vars: make(map[string]string, len(st.Vars))}
	for k, v := range st.Vars {
		cp.Vars[k] = v
	}
	return cp
}

func memKey(botID string, userID int64) string {
	return botID + ":" + strconv.FormatInt(userID, 10)
}
