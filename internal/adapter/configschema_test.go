package adapter

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/owenbush/upkeep/internal/check"
)

// liquidVotingReport is what the script printed for liquid_voting 2.1.x on a
// real Drupal 11 site — the two problems #88 was filed over — plus a skipped
// file, which that run did not have.
const liquidVotingReport = "problem\tconfig/install/views.view.user_delegations.yml\t" +
	"views.view.user_delegations:display.default.display_options.fields.scope_identifier.settings.link_to_entity\t" +
	"variable type is boolean but applied schema class is Drupal\\Core\\TypedData\\Plugin\\DataType\\StringData\n" +
	"problem\tmodules/liquid_voting_demo/config/install/field.field.node.decision.field_liquid_vote.yml\t" +
	"field.field.node.decision.field_liquid_vote:default_value.0.enabled\tmissing schema\n" +
	"problem\tconfig/optional/views.view.votes.yml\t\tno schema\n" +
	"skipped\tconfig/optional/block.block.votes.yml\t\tneeds theme olivero, which is not installed\n" +
	configSchemaDone + "\n"

func TestASchemaReportIsReadByFileKeyAndKind(t *testing.T) {
	report := ParseSchemaReport("Some drush notice\n" + liquidVotingReport)

	if !report.Complete {
		t.Fatal("a finished report read as unfinished")
	}
	want := []SchemaFinding{
		{
			File: "config/install/views.view.user_delegations.yml",
			Key:  "display.default.display_options.fields.scope_identifier.settings.link_to_entity",
			Kind: "wrong type: variable type is boolean but applied schema class is " +
				"Drupal\\Core\\TypedData\\Plugin\\DataType\\StringData",
		},
		{
			File: "modules/liquid_voting_demo/config/install/field.field.node.decision.field_liquid_vote.yml",
			Key:  "default_value.0.enabled", Kind: "no schema",
		},
		{File: "config/optional/views.view.votes.yml", Kind: "no schema"},
	}
	if len(report.Findings) != len(want) {
		t.Fatalf("got %+v", report.Findings)
	}
	for i := range want {
		if report.Findings[i] != want[i] {
			t.Errorf("finding %d: got %+v, want %+v", i, report.Findings[i], want[i])
		}
	}
	if len(report.Skipped) != 1 || !strings.Contains(report.Skipped[0], "needs theme olivero") {
		t.Errorf("skipped %v", report.Skipped)
	}
}

// A message core words some other way is kept as core said it.
func TestAnUnrecognisedSchemaMessageIsKeptAsIs(t *testing.T) {
	report := ParseSchemaReport("problem\tconfig/install/x.yml\tx:y\tsomething new\n" + configSchemaDone)
	if report.Findings[0].Kind != "something new" || report.Findings[0].Key != "y" {
		t.Errorf("got %+v", report.Findings[0])
	}
}

// A report with no end line is incomplete, and says nothing at all: "no
// problems" from a script that died part way would be a lie.
func TestAnUnfinishedReportSaysNothing(t *testing.T) {
	report := ParseSchemaReport("problem\tinstall/x.yml\t\tno schema\nPHP Fatal error: ...")

	if report.Complete || report.Describe() != "" {
		t.Errorf("got %+v / %q", report, report.Describe())
	}
}

func TestASchemaReportIsDescribedAsAWarning(t *testing.T) {
	described := ParseSchemaReport(liquidVotingReport).Describe()

	for _, expected := range []string{
		"Warning: config schema: 3 problem(s)",
		"not a failure",
		"  config/install/views.view.user_delegations.yml display.default.display_options.fields." +
			"scope_identifier.settings.link_to_entity: wrong type: variable type is boolean",
		"  modules/liquid_voting_demo/config/install/field.field.node.decision.field_liquid_vote.yml " +
			"default_value.0.enabled: no schema",
		"  config/optional/views.view.votes.yml: no schema",
		"Config schema: not checked: config/optional/block.block.votes.yml (needs theme olivero",
	} {
		if !strings.Contains(described, expected) {
			t.Errorf("missing %q:\n%s", expected, described)
		}
	}

	if clean := ParseSchemaReport(configSchemaDone).Describe(); clean != "" {
		t.Errorf("a clean report said %q", clean)
	}
}

// The module name is a PHP string literal, so it cannot end the string.
func TestTheScriptQuotesTheModuleName(t *testing.T) {
	script := ConfigSchemaScript(`it's\`)

	if !strings.Contains(script, `$module = 'it\'s\\';`) {
		t.Errorf("the name was not escaped:\n%s", script)
	}
	if !strings.Contains(script, "SchemaCheckTrait") || !strings.Contains(script, configSchemaDone) {
		t.Error("the script lost its checker or its end line")
	}
}

// After a passing install the check runs the script from the project root,
// adds what it found to the output and the console, leaves the status alone,
// and removes the script.
func TestAPassingInstallIsCheckedAgainstItsSchema(t *testing.T) {
	environment := anEnvironment(t)
	scriptPath := filepath.Join(environment.ProjectPath, configSchemaScriptName)
	var written string
	runner := newRunner().
		answer("pm:install", "[success] Module liquid_voting has been installed.").
		answer("php:script", liquidVotingReport).
		does("php:script", func() {
			contents, _ := os.ReadFile(scriptPath)
			written = string(contents)
		})
	engine, said := logging(nil, runner)

	result, err := engine.RunChecks(environment, []check.Type{check.ModuleInstall})
	if err != nil {
		t.Fatalf("run: %v", err)
	}

	got := result.Results[0]
	if got.Status != check.Passed {
		t.Errorf("a schema problem changed the verdict to %s", got.Status)
	}
	if !strings.Contains(got.Output, "has been installed") || !strings.Contains(got.Output, "liquid_voting_demo") {
		t.Errorf("output:\n%s", got.Output)
	}
	if !strings.Contains(strings.Join(*said, "\n"), "Warning: config schema: 3 problem(s)") ||
		!strings.Contains(strings.Join(*said, "\n"), "not checked: config/optional/block.block.votes.yml") {
		t.Errorf("the console was not told:\n%s", strings.Join(*said, "\n"))
	}
	if !runner.didRun("ddev drush php:script /var/www/html/" + configSchemaScriptName) {
		t.Errorf("ran:\n%s", runner.transcript())
	}
	if !strings.Contains(written, "$module = 'pathauto';") {
		t.Errorf("the script did not name the module:\n%s", written)
	}
	if _, err := os.Stat(scriptPath); !os.IsNotExist(err) {
		t.Error("the script was left in the project")
	}
}

// A failed install is the install's verdict alone; the schema of config that
// was never written is not asked about.
func TestAFailedInstallIsNotSchemaChecked(t *testing.T) {
	runner := newRunner().fails("pm:install")

	result, _ := engineWith(runner).RunChecks(anEnvironment(t), []check.Type{check.ModuleInstall})

	if result.Results[0].Status != check.Failed || runner.didRun("php:script") {
		t.Errorf("status %s, ran:\n%s", result.Results[0].Status, runner.transcript())
	}
}

// A check that could not run is said, and never fails the install.
func TestASchemaCheckThatCannotRunIsSaid(t *testing.T) {
	for name, scene := range map[string]struct {
		runner  *recordingRunner
		breaks  func(Environment)
		expects string
	}{
		"the script fails": {
			runner:  newRunner().fails("php:script").answer("php:script", "PHP Fatal error: x"),
			expects: "did not finish",
		},
		"the script stops part way": {
			runner:  newRunner().answer("php:script", "problem\tinstall/x.yml\t\tno schema\n"),
			expects: "did not finish",
		},
		"the script cannot be written": {
			runner: newRunner(),
			breaks: func(environment Environment) {
				if err := os.Mkdir(filepath.Join(environment.ProjectPath, configSchemaScriptName), 0o755); err != nil {
					t.Fatal(err)
				}
				if err := os.WriteFile(filepath.Join(environment.ProjectPath, configSchemaScriptName, "x"), nil, 0o644); err != nil {
					t.Fatal(err)
				}
			},
			expects: "could not run",
		},
	} {
		environment := anEnvironment(t)
		if scene.breaks != nil {
			scene.breaks(environment)
		}
		engine, said := logging(nil, scene.runner)

		result, err := engine.RunChecks(environment, []check.Type{check.ModuleInstall})
		if err != nil {
			t.Fatalf("%s: %v", name, err)
		}
		if result.Results[0].Status != check.Passed {
			t.Errorf("%s: the install's verdict changed to %s", name, result.Results[0].Status)
		}
		if !strings.Contains(strings.Join(*said, "\n"), scene.expects) {
			t.Errorf("%s: said %v", name, *said)
		}
	}
}
