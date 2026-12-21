package mongo

import (
	"errors"
	"path/filepath"
	"strings"

	"github.com/spf13/cobra"
	"github.com/zeromicro/go-zero/tools/goctl/config"
	"github.com/zeromicro/go-zero/tools/goctl/internal/genreport"
	"github.com/zeromicro/go-zero/tools/goctl/model/internal/templates"
	"github.com/zeromicro/go-zero/tools/goctl/model/mongo/generate"
	"github.com/zeromicro/go-zero/tools/goctl/util/pathx"
)

var (
	// VarStringSliceType describes a golang data structure name for mongo.
	VarStringSliceType []string
	// VarStringDir describes an output directory.
	VarStringDir string
	// VarBoolCache describes whether cache is enabled.
	VarBoolCache bool
	// VarStringPrefix string describes the prefix for the cache key.
	VarStringPrefix string
	// VarBoolEasy  describes whether to generate Collection Name in the code for easy declare.
	VarBoolEasy bool
	// VarStringStyle describes the style.
	VarStringStyle string
	// VarStringHome describes the goctl home.
	VarStringHome string
	// VarStringRemote describes the remote git repository.
	VarStringRemote string
	// VarStringBranch describes the git branch.
	VarStringBranch string
)

// Action provides the entry for goctl mongo code generation.
func Action(cmd *cobra.Command, _ []string) error {
	if cmd != nil {
		if asJSON, _ := cmd.Flags().GetBool("json"); asJSON {
			report := genreport.New()
			err := generateMongo(func(path string, existed, written bool) {
				report.Record(filepath.Base(path), existed, written)
			})
			return report.Finish(cmd, err)
		}
	}
	return generateMongo(nil)
}

func generateMongo(onSave func(string, bool, bool)) error {
	tp := VarStringSliceType
	c := VarBoolCache
	p := VarStringPrefix
	easy := VarBoolEasy
	o := strings.TrimSpace(VarStringDir)
	s := VarStringStyle
	if err := templates.Prepare(VarStringHome, VarStringRemote, VarStringBranch); err != nil {
		return err
	}

	if len(tp) == 0 {
		return errors.New("missing type")
	}

	cfg, err := config.NewConfig(s)
	if err != nil {
		return err
	}

	a, err := filepath.Abs(o)
	if err != nil {
		return err
	}

	if err = pathx.MkdirIfNotExist(a); err != nil {
		return err
	}

	return generate.Do(&generate.Context{
		Types:  tp,
		Cache:  c,
		Prefix: p,
		Easy:   easy,
		Output: a,
		Cfg:    cfg,
		OnSave: onSave,
	})
}
