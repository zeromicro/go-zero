package gogen

import (
	"bytes"
	"errors"
	"fmt"
	"io"
	"os"
	"path"
	"strings"
	"text/template"

	"github.com/zeromicro/go-zero/core/collection"
	"github.com/zeromicro/go-zero/tools/goctl/api/spec"
	"github.com/zeromicro/go-zero/tools/goctl/api/util"
	"github.com/zeromicro/go-zero/tools/goctl/internal/genreport"
	"github.com/zeromicro/go-zero/tools/goctl/pkg/golang"
	"github.com/zeromicro/go-zero/tools/goctl/util/pathx"
)

type fileGenConfig struct {
	overwrite       bool
	subdir          string
	filename        string
	templateName    string
	category        string
	templateFile    string
	builtinTemplate string
	data            any
}

type generator struct {
	dir    string
	report *genreport.Report
	drift  []string // non-nil in read-only check mode
}

func (out *generator) genFile(c fileGenConfig) error {
	name := path.Join(c.subdir, c.filename)
	filename := path.Join(out.dir, name)
	info, err := os.Lstat(filename)
	if err != nil && !os.IsNotExist(err) {
		return err
	}
	exists := err == nil
	if exists && info.IsDir() {
		return fmt.Errorf("%s is a directory", filename)
	}
	if out.drift != nil {
		return out.checkFile(name, filename, info, c)
	}
	if exists && !c.overwrite {
		if out.report != nil {
			out.report.Preserved = append(out.report.Preserved, name)
		} else {
			fmt.Printf("%s exists, ignored generation\n", filename)
		}
		return nil
	}

	code, err := renderFile(c)
	if err != nil {
		return err
	}
	if err := os.MkdirAll(path.Dir(filename), os.ModePerm); err != nil {
		return err
	}
	if exists {
		if err := os.Remove(filename); err != nil {
			return err
		}
	}
	fp, err := os.OpenFile(filename, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0666)
	if err != nil {
		return err
	}
	_, err = fp.WriteString(code)
	if err := errors.Join(err, fp.Close()); err != nil {
		return err
	}
	if out.report != nil {
		if exists {
			out.report.Regenerated = append(out.report.Regenerated, name)
		} else {
			out.report.Created = append(out.report.Created, name)
		}
	}
	return nil
}

func renderFile(c fileGenConfig) (string, error) {
	text := c.builtinTemplate
	if c.category != "" && c.templateFile != "" {
		var err error
		text, err = pathx.LoadTemplate(c.category, c.templateFile, text)
		if err != nil {
			return "", err
		}
	}
	t, err := template.New(c.templateName).Parse(text)
	if err != nil {
		return "", err
	}
	var buffer bytes.Buffer
	if err := t.Execute(&buffer, c.data); err != nil {
		return "", err
	}
	return golang.FormatCode(buffer.String()), nil
}

func writeProperty(writer io.Writer, name, tag, comment string, tp spec.Type, indent int) error {
	util.WriteIndent(writer, indent)
	var (
		err            error
		isNestedStruct bool
	)
	structType, ok := tp.(spec.NestedStruct)
	if ok {
		isNestedStruct = true
	}
	if len(comment) > 0 {
		comment = strings.TrimPrefix(comment, "//")
		comment = "//" + comment
	}

	if isNestedStruct {
		_, err = fmt.Fprintf(writer, "%s struct {\n", strings.Title(name))
		if err != nil {
			return err
		}

		if err := writeMember(writer, structType.Members); err != nil {
			return err
		}

		_, err := fmt.Fprintf(writer, "} %s", tag)
		if err != nil {
			return err
		}

		if len(comment) > 0 {
			_, err = fmt.Fprintf(writer, " %s", comment)
			if err != nil {
				return err
			}
		}
		_, err = fmt.Fprint(writer, "\n")
		if err != nil {
			return err
		}
	} else {
		if len(comment) > 0 {
			_, err = fmt.Fprintf(writer, "%s %s %s %s\n", strings.Title(name), tp.Name(), tag, comment)
			if err != nil {
				return err
			}
		} else {
			_, err = fmt.Fprintf(writer, "%s %s %s\n", strings.Title(name), tp.Name(), tag)
			if err != nil {
				return err
			}
		}
	}

	return nil
}

func getAuths(api *spec.ApiSpec) []string {
	authNames := collection.NewSet[string]()
	for _, g := range api.Service.Groups {
		jwt := g.GetAnnotation("jwt")
		if len(jwt) > 0 {
			authNames.Add(jwt)
		}
	}
	return authNames.Keys()
}

func getJwtTrans(api *spec.ApiSpec) []string {
	jwtTransList := collection.NewSet[string]()
	for _, g := range api.Service.Groups {
		jt := g.GetAnnotation(jwtTransKey)
		if len(jt) > 0 {
			jwtTransList.Add(jt)
		}
	}
	return jwtTransList.Keys()
}

func getMiddleware(api *spec.ApiSpec) []string {
	result := collection.NewSet[string]()
	for _, g := range api.Service.Groups {
		middleware := g.GetAnnotation("middleware")
		if len(middleware) > 0 {
			for item := range strings.SplitSeq(middleware, ",") {
				result.Add(strings.TrimSpace(item))
			}
		}
	}

	return result.Keys()
}

func responseGoTypeName(r spec.Route, pkg ...string) string {
	if r.ResponseType == nil {
		return ""
	}

	resp := golangExpr(r.ResponseType, pkg...)
	switch r.ResponseType.(type) {
	case spec.DefineStruct:
		if !strings.HasPrefix(resp, "*") {
			return "*" + resp
		}
	}

	return resp
}

func requestGoTypeName(r spec.Route, pkg ...string) string {
	if r.RequestType == nil {
		return ""
	}

	return golangExpr(r.RequestType, pkg...)
}

func golangExpr(ty spec.Type, pkg ...string) string {
	switch v := ty.(type) {
	case spec.PrimitiveType:
		return v.RawName
	case spec.DefineStruct:
		if len(pkg) > 1 {
			panic("package cannot be more than 1")
		}

		if len(pkg) == 0 {
			return v.RawName
		}

		return fmt.Sprintf("%s.%s", pkg[0], strings.Title(v.RawName))
	case spec.ArrayType:
		if len(pkg) > 1 {
			panic("package cannot be more than 1")
		}

		if len(pkg) == 0 {
			return v.RawName
		}

		return fmt.Sprintf("[]%s", golangExpr(v.Value, pkg...))
	case spec.MapType:
		if len(pkg) > 1 {
			panic("package cannot be more than 1")
		}

		if len(pkg) == 0 {
			return v.RawName
		}

		return fmt.Sprintf("map[%s]%s", v.Key, golangExpr(v.Value, pkg...))
	case spec.PointerType:
		if len(pkg) > 1 {
			panic("package cannot be more than 1")
		}

		if len(pkg) == 0 {
			return v.RawName
		}

		return fmt.Sprintf("*%s", golangExpr(v.Type, pkg...))
	case spec.InterfaceType:
		return v.RawName
	}

	return ""
}

func getDoc(doc string) string {
	if len(doc) == 0 {
		return ""
	}

	return "// " + strings.Trim(doc, "\"")
}

func getAtDoc(m map[string]string) string {
	if len(m) <= 0 {
		return ""
	}
	return fmt.Sprintf(`
	AtDoc: map[string]string{
			%s
		},
	`, getKv(m))
}

func getKv(m map[string]string) string {
	kv := ""
	for k, v := range m {
		kv += fmt.Sprintf("\"%s\": \"%s\",\n", k, v)
	}
	return kv
}
