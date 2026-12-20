// Package genreport formats file operations for goctl generation commands.
package genreport

import (
	"encoding/json"
	"slices"

	"github.com/spf13/cobra"
)

// Report describes completed file operations for one generation run.
type Report struct {
	Success     bool     `json:"success"`
	Created     []string `json:"created"`
	Regenerated []string `json:"regenerated"`
	Preserved   []string `json:"preserved"`
	Error       string   `json:"error,omitempty"`
}

// New initializes empty lists so they always encode as arrays.
func New() *Report {
	return &Report{Created: []string{}, Regenerated: []string{}, Preserved: []string{}}
}

// Finish writes one JSON result and keeps generation errors visible to the caller.
func (r *Report) Finish(cmd *cobra.Command, err error) error {
	cmd.SilenceUsage = true
	r.Success = err == nil
	if err != nil {
		r.Error = err.Error()
	}
	slices.Sort(r.Created)
	slices.Sort(r.Regenerated)
	slices.Sort(r.Preserved)
	if writeErr := json.NewEncoder(cmd.OutOrStdout()).Encode(r); writeErr != nil {
		return writeErr
	}
	cmd.SilenceErrors = true
	return err
}
