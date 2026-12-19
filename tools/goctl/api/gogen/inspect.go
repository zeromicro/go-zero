package gogen

import (
	"cmp"
	"encoding/json"
	"fmt"
	"path"
	"path/filepath"
	"slices"
	"strings"
	"text/tabwriter"

	"github.com/spf13/cobra"
	"github.com/zeromicro/go-zero/tools/goctl/api/spec"
	"github.com/zeromicro/go-zero/tools/goctl/util/format"
)

type inspection struct {
	Service string      `json:"service"`
	Routes  []routeInfo `json:"routes"`
}

type routeInfo struct {
	Source      spec.RouteSource `json:"source"`
	Method      string           `json:"method"`
	Path        string           `json:"path"`
	Group       string           `json:"group"`
	Handler     string           `json:"handler"`
	Request     string           `json:"request"`
	Response    string           `json:"response"`
	Middleware  []string         `json:"middleware"`
	HandlerFile string           `json:"handlerFile"`
	LogicFile   string           `json:"logicFile"`
}

type typeInfo struct {
	Name   string      `json:"name"`
	Fields []fieldInfo `json:"fields"`
}

type fieldInfo struct {
	Name string `json:"name"`
	Type string `json:"type"`
	Tag  string `json:"tag"`
}

// InspectCommand lists routes and their expected Go files or the fields of one type.
func InspectCommand(cmd *cobra.Command, _ []string) error {
	flags := cmd.Flags()
	filename, _ := flags.GetString("api")
	style, _ := flags.GetString("style")
	asJSON, _ := flags.GetBool("json")
	out := cmd.OutOrStdout()
	if flags.Changed("type") {
		name, _ := flags.GetString("type")
		report, err := inspectType(filename, name)
		if asJSON {
			return writeInspectionJSON(cmd, report, err)
		}
		if err != nil {
			return err
		}
		w := tabwriter.NewWriter(out, 0, 0, 2, ' ', 0)
		fmt.Fprintln(w, "FIELD\tTYPE\tTAG")
		for _, f := range report.Fields {
			fmt.Fprintf(w, "%s\t%s\t%s\n", f.Name, f.Type, f.Tag)
		}
		return w.Flush()
	}

	report, err := inspectAPI(filename, style)
	if asJSON {
		return writeInspectionJSON(cmd, report, err)
	}
	if err != nil {
		return err
	}
	w := tabwriter.NewWriter(out, 0, 0, 2, ' ', 0)
	fmt.Fprintln(w, "METHOD\tPATH\tHANDLER FILE\tLOGIC FILE")
	for _, r := range report.Routes {
		fmt.Fprintf(w, "%s\t%s\t%s\t%s\n", r.Method, r.Path, r.HandlerFile, r.LogicFile)
	}
	return w.Flush()
}

func writeInspectionJSON(cmd *cobra.Command, report any, err error) error {
	out := cmd.OutOrStdout()
	if err == nil {
		return json.NewEncoder(out).Encode(report)
	}
	cmd.SilenceUsage = true
	if writeErr := json.NewEncoder(out).Encode(map[string]string{"error": err.Error()}); writeErr != nil {
		return writeErr
	}
	cmd.SilenceErrors = true
	return err
}

func inspectType(filename, name string) (*typeInfo, error) {
	if name == "" {
		return nil, fmt.Errorf("missing type name")
	}
	api, err := parseAPI(filename, true)
	if err != nil {
		return nil, err
	}
	for _, t := range api.Types {
		decl, ok := t.(spec.DefineStruct)
		if !ok || decl.Name() != name {
			continue
		}
		fields := make([]fieldInfo, 0, len(decl.Members))
		for _, m := range decl.Members {
			fields = append(fields, fieldInfo{
				Name: m.Name,
				Type: m.Type.Name(),
				Tag:  strings.Trim(m.Tag, "`"),
			})
		}
		return &typeInfo{Name: name, Fields: fields}, nil
	}
	return nil, fmt.Errorf("type %q not found", name)
}

func inspectAPI(filename, style string) (*inspection, error) {
	// Give both parsers the same absolute base for resolving imports.
	if filename != "" {
		abs, err := filepath.Abs(filename)
		if err != nil {
			return nil, err
		}
		filename = abs
	}
	api, cfg, err := loadAPI(filename, style, true)
	if err != nil {
		return nil, err
	}
	result := &inspection{Service: api.Service.Name, Routes: []routeInfo{}}
	for _, g := range api.Service.Groups {
		middleware := []string{}
		for m := range strings.SplitSeq(g.GetAnnotation("middleware"), ",") {
			if name := strings.TrimSpace(m); name != "" {
				middleware = append(middleware, name)
			}
		}
		for _, r := range g.Routes {
			dir := getHandlerFolderPath(g, r)
			_, handler, err := handlerFileName(cfg.NamingFormat, dir, r)
			if err != nil {
				return nil, err
			}
			logic, err := format.FileNamingFormat(cfg.NamingFormat, getLogicName(r))
			if err != nil {
				return nil, err
			}
			result.Routes = append(result.Routes, routeInfo{
				Source:      r.Source,
				Method:      strings.ToUpper(r.Method),
				Path:        spec.JoinRoutePath(g.GetAnnotation(spec.RoutePrefixKey), r.Path),
				Group:       routeGroup(g, r),
				Handler:     r.Handler,
				Request:     r.RequestTypeName(),
				Response:    r.ResponseTypeName(),
				Middleware:  middleware,
				HandlerFile: path.Join(dir, handler+".go"),
				LogicFile:   path.Join(getLogicFolderPath(g, r), logic+".go"),
			})
		}
	}
	slices.SortFunc(result.Routes, func(a, b routeInfo) int {
		return cmp.Or(strings.Compare(a.Path, b.Path), strings.Compare(a.Method, b.Method))
	})
	return result, nil
}
