package app

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"reflect"
	"slices"

	"learningwiki/internal/domain"
	"learningwiki/internal/sqlite"
)

type sessionInput struct {
	domain.Session
	New []domain.Concept `json:"new_concepts"`
}

type change struct {
	ID     string `json:"id,omitempty"`
	Action string `json:"action"`
}

type sessionResult struct {
	change
	Created []string `json:"created_concepts,omitempty"`
	Preview bool     `json:"dry_run,omitempty"`
	Fields  []string `json:"changed_fields,omitempty"`
}

func saveConcepts(ctx context.Context, tx *sqlite.Tx, items []domain.Concept, declare bool, now string) (domain.Graph, []change, error) {
	old, err := tx.Graph(ctx)
	if err != nil {
		return nil, nil, err
	}
	if len(items) == 0 {
		return old, nil, nil
	}
	next, err := old.Merge(items, declare)
	if err != nil {
		return nil, nil, err
	}
	var results []change
	for _, p := range items {
		c := next[p.ID]
		prev, exists := old[c.ID]
		action := "unchanged"
		if !reflect.DeepEqual(prev, c) {
			action = "updated"
			if !exists {
				action = "created"
				c.Created = now
			}
			c.Updated = now
			if err = tx.SaveConcept(ctx, c); err != nil {
				return nil, nil, err
			}
		}
		results = append(results, change{c.ID, action})
	}
	return next, results, nil
}

func saveSession(ctx context.Context, tx *sqlite.Tx, in sessionInput, dry bool, now string) (sessionResult, error) {
	r := sessionResult{Preview: dry}
	var old domain.Session
	var err error
	if in.ID != "" {
		old, err = tx.Session(ctx, in.ID)
		if err != nil {
			return r, err
		}
	}
	graph, changes, err := saveConcepts(ctx, tx, in.New, true, now)
	if err != nil {
		return r, err
	}
	for _, c := range changes {
		if c.Action == "created" {
			r.Created = append(r.Created, c.ID)
		}
	}
	next, err := old.Apply(in.Session, graph)
	if err != nil {
		return r, err
	}
	r.ID = old.ID
	if dry {
		r.Fields = changedFields(old, next)
	}
	if reflect.DeepEqual(old, next) {
		r.Action = "unchanged"
		return r, nil
	}
	r.Action = "updated"
	if in.ID == "" {
		var buf [12]byte
		rand.Read(buf[:])
		next.ID = "s-" + hex.EncodeToString(buf[:])
		if !dry {
			r.ID = next.ID
		}
		next.Created = now
		r.Action = "created"
	}
	next.Updated = now
	return r, tx.SaveSession(ctx, next)
}

func changedFields(before, after domain.Session) []string {
	fields := func(s domain.Session) map[string]any {
		raw, _ := json.Marshal(s)
		var obj map[string]any
		json.Unmarshal(raw, &obj)
		return obj
	}
	old := fields(before)
	var changes []string
	for k, v := range fields(after) {
		if !reflect.DeepEqual(old[k], v) {
			changes = append(changes, k)
		}
	}
	slices.Sort(changes)
	return changes
}
