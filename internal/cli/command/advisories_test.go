package command

import (
	"slices"
	"strings"
	"testing"

	"github.com/owenbush/upkeep/internal/cockpit"
	"github.com/owenbush/upkeep/internal/workflow"
)

func ignoresOf(t *testing.T, root string) []cockpit.AdvisoryIgnore {
	t.Helper()

	where, err := cockpit.New(root)
	if err != nil {
		t.Fatal(err)
	}
	registry, err := cockpit.RegistryFromFile(where.RegistryPath())
	if err != nil {
		t.Fatalf("the registry does not load: %v", err)
	}

	return registry.AdvisoryIgnores()
}

// Ignore, list, replace, unignore: the whole round, with the modules left
// alone throughout.
func TestAdvisoryIgnoresAreManagedByCommand(t *testing.T) {
	root := aTrackingCockpit(t)

	code, stdout, _ := invoke(t, "advisories", "--cockpit="+root)
	if code != workflow.OK || !strings.Contains(stdout, "No security advisories are ignored") {
		t.Fatalf("empty list: exit %d, %q", code, stdout)
	}

	code, stdout, stderr := invoke(t, "advisories:ignore", "masterminds/html5",
		"--constraint= <2.13.1 ", "--reason= Core 11.5.1 pins ~2.12.0 ", "--cockpit="+root)
	if code != workflow.OK {
		t.Fatalf("ignore: exit %d (%s)", code, stderr)
	}
	if stdout != "" || !strings.Contains(stderr, "Environments will proceed past security advisories for "+
		"masterminds/html5 (<2.13.1)") || !strings.Contains(stderr, "upkeep advisories:unignore masterminds/html5") {
		t.Errorf("stdout %q, stderr %q", stdout, stderr)
	}
	want := []cockpit.AdvisoryIgnore{{Package: "masterminds/html5", Constraint: "<2.13.1", Reason: "Core 11.5.1 pins ~2.12.0"}}
	if got := ignoresOf(t, root); !slices.Equal(got, want) {
		t.Errorf("got %+v", got)
	}

	code, _, stderr = invoke(t, "advisories:ignore", "acme/tool", "--reason=Ours", "--cockpit="+root)
	if code != workflow.OK {
		t.Fatalf("second: %s", stderr)
	}
	code, stdout, _ = invoke(t, "advisories", "--cockpit="+root)
	if code != workflow.OK || stdout != "masterminds/html5 (<2.13.1): Core 11.5.1 pins ~2.12.0\n"+
		"acme/tool (all versions): Ours\n" {
		t.Errorf("list: %q", stdout)
	}

	_, _, stderr = invoke(t, "advisories:ignore", "acme/tool", "--reason=Changed", "--cockpit="+root)
	if !strings.Contains(stderr, "Replaced: environments will proceed past") {
		t.Errorf("replace: %q", stderr)
	}

	code, _, stderr = invoke(t, "advisories:unignore", "masterminds/html5", "--cockpit="+root)
	if code != workflow.OK {
		t.Fatalf("unignore: %s", stderr)
	}
	if !strings.Contains(stderr, `upkeep advisories:ignore masterminds/html5 --reason="Core 11.5.1 pins ~2.12.0" `+
		`--constraint="<2.13.1"`) {
		t.Errorf("the way back is not given: %q", stderr)
	}
	_, _, stderr = invoke(t, "advisories:unignore", "acme/tool", "--cockpit="+root)
	if !strings.Contains(stderr, `advisories:ignore acme/tool --reason="Changed"`) || strings.Contains(stderr, "--constraint") {
		t.Errorf("unconstrained way back: %q", stderr)
	}
	if got := ignoresOf(t, root); len(got) != 0 {
		t.Errorf("left %+v", got)
	}
	if cores := coresOf(t, root, "pathauto"); cores != "10,11" {
		t.Errorf("the modules changed: %s", cores)
	}
}

// Each refusal is exit 2 and names what is wrong, and writes nothing.
func TestTheAdvisoryCommandsRefuse(t *testing.T) {
	for name, tc := range map[string]struct {
		args []string
		want string
	}{
		"no reason":           {[]string{"advisories:ignore", "a/b"}, "--reason is required"},
		"blank reason":        {[]string{"advisories:ignore", "a/b", "--reason=  "}, "--reason is required"},
		"bad name":            {[]string{"advisories:ignore", "Not A Package", "--reason=x"}, "not a composer package name"},
		"unknown":             {[]string{"advisories:unignore", "a/b"}, `no advisory ignore for "a/b"`},
		"no cockpit reg":      {[]string{"advisories"}, "module registry not found"},
		"empty cockpit list":  {[]string{"advisories", "--cockpit="}, "an empty --cockpit"},
		"empty cockpit set":   {[]string{"advisories:ignore", "a/b", "--reason=x", "--cockpit="}, "an empty --cockpit"},
		"empty cockpit unset": {[]string{"advisories:unignore", "a/b", "--cockpit="}, "an empty --cockpit"},
	} {
		t.Run(name, func(t *testing.T) {
			root := aTrackingCockpit(t)
			if name == "no cockpit reg" {
				root = t.TempDir()
			}

			args := tc.args
			if !strings.HasPrefix(name, "empty cockpit") {
				args = append(args, "--cockpit="+root)
			}
			code, _, stderr := invoke(t, args...)

			if code != workflow.Infrastructure || !strings.Contains(stderr, tc.want) {
				t.Fatalf("exit %d, stderr %q, want %q", code, stderr, tc.want)
			}
		})
	}
}
