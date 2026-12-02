package engine_test

import (
	"context"
	"encoding/json"
	"os"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/realnighthawk/life-engine/internal/engine"
	"github.com/realnighthawk/life-engine/internal/store/postgres"
)

func integrationService(t *testing.T) *engine.Service {
	t.Helper()
	s, _ := integrationEnv(t)
	return s
}

// integrationEnv also returns the pool, for tests that must move time (set a due instant in the past).
func integrationEnv(t *testing.T) (*engine.Service, *pgxpool.Pool) {
	t.Helper()
	url := os.Getenv("TEST_DATABASE_URL")
	if url == "" {
		t.Skip("TEST_DATABASE_URL is not set")
	}
	pool, e := pgxpool.New(context.Background(), url)
	if e != nil {
		t.Fatal(e)
	}
	t.Cleanup(pool.Close)
	if e = postgres.Migrate(context.Background(), pool); e != nil {
		t.Fatal(e)
	}
	// One person per database, so tests start from an empty one.
	if _, e = pool.Exec(context.Background(), "TRUNCATE life.requests, life.changes, life.acked_events, life.links, life.activities, life.states, life.decisions, life.commitments, life.intentions, life.tasks, life.artifacts"); e != nil {
		t.Fatal(e)
	}
	if _, e = pool.Exec(context.Background(), "UPDATE life.settings SET time_zone='UTC',work_start='09:00',work_end='17:00',version=1"); e != nil {
		t.Fatal(e)
	}
	return engine.New(pool), pool
}

func execute[T any](t *testing.T, s *engine.Service, name string, body any) T {
	t.Helper()
	raw, _ := json.Marshal(body)
	response, e := s.Execute(context.Background(), name, raw)
	if e != nil {
		t.Fatalf("%s: %v", name, engine.PublicError(e))
	}
	var v T
	if e = json.Unmarshal(response, &v); e != nil {
		t.Fatal(e)
	}
	return v
}

func errorCode(t *testing.T, s *engine.Service, name string, body any, code string) {
	t.Helper()
	raw, _ := json.Marshal(body)
	_, e := s.Execute(context.Background(), name, raw)
	if e == nil || engine.PublicError(e).Code != code {
		t.Fatalf("%s: wanted %s, got %v", name, code, e)
	}
}

func key() string { return uuid.NewString() }

func ts(d time.Duration) string { return time.Now().Add(d).UTC().Format(time.RFC3339) }

func TestIntentionLifecycleAndProgressAreDerived(t *testing.T) {
	s := integrationService(t)
	g := execute[engine.Intention](t, s, "intentions_create", map[string]any{"idempotency_key": key(), "title": "  Lisbon trip ", "ends_on": "2026-06-10", "notes": "take the coolers"})
	if g.Title != "Lisbon trip" || g.EndsOn == nil || *g.EndsOn != "2026-06-10" || g.Progress.Total != 0 {
		t.Fatalf("created: %+v", g)
	}
	link := func(kind, recordID string) {
		execute[engine.RecordLink](t, s, "links_set", map[string]any{"idempotency_key": key(), "from_kind": kind, "from_id": recordID,
			"relation": "serves", "to_kind": "intention", "to_id": g.ID})
	}
	t1 := execute[engine.Task](t, s, "tasks_create", map[string]any{"idempotency_key": key(), "title": "Renew passport", "at": ts(48 * time.Hour)})
	t2 := execute[engine.Task](t, s, "tasks_create", map[string]any{"idempotency_key": key(), "title": "Book flights", "at": ts(24 * time.Hour)})
	link("task", t1.ID)
	link("task", t2.ID)

	got := execute[engine.Intention](t, s, "intentions_get", map[string]any{"id": g.ID})
	if got.Progress.Done != 0 || got.Progress.Total != 2 {
		t.Fatalf("progress: %+v", got.Progress)
	}
	execute[engine.Task](t, s, "tasks_complete", map[string]any{"idempotency_key": key(), "id": t1.ID, "expected_version": 1})
	got = execute[engine.Intention](t, s, "intentions_get", map[string]any{"id": g.ID})
	if got.Progress.Done != 1 || got.Progress.Total != 2 {
		t.Fatalf("progress after completing: %+v", got.Progress)
	}

	// Archiving keeps what is linked; restoring brings the whole back.
	arch := execute[engine.Intention](t, s, "intentions_archive", map[string]any{"idempotency_key": key(), "id": g.ID, "expected_version": 1})
	if arch.DeletedAt == nil {
		t.Fatal("not archived")
	}
	execute[engine.Intention](t, s, "intentions_restore", map[string]any{"idempotency_key": key(), "id": g.ID, "expected_version": 2})
	errorCode(t, s, "intentions_update", map[string]any{"idempotency_key": key(), "id": g.ID, "expected_version": 1, "title": "x"}, "conflict")
}

func TestTaskLifecycle(t *testing.T) {
	s := integrationService(t)
	due := ts(2 * time.Hour)
	task := execute[engine.Task](t, s, "tasks_create", map[string]any{"idempotency_key": key(), "title": "  Pay rent ", "at": due})
	if task.Title != "Pay rent" || task.Version != 1 || task.At.Location() != time.UTC {
		t.Fatalf("created: %+v", task)
	}
	// Retrying a write with the same key replays; a different input under that key conflicts.
	k := key()
	in := map[string]any{"idempotency_key": k, "title": "Call mum"}
	a := execute[engine.Task](t, s, "tasks_create", in)
	b := execute[engine.Task](t, s, "tasks_create", in)
	if a.ID != b.ID {
		t.Fatal("replay created a second record")
	}
	errorCode(t, s, "tasks_create", map[string]any{"idempotency_key": k, "title": "Different"}, "conflict")
	errorCode(t, s, "tasks_create", map[string]any{"title": "no key"}, "invalid_input")

	// Edits are versioned.
	upd := execute[engine.Task](t, s, "tasks_update", map[string]any{"idempotency_key": key(), "id": task.ID, "expected_version": 1, "title": "Pay the rent", "at": due})
	if upd.Version != 2 || upd.Title != "Pay the rent" {
		t.Fatalf("updated: %+v", upd)
	}
	errorCode(t, s, "tasks_update", map[string]any{"idempotency_key": key(), "id": task.ID, "expected_version": 1, "title": "x"}, "conflict")

	// A one-off is finished once.
	done := execute[engine.Task](t, s, "tasks_complete", map[string]any{"idempotency_key": key(), "id": task.ID, "expected_version": 2})
	if done.DoneAt == nil {
		t.Fatalf("completed: %+v", done)
	}
	errorCode(t, s, "tasks_complete", map[string]any{"idempotency_key": key(), "id": task.ID, "expected_version": 3}, "conflict")
	// Done can be taken back; reopening what is open is refused.
	reopened := execute[engine.Task](t, s, "tasks_complete", map[string]any{"idempotency_key": key(), "id": task.ID, "expected_version": 3, "done": false})
	if reopened.DoneAt != nil || reopened.Version != 4 {
		t.Fatalf("reopened: %+v", reopened)
	}
	errorCode(t, s, "tasks_complete", map[string]any{"idempotency_key": key(), "id": task.ID, "expected_version": 4, "done": false}, "conflict")
	execute[engine.Task](t, s, "tasks_complete", map[string]any{"idempotency_key": key(), "id": task.ID, "expected_version": 4})

	// Lists default to open and exclude deleted; delete and restore round trip.
	if open := execute[engine.Page[engine.Task]](t, s, "tasks_list", map[string]any{}); open.Total != 1 { // Call mum; Pay rent is done
		t.Fatalf("open total %d", open.Total)
	}
	if all := execute[engine.Page[engine.Task]](t, s, "tasks_list", map[string]any{"status": "done"}); all.Total != 1 {
		t.Fatalf("done total %d", all.Total)
	}
	execute[engine.Task](t, s, "tasks_delete", map[string]any{"idempotency_key": key(), "id": a.ID, "expected_version": 1})
	if got := execute[engine.Page[engine.Task]](t, s, "tasks_list", map[string]any{}); got.Total != 0 {
		t.Fatalf("deleted still listed: %d", got.Total)
	}
	execute[engine.Task](t, s, "tasks_restore", map[string]any{"idempotency_key": key(), "id": a.ID, "expected_version": 2})
	if got := execute[engine.Page[engine.Task]](t, s, "tasks_list", map[string]any{"search": "mum"}); got.Total != 1 {
		t.Fatalf("search: %d", got.Total)
	}
	h := execute[engine.Page[engine.Change]](t, s, "history_list", map[string]any{"entity_type": "task", "id": task.ID})
	if h.Total != 5 || h.Items[0].Operation != "tasks_complete" {
		t.Fatalf("history: total %d first %s", h.Total, h.Items[0].Operation)
	}
}

func TestValidation(t *testing.T) {
	s := integrationService(t)
	for name, c := range map[string]struct {
		op   string
		body map[string]any
	}{
		"empty title":      {"tasks_create", map[string]any{"idempotency_key": key(), "title": "   "}},
		"bad time":         {"tasks_create", map[string]any{"idempotency_key": key(), "title": "x", "at": "tomorrow"}},
		"unknown property": {"tasks_create", map[string]any{"idempotency_key": key(), "title": "x", "color": "red"}},
	} {
		raw, _ := json.Marshal(c.body)
		if _, e := s.Execute(context.Background(), c.op, raw); e == nil || engine.PublicError(e).Code != "invalid_input" {
			t.Errorf("%s: want invalid_input, got %v", name, e)
		}
	}
	errorCode(t, s, "tasks_get", map[string]any{"id": uuid.NewString()}, "not_found")
	errorCode(t, s, "nope", map[string]any{}, "not_found")
}

func mustUnmarshal(t *testing.T, raw []byte, v any) {
	t.Helper()
	if err := json.Unmarshal(raw, v); err != nil {
		t.Fatal(err)
	}
}
