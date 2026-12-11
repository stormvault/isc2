package data

import (
	"encoding/json"
	"fmt"
	"io/fs"
	"path"
	"sort"
	"strings"

	"isc2prep/internal/model"
)

// CanonicalExamOrder defines the standard presentation order for ISC2 certifications.
var CanonicalExamOrder = []string{"cissp", "ccsp", "csslp", "sscp"}

// Registry stores validated ISC2 exams and provides canonical lookup helpers.
type Registry struct {
	exams []*model.Exam
	byID  map[string]*model.Exam
}

// NewRegistry constructs a Registry from a slice of exams in canonical order.
func NewRegistry(exams []*model.Exam) (*Registry, error) {
	byID := make(map[string]*model.Exam, len(exams))
	for _, ex := range exams {
		if err := ex.Validate(); err != nil {
			return nil, err
		}
		key := strings.ToLower(strings.TrimSpace(ex.ID))
		if _, dup := byID[key]; dup {
			return nil, fmt.Errorf("duplicate exam id %q", key)
		}
		byID[key] = ex
	}

	orderIdx := make(map[string]int, len(CanonicalExamOrder))
	for i, id := range CanonicalExamOrder {
		orderIdx[id] = i
	}

	ordered := make([]*model.Exam, 0, len(exams))
	ordered = append(ordered, exams...)
	sort.SliceStable(ordered, func(i, j int) bool {
		ki := strings.ToLower(ordered[i].ID)
		kj := strings.ToLower(ordered[j].ID)
		oi, oki := orderIdx[ki]
		oj, okj := orderIdx[kj]
		if oki && okj {
			return oi < oj
		}
		if oki {
			return true
		}
		if okj {
			return false
		}
		return ki < kj
	})

	return &Registry{
		exams: ordered,
		byID:  byID,
	}, nil
}

// LoadFromFS reads and validates all *.json exam datasets from fsys.
func LoadFromFS(fsys fs.FS) (*Registry, error) {
	entries, err := fs.ReadDir(fsys, ".")
	if err != nil {
		return nil, fmt.Errorf("read embedded exam directory: %w", err)
	}

	var exams []*model.Exam
	for _, entry := range entries {
		if entry.IsDir() || !strings.HasSuffix(strings.ToLower(entry.Name()), ".json") {
			continue
		}
		raw, err := fs.ReadFile(fsys, path.Join(".", entry.Name()))
		if err != nil {
			return nil, fmt.Errorf("read exam file %s: %w", entry.Name(), err)
		}
		var ex model.Exam
		if err := json.Unmarshal(raw, &ex); err != nil {
			return nil, fmt.Errorf("parse exam file %s: %w", entry.Name(), err)
		}
		exams = append(exams, &ex)
	}

	if len(exams) == 0 {
		return nil, fmt.Errorf("no exam JSON files found")
	}
	return NewRegistry(exams)
}

// All returns all registered exams in canonical order (CISSP, CCSP, CSSLP, SSCP).
func (r *Registry) All() []*model.Exam {
	if r == nil {
		return nil
	}
	out := make([]*model.Exam, len(r.exams))
	copy(out, r.exams)
	return out
}

// Get returns the exam matching id (case-insensitive).
func (r *Registry) Get(id string) (*model.Exam, bool) {
	if r == nil {
		return nil, false
	}
	ex, ok := r.byID[strings.ToLower(strings.TrimSpace(id))]
	return ex, ok
}

// IDs returns all registered exam IDs in canonical order.
func (r *Registry) IDs() []string {
	if r == nil {
		return nil
	}
	out := make([]string, len(r.exams))
	for i, ex := range r.exams {
		out[i] = ex.ID
	}
	return out
}

// IsCSSPTypo reports whether the user passed the common "cssp" non-existent ISC2 acronym.
func IsCSSPTypo(raw string) bool {
	return strings.EqualFold(strings.TrimSpace(raw), "cssp")
}
