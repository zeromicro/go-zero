package gogen

import (
	"cmp"
	"encoding/json"
	"errors"
	"fmt"
	"path"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"text/tabwriter"

	"github.com/spf13/cobra"
	"github.com/zeromicro/go-zero/tools/goctl/api/spec"
	"github.com/zeromicro/go-zero/tools/goctl/util/format"
)

type inspection struct {
	Service string                 `json:"service"`
	Routes  []routeInfo            `json:"routes"`
	Types   map[string][]fieldInfo `json:"types,omitzero"`
}

type fieldInfo struct {
	Name   string      `json:"name"`
	Type   string      `json:"type"`
	JSON   string      `json:"json,omitempty"`
	Fields []fieldInfo `json:"fields,omitempty"`
}

type routeInfo struct {
	Source        spec.RouteSource `json:"source"`
	Method        string           `json:"method"`
	Path          string           `json:"path"`
	Group         string           `json:"group"`
	Handler       string           `json:"handler"`
	Request       string           `json:"request"`
	Response      string           `json:"response"`
	Middleware    []string         `json:"middleware"`
	JWT           string           `json:"jwt,omitempty"`
	JWTTransition string           `json:"jwtTransition,omitempty"`
	Signature     bool             `json:"signature,omitempty"`
	SSE           bool             `json:"sse,omitempty"`
	HandlerFile   string           `json:"handlerFile"`
	LogicFile     string           `json:"logicFile"`
}

// InspectCommand lists routes and the Go files that api go would generate.
func InspectCommand(cmd *cobra.Command, _ []string) error {
	flags := cmd.Flags()
	filename, _ := flags.GetString("api")
	style, _ := flags.GetString("style")
	asJSON, _ := flags.GetBool("json")
	withTypes, _ := flags.GetBool("types")
	if withTypes && !asJSON {
		return errors.New("--types requires --json")
	}
	report, err := inspectAPI(filename, style, withTypes)
	out := cmd.OutOrStdout()
	if asJSON {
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

func inspectAPI(filename, style string, withTypes bool) (*inspection, error) {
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
	if withTypes {
		result.Types = make(map[string][]fieldInfo, len(api.Types))
		for _, tp := range api.Types {
			if st, ok := tp.(spec.DefineStruct); ok {
				result.Types[st.Name()] = inspectFields(st.Members)
			}
		}
	}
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
				Source:        r.Source,
				Method:        strings.ToUpper(r.Method),
				Path:          spec.JoinRoutePath(g.GetAnnotation(spec.RoutePrefixKey), r.Path),
				Group:         routeGroup(g, r),
				Handler:       r.Handler,
				Request:       r.RequestTypeName(),
				Response:      r.ResponseTypeName(),
				Middleware:    middleware,
				JWT:           g.GetAnnotation("jwt"),
				JWTTransition: g.GetAnnotation(jwtTransKey),
				Signature:     g.GetAnnotation("signature") == "true",
				SSE:           g.GetAnnotation("sse") == "true",
				HandlerFile:   path.Join(dir, handler+".go"),
				LogicFile:     path.Join(getLogicFolderPath(g, r), logic+".go"),
			})
		}
	}
	slices.SortFunc(result.Routes, func(a, b routeInfo) int {
		return cmp.Or(strings.Compare(a.Path, b.Path), strings.Compare(a.Method, b.Method))
	})
	return result, nil
}

// Keep named types as references so shared or recursive types are only reported once.
func inspectFields(members []spec.Member) []fieldInfo {
	fields := make([]fieldInfo, 0, len(members))
	for _, m := range members {
		tag := reflect.StructTag(strings.Trim(m.Tag, "`"))
		field := fieldInfo{Name: m.Name, Type: m.Type.Name(), JSON: tag.Get("json")}
		if nested, ok := m.Type.(spec.NestedStruct); ok {
			field.Type = "struct"
			field.Fields = inspectFields(nested.Members)
		}
		fields = append(fields, field)
	}
	return fields
}
