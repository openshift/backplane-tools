package osdctl

import (
	"github.com/openshift/backplane-tools/pkg/sources/github"
	"github.com/openshift/backplane-tools/pkg/tools/base"
)

// Tool implements the interface to manage the 'osdctl' binary
type Tool struct {
	base.Github
}

func New() *Tool {
	t := &Tool{
		Github: base.Github{
			Default: base.NewDefault("osdctl"),
			Source:  github.NewSource("openshift", "osdctl"),
		},
	}
	return t
}

func (t *Tool) Install() error {
	return t.InstallTarGz()
}
