package platform

import "testing"

func TestFamilyForVersion(t *testing.T) {
	cases := []struct {
		major, minor, build uint32
		want                string
	}{
		{6, 1, 7601, "win7"},
		{6, 2, 9200, "win8"},
		{6, 3, 9600, "win8"},
		{10, 0, 19045, "win10"},
		{10, 0, 22631, "win11"},
		{5, 1, 2600, "windows"},
	}
	for _, c := range cases {
		if got := familyForVersion(c.major, c.minor, c.build); got != c.want {
			t.Fatalf("familyForVersion(%d,%d,%d) = %q, want %q", c.major, c.minor, c.build, got, c.want)
		}
	}
}

func TestLabels(t *testing.T) {
	info := OSInfo{Family: "win10", Major: 10, Minor: 0, Build: 19045, Arch: "amd64"}
	if got := info.Label(); got != "Windows 10 amd64 (10.0.19045)" {
		t.Fatalf("Label = %q", got)
	}
	if got := TargetLabel("win7"); got != "Windows 7 SP1 (x86/x64)" {
		t.Fatalf("TargetLabel(win7) = %q", got)
	}
	if got := TargetLabel("win10"); got != "Windows 10" {
		t.Fatalf("TargetLabel(win10) = %q", got)
	}
	if got := TargetLabel("linux"); got != "linux" {
		t.Fatalf("TargetLabel(linux) = %q", got)
	}
}
