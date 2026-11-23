// Package classify holds the default classification, the address scope and
// the edge order by class priority.
package classify

import "github.com/RealSocius/tlsinv/internal/topology/model"

var DefaultPriority = []string{model.ClassNew, "dependency", "unknown-external", "registry", "code-hosting", "os-updates"}

var DefaultRules = []model.Rule{
	{Scope: model.ScopeInternal, Class: "dependency"},
	{SNI: "*.ubuntu.com", Class: "os-updates"},
	{SNI: "registry-1.docker.io", Class: "registry"},
	{SNI: "*.docker.io", Class: "registry"},
	{SNI: "*.docker.com", Class: "registry"},
	{SNI: "pypi.org", Class: "registry"},
	{SNI: "github.com", Class: "code-hosting"},
	{Scope: model.ScopeExternal, Class: "unknown-external"},
}
