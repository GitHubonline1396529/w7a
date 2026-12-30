package platform

import (
	"fmt"
	"runtime"
	"strings"
)

// OSInfo describes the machine w7a is running on. Family is a stable name such
// as "win7" or "win10"; the numeric fields are zero when the platform cannot
// report them.
type OSInfo struct {
	Family string
	Major  uint32
	Minor  uint32
	Build  uint32
	Arch   string
}

// Label renders the host for the system prompt, for example
// "Windows 10 amd64 (10.0.19045)".
func (o OSInfo) Label() string {
	name := FamilyLabel(o.Family)
	if name == "" {
		name = runtime.GOOS
	}
	arch := o.Arch
	if arch == "" {
		arch = runtime.GOARCH
	}
	if o.Major == 0 {
		return strings.TrimSpace(name + " " + arch)
	}
	return fmt.Sprintf("%s %s (%d.%d.%d)", name, arch, o.Major, o.Minor, o.Build)
}

// FamilyLabel maps a family name to its display name.
func FamilyLabel(family string) string {
	switch family {
	case "win7":
		return "Windows 7"
	case "win8":
		return "Windows 8"
	case "win10":
		return "Windows 10"
	case "win11":
		return "Windows 11"
	case "windows":
		return "Windows"
	case "":
		return ""
	default:
		return family
	}
}

// TargetLabel renders the compatibility target. Older targets carry the
// service pack inline because commands written for them must assume it.
func TargetLabel(family string) string {
	switch family {
	case "win7":
		return "Windows 7 SP1 (x86/x64)"
	case "win8":
		return "Windows 8 / 8.1"
	default:
		if label := FamilyLabel(family); label != "" {
			return label
		}
		return "same as runtime host"
	}
}

func familyForVersion(major, minor, build uint32) string {
	switch {
	case major == 6 && minor == 1:
		return "win7"
	case major == 6 && (minor == 2 || minor == 3):
		return "win8"
	case major == 10 && build >= 22000:
		return "win11"
	case major == 10:
		return "win10"
	default:
		return "windows"
	}
}
