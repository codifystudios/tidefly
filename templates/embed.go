// Package templates holds the service templates built into the plane, one
// YAML file and one icon each: <category>/<slug>.yaml and <slug>.svg.
package templates

import "embed"

// Files are the template files.
//
//go:embed */*.yaml */*.svg
var Files embed.FS
