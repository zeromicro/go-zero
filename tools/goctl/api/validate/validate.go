package validate

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"

	"github.com/gookit/color"
	"github.com/spf13/cobra"
	"github.com/zeromicro/go-zero/tools/goctl/api/parser"
	"github.com/zeromicro/go-zero/tools/goctl/api/spec"
	"github.com/zeromicro/go-zero/tools/goctl/pkg/env"
	"github.com/zeromicro/go-zero/tools/goctl/pkg/parser/api/token"
)

// VarStringAPI describes an API.
var VarStringAPI string

type diagnostic struct {
	Code    string `json:"code"`
	File    string `json:"file,omitempty"`
	Line    int    `json:"line,omitempty"`
	Column  int    `json:"column,omitempty"`
	Message string `json:"message"`
}

type result struct {
	Valid       bool         `json:"valid"`
	Diagnostics []diagnostic `json:"diagnostics"`
}

// GoValidateApi checks the API specification and reports validation errors.
func GoValidateApi(cmd *cobra.Command, _ []string) error {
	asJSON, _ := cmd.Flags().GetBool("json")
	filename := VarStringAPI
	if asJSON && filename != "" {
		if abs, err := filepath.Abs(filename); err == nil {
			filename = abs
		}
	}
	err := validate(filename, asJSON)
	if !asJSON {
		if err == nil {
			fmt.Fprintln(cmd.OutOrStdout(), color.Green.Render("api format ok"))
		}
		return err
	}
	cmd.SilenceUsage = true
	report := result{Valid: err == nil, Diagnostics: []diagnostic{}}
	if err != nil {
		report.add(filename, err)
	}
	if writeErr := json.NewEncoder(cmd.OutOrStdout()).Encode(report); writeErr != nil {
		return writeErr
	}
	// The report already contains the validation errors.
	cmd.SilenceErrors = true
	return err
}

func validate(filename string, quiet bool) error {
	if filename == "" {
		return errors.New("missing -api")
	}
	var api *spec.ApiSpec
	var err error
	if quiet && !env.UseExperimental() {
		// The legacy file parser prints debug output on syntax errors.
		data, readErr := os.ReadFile(filename)
		if readErr != nil {
			return readErr
		}
		api, err = parser.ParseContent(string(data), filename)
	} else {
		api, err = parser.Parse(filename)
	}
	if err != nil {
		return err
	}
	return api.Validate()
}

func (r *result) add(filename string, err error) {
	if group, ok := err.(interface{ Unwrap() []error }); ok {
		for _, item := range group.Unwrap() {
			r.add(filename, item)
		}
		return
	}
	d := diagnostic{Code: "validation", File: filename, Message: err.Error()}
	var issue *token.Diagnostic
	switch {
	case errors.As(err, &issue):
		d.Code = issue.Code
		d.File = issue.Pos.Filename
		d.Line = issue.Pos.Line
		d.Column = issue.Pos.Column
	case errors.Is(err, spec.ErrMissingService):
		d.Code = "missing_service"
	case filename == "" || errors.Is(err, os.ErrNotExist):
		d.Code = "input"
	}
	r.Diagnostics = append(r.Diagnostics, d)
}
