package config

import "testing"

func TestStart_GivenWhatTheUserNamed_ShouldResolveItToOnePath(t *testing.T) {
	for _, tc := range []struct {
		name           string
		chdir, basedir string
		want           Place
		named          bool
	}{
		{"nothing", "", "", Place{"", "/p/root"}, false},
		{"relative", "m", "", Place{"m", "/p/root/m"}, true},
		{"basedir", "", "m", Place{"m", "/p/root/m"}, true},
		{"both", "m", "n", Place{"m", "/p/root/m"}, true},
		{"the project", ".", "", Place{".", "/p/root"}, true},
		{"slash at the end", "", "a/m/", Place{"a/m/", "/p/root/a/m"}, true},
		{"parent and back", "n/../m", "", Place{"n/../m", "/p/root/m"}, true},
		{"outside", "../other", "", Place{"../other", "/p/other"}, true},
		{"absolute inside", "", "/p/root/m/", Place{"/p/root/m/", "/p/root/m/"}, true},
		{"absolute outside", "/srv/m", "", Place{"/srv/m", "/srv/m"}, true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			got, named := Config{Dir: "/p/root", Chdir: tc.chdir, BaseDir: tc.basedir}.Start()
			if got != tc.want || named != tc.named {
				t.Errorf("Start() = %+v, %t, want %+v, %t", got, named, tc.want, tc.named)
			}
		})
	}
}

func TestMember_GivenAPathOfAMemberBlock_ShouldResolveItInTheProject(t *testing.T) {
	for path, want := range map[string]string{".": "/p/root", "a/m": "/p/root/a/m"} {
		if got := (Config{Dir: "/p/root"}).Member(path); got != (Place{path, want}) {
			t.Errorf("Member(%q) = %+v, want %q", path, got, want)
		}
	}
}
