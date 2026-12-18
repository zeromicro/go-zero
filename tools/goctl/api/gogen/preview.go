package gogen

import (
	"encoding/json"
	"fmt"
	"io"
	"os"
	"path"
	"slices"
	"strings"
)

type fileAction struct {
	File   string `json:"file"`
	Action string `json:"action"`
}

type preview struct {
	Changes []fileAction `json:"changes"`
}

func (p *preview) record(dir string, c fileGenConfig) error {
	name := path.Join(c.subdir, c.filename)
	info, err := os.Lstat(path.Join(dir, name))
	action := "create"
	switch {
	case os.IsNotExist(err):
	case err != nil:
		return err
	case info.IsDir():
		return fmt.Errorf("%s is a directory", name)
	case c.overwrite:
		action = "overwrite"
	default:
		action = "preserve"
	}
	p.Changes = append(p.Changes, fileAction{File: name, Action: action})
	return nil
}

func (p *preview) write(w io.Writer, asJSON bool) error {
	slices.SortFunc(p.Changes, func(a, b fileAction) int {
		return strings.Compare(a.File, b.File)
	})
	if asJSON {
		return json.NewEncoder(w).Encode(p)
	}
	for _, change := range p.Changes {
		if _, err := fmt.Fprintf(w, "%s\t%s\n", change.Action, change.File); err != nil {
			return err
		}
	}
	return nil
}
