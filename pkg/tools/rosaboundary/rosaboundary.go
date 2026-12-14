package rosaboundary

import (
	"github.com/openshift/backplane-tools/pkg/sources/github"
	"github.com/openshift/backplane-tools/pkg/tools/base"
)

// Tool implements the interface to manage the rosa-boundary binary.
type Tool struct {
	base.Github
}

func New() *Tool {
	return &Tool{
		Github: base.Github{
			Default: base.NewDefault("rosa-boundary"),
			Source:  github.NewSource("openshift-online", "rosa-boundary"),
		},
	}
}

func (t *Tool) Install() error {
	return t.InstallTarGz()
}
