package config

import "path/filepath"

// Place is a directory that terraform runs in. Only this file makes one from a path that
// the user or tfui.hcl gives: everything else takes Dir as it is and joins it to nothing.
type Place struct {
	Name string // the path as given; "" when nobody named one
	Dir  string
}

// Start returns the place that the user named with -chdir, or else with basedir, and the
// project directory when named is false.
func (c Config) Start() (place Place, named bool) {
	path := c.Chdir
	if path == "" {
		path = c.BaseDir
	}
	if path == "" {
		return Place{Dir: c.Dir}, false
	}
	dir := path
	if !filepath.IsAbs(path) {
		dir = filepath.Join(c.Dir, path)
	}
	return Place{Name: path, Dir: dir}, true
}

// Member returns the place of a member block's path, which is relative to the project
// directory.
func (c Config) Member(path string) Place {
	return Place{Name: path, Dir: filepath.Join(c.Dir, path)}
}
