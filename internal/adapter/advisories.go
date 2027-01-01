package adapter

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"reflect"
	"strings"

	"github.com/owenbush/upkeep/internal/cockpit"
)

// The cockpit's advisory ignores, applied to an environment before composer
// installs anything into it (#110; cockpit/advisories.go says why they exist).
//
// Written as Composer 2.11's config.policy.advisories.ignore — package to
// {constraint, reason} — into the environment's own composer.json, and never
// into the base artifact tree, which stays as composer resolved it. The whole
// value is replaced each time, so an entry removed from the cockpit leaves
// every environment on its next require, and an environment already holding
// exactly the cockpit's ignores costs a file read rather than a container
// round trip.
//
// `ddev exec --raw composer`, not `ddev composer`: a reason is free text, and
// --raw hands it over without a shell re-parsing its spaces and quotes.
//
// Said once per run, with every package and reason, because proceeding past a
// known advisory must never be silent. A Composer that will not take the
// setting (older than 2.11) is a warning, not a refusal: the require that
// follows may need nothing ignored, and if it does, composer names the block.

// WithAdvisoryIgnores is the engine applying a cockpit's ignores.
func (d *DdevContrib) WithAdvisoryIgnores(ignores []cockpit.AdvisoryIgnore) *DdevContrib {
	d.advisories = ignores

	return d
}

// applyAdvisoryIgnores brings the environment's composer.json into line with
// the cockpit's ignores, before a composer require.
func (d *DdevContrib) applyAdvisoryIgnores(projectPath string) {
	want := advisoryPolicy(d.advisories)
	have, present := environmentAdvisoryPolicy(projectPath)

	if len(want) > 0 && !d.advisoriesSaid {
		d.advisoriesSaid = true
		d.log("Proceeding past security advisories for these packages, as the cockpit's registry says:")
		for _, ignore := range d.advisories {
			versions := "all versions"
			if ignore.Constraint != "" {
				versions = ignore.Constraint
			}
			d.log(fmt.Sprintf("  %s (%s): %s", ignore.Package, versions, ignore.Reason))
		}
	}

	var command []string
	switch {
	case len(want) == 0 && !present:
		return
	case len(want) == 0:
		command = []string{"ddev", "exec", "--raw", "composer", "config", "--unset", "policy.advisories.ignore"}
	case reflect.DeepEqual(want, have):
		return
	default:
		command = []string{
			"ddev", "exec", "--raw", "composer", "config", "--json", "policy.advisories.ignore", policyJSON(want),
		}
	}

	if _, err := d.runner.Run(command, projectPath, 0); err != nil {
		d.log("Warning: the cockpit's advisory ignores could not be written into this environment " +
			"(they need Composer 2.11 or later in the container): " + strings.TrimSpace(err.Error()))
	}
}

// policyJSON renders the policy for `composer config --json`. Without HTML
// escaping, so a constraint reads as <2.13.1 in the environment's
// composer.json rather than \u003c2.13.1. Encoding maps of strings cannot fail.
func policyJSON(policy map[string]any) string {
	var out strings.Builder
	encoder := json.NewEncoder(&out)
	encoder.SetEscapeHTML(false)
	_ = encoder.Encode(policy)

	return strings.TrimSpace(out.String())
}

// advisoryPolicy is the ignores as Composer reads them, in the shape
// composer.json decodes to, so the two compare directly.
func advisoryPolicy(ignores []cockpit.AdvisoryIgnore) map[string]any {
	policy := map[string]any{}
	for _, ignore := range ignores {
		entry := map[string]any{"reason": ignore.Reason}
		if ignore.Constraint != "" {
			entry["constraint"] = ignore.Constraint
		}
		policy[ignore.Package] = entry
	}

	return policy
}

// environmentAdvisoryPolicy is what the environment's composer.json holds at
// config.policy.advisories.ignore, and whether it holds anything there. An
// unreadable file holds nothing: writing the setting is then the safe side.
func environmentAdvisoryPolicy(projectPath string) (map[string]any, bool) {
	contents, err := os.ReadFile(filepath.Join(projectPath, "composer.json"))
	if err != nil {
		return nil, false
	}

	var manifest struct {
		Config struct {
			Policy struct {
				Advisories struct {
					Ignore json.RawMessage `json:"ignore"`
				} `json:"advisories"`
			} `json:"policy"`
		} `json:"config"`
	}
	if json.Unmarshal(contents, &manifest) != nil || len(manifest.Config.Policy.Advisories.Ignore) == 0 {
		return nil, false
	}

	var policy map[string]any
	if json.Unmarshal(manifest.Config.Policy.Advisories.Ignore, &policy) != nil {
		// Something is there, in a shape upkeep did not write: replace it.
		return nil, true
	}

	return policy, true
}
