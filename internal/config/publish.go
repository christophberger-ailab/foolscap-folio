package config

import (
	"errors"
	"fmt"
	"path/filepath"
	"strings"
)

// Destination types (spec-publish.yaml CONFIG 2).
const (
	DestFolder = "folder"
	DestSSH    = "ssh"
)

// Destination is where `folio publish` copies the rendered output to.
type Destination struct {
	// Type is DestFolder or DestSSH.
	Type string `yaml:"type"`
	// Host is what ssh connects to; ssh destinations only.
	Host string `yaml:"host"`
	// Path is the folder copied into: on the host for ssh, else local,
	// relative to the project root.
	Path string `yaml:"path"`
	// From is the folder below the output directory that is published;
	// "" for the whole output directory.
	From string `yaml:"from"`
}

// check validates the destination.
func (d Destination) check() error {
	switch {
	case d.Type == "":
		return errors.New("no type (want folder or ssh)")
	case d.Type != DestFolder && d.Type != DestSSH:
		return fmt.Errorf("unknown type %q (want folder or ssh)", d.Type)
	case d.Path == "":
		return errors.New("no path")
	case d.Type == DestFolder && d.Host != "":
		return errors.New("host applies to ssh destinations only")
	case d.Type == DestSSH && d.Host == "":
		return errors.New("no host")
	case strings.HasPrefix(d.Host, "-") || strings.ContainsFunc(d.Host, func(r rune) bool { return r <= ' ' }):
		return fmt.Errorf("host %q is not a host name", d.Host)
	case d.From != "" && !filepath.IsLocal(d.From):
		return fmt.Errorf("from %q leaves the output directory", d.From)
	}
	return nil
}
