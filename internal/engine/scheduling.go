package engine

import (
	"encoding/json"
	"errors"
	"strings"

	"github.com/jackc/pgx/v5"
)

type scanner interface{ Scan(...any) error }

func isNoRows(err error) bool { return errors.Is(err, pgx.ErrNoRows) }

// Progress counts a record's linked work: done and total.
type Progress struct {
	Done  int `json:"done"`
	Total int `json:"total"`
}

func jsonOrNil(v any) any {
	if r, ok := v.(*Recurrence); ok && r == nil {
		return nil
	}
	b, _ := json.Marshal(v)
	return b
}

func trimTitleNotes(title, notes string) (string, string, error) {
	title = strings.TrimSpace(title)
	if title == "" || len(title) > 200 {
		return title, notes, invalid("title must be 1-200 characters")
	}
	if len(notes) > 2000 {
		return title, notes, invalid("notes must be at most 2000 characters")
	}
	return title, notes, nil
}
