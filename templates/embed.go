// Package templates holds the service templates built into the plane, one
// YAML file each: <category>/<slug>.yaml.
package templates

import "embed"

// Files are the template files.
//
//go:embed */*.yaml
var Files embed.FS
