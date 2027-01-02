package cockpit

import (
	"os"
	"slices"
	"strings"
	"testing"
)

const withAnIgnore = `modules:
  pathauto:
    project: project/pathauto
    core_versions: ["11"]
advisories:
  ignore:
    masterminds/html5:
      constraint: "<2.13.1"
      reason: Core 11.5.1 pins ~2.12.0
    acme/*:
      reason: Ours
`

// The ignores are read in file order, constraint optional.
func TestAdvisoryIgnoresAreReadFromTheRegistry(t *testing.T) {
	registry, err := RegistryFromFile(registryHolding(t, withAnIgnore))
	if err != nil {
		t.Fatalf("load: %v", err)
	}

	want := []AdvisoryIgnore{
		{Package: "masterminds/html5", Constraint: "<2.13.1", Reason: "Core 11.5.1 pins ~2.12.0"},
		{Package: "acme/*", Reason: "Ours"},
	}
	if got := registry.AdvisoryIgnores(); !slices.Equal(got, want) {
		t.Errorf("got %+v, want %+v", got, want)
	}
	// A copy: a caller changing it changes nothing in the registry.
	registry.AdvisoryIgnores()[0].Reason = "changed"
	if registry.AdvisoryIgnores()[0].Reason != want[0].Reason {
		t.Error("the registry's ignores can be changed through the copy")
	}
}

// No section, an empty one, and an empty registry all mean none.
func TestNoAdvisoriesSectionIsNoIgnores(t *testing.T) {
	for name, contents := range map[string]string{
		"absent":         "modules:\n",
		"null":           "modules:\nadvisories:\n",
		"no ignore key":  "modules:\nadvisories: {}\n",
		"null ignore":    "modules:\nadvisories:\n  ignore:\n",
		"empty registry": "modules: {}\nadvisories:\n  ignore: {}\n",
	} {
		registry, err := RegistryFromFile(registryHolding(t, contents))
		if err != nil {
			t.Fatalf("%s: %v", name, err)
		}
		if len(registry.AdvisoryIgnores()) != 0 {
			t.Errorf("%s: %+v", name, registry.AdvisoryIgnores())
		}
	}
}

// Every malformed entry is refused at load, naming what is wrong.
func TestAMalformedAdvisoryIgnoreIsRefused(t *testing.T) {
	for name, tc := range map[string]struct{ section, want string }{
		"a list":          {"advisories: [x]\n", `"advisories" key`},
		"ignore a list":   {"advisories:\n  ignore: [x]\n", `"advisories" key`},
		"ignore a string": {"advisories:\n  ignore: x\n", `"advisories" key`},
		"undecodable":     {"advisories:\n  ignore: {a: 1}\n  extra: [\n", "not valid YAML"},
		"entry a string":  {"advisories:\n  ignore:\n    a/b: yes\n", `for "a/b"`},
		"no reason":       {"advisories:\n  ignore:\n    a/b: {constraint: \"<2\"}\n", "has no reason"},
		"blank reason":    {"advisories:\n  ignore:\n    a/b: {reason: \"  \"}\n", "has no reason"},
		"bad name":        {"advisories:\n  ignore:\n    'A/B; rm': {reason: x}\n", "not a composer package name"},
		"no vendor":       {"advisories:\n  ignore:\n    html5: {reason: x}\n", "not a composer package name"},
		"padded":          {"advisories:\n  ignore:\n    a/b: {reason: x, constraint: \" <2\"}\n", "surrounding spaces"},
		"twice":           {"advisories:\n  ignore:\n    a/b: {reason: x}\n    a/b: {reason: y}\n", "listed twice"},
		"wrong field":     {"advisories:\n  ignore:\n    a/b: {reason: [x]}\n", `for "a/b"`},
	} {
		t.Run(name, func(t *testing.T) {
			_, err := RegistryFromFile(registryHolding(t, "modules:\n"+tc.section))
			if err == nil || !strings.Contains(err.Error(), tc.want) {
				t.Fatalf("err = %v, want %q", err, tc.want)
			}
		})
	}
}

// An edit to the modules keeps the ignores, and an edit to the ignores keeps
// the modules: the registry is one file and every edit rewrites all of it.
func TestEveryEditKeepsTheOtherHalfOfTheRegistry(t *testing.T) {
	path := registryHolding(t, withAnIgnore)
	editor := NewEditor(path)

	if _, err := editor.Add([]Module{{Name: "token", Project: "project/token", CoreVersions: []string{"11"}}}); err != nil {
		t.Fatal(err)
	}
	if _, err := editor.SetCoreVersions("token", []string{"11", "10"}); err != nil {
		t.Fatal(err)
	}
	if _, err := editor.Remove("token"); err != nil {
		t.Fatal(err)
	}
	registry, err := RegistryFromFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if len(registry.AdvisoryIgnores()) != 2 {
		t.Errorf("a module edit lost the ignores: %+v", registry.AdvisoryIgnores())
	}

	if _, err := editor.SetAdvisoryIgnore(AdvisoryIgnore{Package: "b/c", Reason: "why"}); err != nil {
		t.Fatal(err)
	}
	if _, err := editor.RemoveAdvisoryIgnore("acme/*"); err != nil {
		t.Fatal(err)
	}
	registry, err = RegistryFromFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if module, found := registry.Find("pathauto"); !found || !slices.Equal(module.CoreVersions, []string{"11"}) {
		t.Errorf("an ignore edit changed the modules: %+v", registry.Modules())
	}
}

// Setting appends a new package and replaces an existing one in place;
// removing the last leaves no section behind.
func TestSettingAndRemovingAdvisoryIgnores(t *testing.T) {
	path := registryHolding(t, "modules:\n")
	editor := NewEditor(path)

	for _, step := range []struct {
		ignore   AdvisoryIgnore
		replaced bool
	}{
		{AdvisoryIgnore{Package: "a/b", Reason: "one"}, false},
		{AdvisoryIgnore{Package: "c/d", Constraint: "<2", Reason: "two"}, false},
		{AdvisoryIgnore{Package: "a/b", Constraint: "^1", Reason: "three"}, true},
	} {
		replaced, err := editor.SetAdvisoryIgnore(step.ignore)
		if err != nil || replaced != step.replaced {
			t.Fatalf("set %+v: replaced %t, err %v", step.ignore, replaced, err)
		}
	}
	registry, err := RegistryFromFile(path)
	if err != nil {
		t.Fatal(err)
	}
	want := []AdvisoryIgnore{
		{Package: "a/b", Constraint: "^1", Reason: "three"},
		{Package: "c/d", Constraint: "<2", Reason: "two"},
	}
	if got := registry.AdvisoryIgnores(); !slices.Equal(got, want) {
		t.Errorf("got %+v, want %+v", got, want)
	}

	removed, err := editor.RemoveAdvisoryIgnore("a/b")
	if err != nil || removed != want[0] {
		t.Fatalf("removed %+v, err %v", removed, err)
	}
	if _, err := editor.RemoveAdvisoryIgnore("c/d"); err != nil {
		t.Fatal(err)
	}
	contents, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(contents), "advisories") {
		t.Errorf("an empty section was left:\n%s", contents)
	}
}

// What the editor refuses: a bad entry before anything is read or written,
// an unknown package, an unreadable registry.
func TestTheAdvisoryEditorRefuses(t *testing.T) {
	path := registryHolding(t, "modules:\n")
	if _, err := NewEditor(path).SetAdvisoryIgnore(AdvisoryIgnore{Package: "a/b"}); err == nil ||
		!strings.Contains(err.Error(), "has no reason") {
		t.Errorf("no reason: %v", err)
	}
	if _, err := NewEditor(path).RemoveAdvisoryIgnore("a/b"); err == nil ||
		!strings.Contains(err.Error(), `no advisory ignore for "a/b"`) {
		t.Errorf("unknown: %v", err)
	}

	missing := path + ".missing"
	if _, err := NewEditor(missing).SetAdvisoryIgnore(AdvisoryIgnore{Package: "a/b", Reason: "x"}); err == nil {
		t.Error("set on a missing registry succeeded")
	}
	if _, err := NewEditor(missing).RemoveAdvisoryIgnore("a/b"); err == nil {
		t.Error("remove on a missing registry succeeded")
	}
}
