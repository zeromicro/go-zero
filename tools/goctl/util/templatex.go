package util

import (
	"bytes"
	goformat "go/format"
	"os"
	"regexp"
	"text/template"

	"github.com/zeromicro/go-zero/tools/goctl/internal/errorx"
	"github.com/zeromicro/go-zero/tools/goctl/util/pathx"
)

const regularPerm = 0o666

// DefaultTemplate is a tool to provides the text/template operations
type DefaultTemplate struct {
	name    string
	text    string
	goFmt   bool
	funcMap template.FuncMap
	onSave  func(path string, existed, written bool)
}

// With returns an instance of DefaultTemplate
func With(name string) *DefaultTemplate {
	return &DefaultTemplate{
		name:    name,
		funcMap: make(template.FuncMap),
	}
}

// Parse accepts a source template and returns DefaultTemplate
func (t *DefaultTemplate) Parse(text string) *DefaultTemplate {
	t.text = text
	return t
}

// GoFmt sets the value to goFmt and marks the generated codes will be formatted or not
func (t *DefaultTemplate) GoFmt(format bool) *DefaultTemplate {
	t.goFmt = format
	return t
}

// OnSave observes successful writes and intentional skips.
func (t *DefaultTemplate) OnSave(fn func(path string, existed, written bool)) *DefaultTemplate {
	t.onSave = fn
	return t
}

// SaveTo writes the codes to the target path
func (t *DefaultTemplate) SaveTo(data any, path string, forceUpdate bool) error {
	existed := pathx.FileExists(path)
	if existed && !forceUpdate {
		if t.onSave != nil {
			t.onSave(path, true, false)
		}
		return nil
	}

	output, err := t.Execute(data)
	if err != nil {
		return err
	}

	if err := os.WriteFile(path, output.Bytes(), regularPerm); err != nil {
		return err
	}
	if t.onSave != nil {
		t.onSave(path, existed, true)
	}
	return nil
}

// Execute returns the codes after the template executed
func (t *DefaultTemplate) Execute(data any) (*bytes.Buffer, error) {
	tmp := template.New(t.name)
	if len(t.funcMap) > 0 {
		tmp.Funcs(t.funcMap)
	}
	tem, err := tmp.Parse(t.text)
	if err != nil {
		return nil, errorx.Wrap(err, "template parse error:", t.text)
	}

	buf := new(bytes.Buffer)
	if err = tem.Execute(buf, data); err != nil {
		return nil, errorx.Wrap(err, "template execute error:", t.text)
	}

	if !t.goFmt {
		return buf, nil
	}

	formatOutput, err := goformat.Source(buf.Bytes())
	if err != nil {
		return nil, errorx.Wrap(err, "go format error:", buf.String())
	}

	buf.Reset()
	buf.Write(formatOutput)
	return buf, nil
}

// AddFunc adds a template function. It returns the template instance for chaining.
// If funcName is empty or function is nil, it returns the template without modification.
func (t *DefaultTemplate) AddFunc(funcName string, function any) *DefaultTemplate {
	if funcName == "" || function == nil {
		return t
	}
	t.funcMap[funcName] = function
	return t
}

// IsTemplateVariable returns true if the text is a template variable.
// The text must start with a dot and be a valid template.
func IsTemplateVariable(text string) bool {
	match, _ := regexp.MatchString(`(?m)^{{(\.\w+)+}}$`, text)
	return match
}

// TemplateVariable returns the variable name of the template.
func TemplateVariable(text string) string {
	if IsTemplateVariable(text) {
		return text[3 : len(text)-2]
	}
	return ""
}
