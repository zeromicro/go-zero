package gogen

import (
	"encoding/json"
	"io"
	"slices"
)

type generationReport struct {
	Success     bool     `json:"success"`
	Created     []string `json:"created"`
	Regenerated []string `json:"regenerated"`
	Preserved   []string `json:"preserved"`
	Error       string   `json:"error,omitempty"`
}

func (r *generationReport) write(w io.Writer, err error) error {
	r.Success = err == nil
	if err != nil {
		r.Error = err.Error()
	}
	slices.Sort(r.Created)
	slices.Sort(r.Regenerated)
	slices.Sort(r.Preserved)
	return json.NewEncoder(w).Encode(r)
}
