package docker

import (
	_ "embed"
	"fmt"

	"github.com/zeromicro/go-zero/tools/goctl/util/pathx"
)

const (
	category                   = "docker"
	dockerTemplateFile         = "docker.tpl"
	dockerBuildkitTemplateFile = "docker_buildkit.tpl"
)

//go:embed docker.tpl
var dockerTemplate string

//go:embed docker_buildkit.tpl
var dockerBuildkitTemplate string

var templates = map[string]string{
	dockerTemplateFile:         dockerTemplate,
	dockerBuildkitTemplateFile: dockerBuildkitTemplate,
}

// Clean deletes all templates files
func Clean() error {
	return pathx.Clean(category)
}

// GenTemplates creates docker template files
func GenTemplates() error {
	return initTemplate()
}

// Category returns the const string of docker category
func Category() string {
	return category
}

// RevertTemplate recovers the deleted template files
func RevertTemplate(name string) error {
	content, ok := templates[name]
	if !ok {
		return fmt.Errorf("%s: no such template", name)
	}

	return pathx.CreateTemplate(category, name, content)
}

// Update deletes and creates new template files
func Update() error {
	err := Clean()
	if err != nil {
		return err
	}

	return initTemplate()
}

func initTemplate() error {
	return pathx.InitTemplates(category, templates)
}
