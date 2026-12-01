package domain

import (
	"encoding/json"
	"strings"
	"time"
)

type Project struct {
	ID         string    `json:"id"`
	Name       string    `json:"name"`
	IsSelected bool      `json:"is_selected"`
	Path       string    `json:"path"`
	UpdatedAt  time.Time `json:"updated_at"`
	CreatedAt  time.Time `json:"created_at"`
}

// Update applies non-empty name/path changes and refreshes UpdatedAt in UTC.
func (p *Project) Update(name, path string) {
	if trimmed := strings.TrimSpace(name); trimmed != "" {
		p.Name = trimmed
	}
	if trimmed := strings.TrimSpace(path); trimmed != "" {
		p.Path = trimmed
	}
	p.UpdatedAt = time.Now().UTC()
}

type Collection struct {
	ID           string    `json:"id"`
	ProjectID    string    `json:"project_id"`
	Name         string    `json:"name"`
	IsSelected   bool      `json:"is_selected"`
	Path         string    `json:"path"`
	TestSuiteID  string    `json:"testsuite_id"`
	UpdatedAt    time.Time `json:"updated_at"`
	CreatedAt    time.Time `json:"created_at"`
}

// Update applies non-empty name/path changes and refreshes UpdatedAt in UTC.
func (c *Collection) Update(name, path string) {
	if trimmed := strings.TrimSpace(name); trimmed != "" {
		c.Name = trimmed
	}
	if trimmed := strings.TrimSpace(path); trimmed != "" {
		c.Path = trimmed
	}
	c.UpdatedAt = time.Now().UTC()
}

type CollectionHistory struct {
	ID           string          `json:"id"`
	CollectionID string          `json:"collection_id"`
	RequestID    string          `json:"request_id"`
	Operation    string          `json:"operation"`
	Field        string          `json:"field"`
	OldValue     json.RawMessage `json:"old_value"`
	NewValue     json.RawMessage `json:"new_value"`
	OldHash      string          `json:"old_hash"`
	NewHash      string          `json:"new_hash"`
	FilePath     string          `json:"file_path"`
	Line         int             `json:"line"`
	CreatedAt    time.Time       `json:"created_at"`
}
