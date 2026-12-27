package config

import "fmt"

type ConfigNotFoundError struct {
	Dir string
}

func (e *ConfigNotFoundError) Error() string {
	return "config file not found in " + e.Dir
}

type RemovedPlanTargetsError struct {
	Path string
	Line int
}

func (e *RemovedPlanTargetsError) Error() string {
	return fmt.Sprintf("%s:%d: plugin \"plan\" no longer has a \"targets\" option\n\n"+
		"hint: remove it and use -target or pins; a run with neither covers every resource", e.Path, e.Line)
}
