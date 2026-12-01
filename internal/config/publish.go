package config

import (
	"errors"
	"fmt"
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
	// Formats are the formats whose output is published; none for all.
	Formats []string `yaml:"formats"`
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
	}
	return nil
}
