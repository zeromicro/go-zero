package gogen

import (
	_ "embed"
	"fmt"
	"path"
	"strings"

	"github.com/zeromicro/go-zero/tools/goctl/api/spec"
	"github.com/zeromicro/go-zero/tools/goctl/config"
	"github.com/zeromicro/go-zero/tools/goctl/internal/version"
	"github.com/zeromicro/go-zero/tools/goctl/util"
	"github.com/zeromicro/go-zero/tools/goctl/util/format"
	"github.com/zeromicro/go-zero/tools/goctl/util/pathx"
)

const defaultLogicPackage = "logic"

var (
	//go:embed handler.tpl
	handlerTemplate string
	//go:embed sse_handler.tpl
	sseHandlerTemplate string
)

// Check before creating the project. Logic and test files use the same
// handler base name and group, so they share these collisions.
func checkHandlerFiles(style string, api *spec.ApiSpec) error {
	type output struct{ handler, file string }
	seen := make(map[string]output)
	for _, group := range api.Service.Groups {
		for _, route := range group.Routes {
			dir := getHandlerFolderPath(group, route)
			_, filename, err := handlerFileName(style, dir, route)
			if err != nil {
				return err
			}

			file := path.Join(dir, filename+".go")
			// Go source file names must also be unique on case-insensitive filesystems.
			key := strings.ToLower(file)
			if previous, ok := seen[key]; ok {
				if previous.file == file {
					return fmt.Errorf("handlers %q and %q both generate %s", previous.handler, route.Handler, file)
				}
				return fmt.Errorf("handlers %q and %q generate paths differing only by case: %s and %s",
					previous.handler, route.Handler, previous.file, file)
			}
			seen[key] = output{route.Handler, file}
		}
	}
	return nil
}

func handlerFileName(style, dir string, route spec.Route) (handler, filename string, err error) {
	handler = getHandlerName(route)
	if dir != handlerDir {
		handler = strings.Title(handler)
	}
	filename, err = format.FileNamingFormat(style, handler)
	return handler, filename, err
}

func (out *generator) genHandler(rootPkg, projectPkg string, cfg *config.Config, group spec.Group, route spec.Route) error {
	handlerPath := getHandlerFolderPath(group, route)
	handler, filename, err := handlerFileName(cfg.NamingFormat, handlerPath, route)
	if err != nil {
		return err
	}
	pkgName := handlerPath[strings.LastIndex(handlerPath, "/")+1:]
	logicName := defaultLogicPackage
	if handlerPath != handlerDir {
		logicName = pkgName
	}

	var builtinTemplate = handlerTemplate
	var templateFile = handlerTemplateFile
	sse := group.GetAnnotation("sse")
	if sse == "true" {
		builtinTemplate = sseHandlerTemplate
		templateFile = sseHandlerTemplateFile
	}

	return out.genFile(fileGenConfig{
		subdir:          handlerPath,
		filename:        filename + ".go",
		templateName:    "handlerTemplate",
		category:        category,
		templateFile:    templateFile,
		builtinTemplate: builtinTemplate,
		data: map[string]any{
			"PkgName":        pkgName,
			"ImportPackages": genHandlerImports(group, route, rootPkg),
			"HandlerName":    handler,
			"RequestType":    util.Title(route.RequestTypeName()),
			"ResponseType":   responseGoTypeName(route, typesPacket),
			"LogicName":      logicName,
			"LogicType":      strings.Title(getLogicName(route)),
			"Call":           strings.Title(strings.TrimSuffix(handler, "Handler")),
			"HasResp":        len(route.ResponseTypeName()) > 0,
			"HasRequest":     len(route.RequestTypeName()) > 0,
			"HasDoc":         len(route.JoinedDoc()) > 0,
			"Doc":            getDoc(route.JoinedDoc()),
			"projectPkg":     projectPkg,
			"version":        version.BuildVersion,
		},
	})
}

func (out *generator) genHandlers(rootPkg, projectPkg string, cfg *config.Config, api *spec.ApiSpec) error {
	for _, group := range api.Service.Groups {
		for _, route := range group.Routes {
			if err := out.genHandler(rootPkg, projectPkg, cfg, group, route); err != nil {
				return err
			}
		}
	}

	return nil
}

func genHandlerImports(group spec.Group, route spec.Route, parentPkg string) string {
	imports := []string{
		fmt.Sprintf("\"%s\"", pathx.JoinPackages(parentPkg, getLogicFolderPath(group, route))),
		fmt.Sprintf("\"%s\"", pathx.JoinPackages(parentPkg, contextDir)),
	}
	sse := group.GetAnnotation("sse")
	if len(route.RequestTypeName()) > 0 || sse == "true" {
		imports = append(imports, fmt.Sprintf("\"%s\"\n", pathx.JoinPackages(parentPkg, typesDir)))
	}

	return strings.Join(imports, "\n\t")
}

func getHandlerBaseName(route spec.Route) (string, error) {
	handler := route.Handler
	handler = strings.TrimSpace(handler)
	handler = strings.TrimSuffix(handler, "handler")
	handler = strings.TrimSuffix(handler, "Handler")

	return handler, nil
}

func getHandlerFolderPath(group spec.Group, route spec.Route) string {
	folder := route.GetAnnotation(groupProperty)
	if len(folder) == 0 {
		folder = group.GetAnnotation(groupProperty)
		if len(folder) == 0 {
			return handlerDir
		}
	}

	folder = strings.TrimPrefix(folder, "/")
	folder = strings.TrimSuffix(folder, "/")

	return path.Join(handlerDir, folder)
}

func getHandlerName(route spec.Route) string {
	handler, err := getHandlerBaseName(route)
	if err != nil {
		panic(err)
	}

	return handler + "Handler"
}

func getLogicName(route spec.Route) string {
	handler, err := getHandlerBaseName(route)
	if err != nil {
		panic(err)
	}

	return handler + "Logic"
}
