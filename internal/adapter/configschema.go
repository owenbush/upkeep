package adapter

import (
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strings"

	"github.com/owenbush/upkeep/internal/check"
	"github.com/owenbush/upkeep/internal/filesystem"
)

// The config schema check (#88), part of module_install.
//
// A module's default configuration is checked against its schema only by a
// Functional test, which runs core's config schema checker over everything a
// test site writes. A module with no Functional tests gets no such check from
// drupal.org CI either, so a wrong type or a key with no schema sits there
// until somebody adds a test — which is how liquid_voting found two.
//
// So after the module installs, every file in config/install and
// config/optional — the module's and its submodules' — is run through the
// same checker (core's SchemaCheckTrait),
// and each problem is reported by file, key and kind. A **warning**, not a
// failure, at first: modules with problems today must not start failing a
// check they passed yesterday over something CI does not check either.

// configSchemaScriptName is the script's file name at the project root —
// never inside the module, whose working copy must stay clean for the next
// apply.
const configSchemaScriptName = ".upkeep-config-schema.php"

// configSchemaContainerPath is where the project root is in the web
// container, which ddev fixes.
const configSchemaContainerPath = "/var/www/html/" + configSchemaScriptName

// configSchemaDone is the script's last line. Without it the report is
// partial — the script died part way — and nothing may be read as "no
// problems".
const configSchemaDone = "UPKEEP-CONFIG-SCHEMA-DONE"

// ConfigSchemaScript is the PHP that checks a module's default configuration.
//
// Covers the module and every submodule inside it, installed or not, since a
// submodule's default configuration ships in the same project — liquid_voting's
// demo field is in liquid_voting_demo. Prints one tab-separated line per
// finding — `problem`, the file relative to the module, the key, the message —
// or per file skipped, then configSchemaDone.
//
// Two things are skipped and said, because checking them would report
// problems the site will never have: a file whose module or theme
// dependencies are not installed (Drupal would not install it, and its schema
// may come from what is missing), and an uninstalled submodule that ships its
// own schema (Drupal loads that schema only once the submodule is installed).
//
// The module name is a PHP single-quoted literal, escaped here rather than
// trusted to a validator elsewhere.
func ConfigSchemaScript(module string) string {
	literal := "'" + strings.NewReplacer(`\`, `\\`, `'`, `\'`).Replace(module) + "'"

	return `<?php
// Written by upkeep for one config schema check, and removed after it.
use Drupal\Core\Config\Schema\SchemaCheckTrait;
use Drupal\Core\Serialization\Yaml;

$module = ` + literal + `;
$checker = new class {
  use SchemaCheckTrait;
  public function check($manager, $name, $data) {
    return $this->checkConfigSchema($manager, $name, $data);
  }
};
$manager = \Drupal::service('config.typed');
$modules = \Drupal::service('extension.list.module');
$base = $modules->getPath($module);
$installed = fn ($type, $name) => $type === 'theme'
  ? \Drupal::service('theme_handler')->themeExists($name)
  : \Drupal::moduleHandler()->moduleExists($name);
$line = fn (...$fields) => print(implode("\t", str_replace(["\t", "\n"], ' ', $fields)) . "\n");

// The module and every submodule shipped inside it, installed or not: a
// submodule's default configuration is the project's too.
$extensions = [];
foreach ($modules->getList() as $name => $extension) {
  $path = $extension->getPath();
  if ($path === $base || str_starts_with($path, "$base/")) {
    $extensions[$name] = $path;
  }
}
ksort($extensions);

foreach ($extensions as $name => $path) {
  $prefix = $path === $base ? '' : substr($path, strlen($base) + 1) . '/';
  $root = \Drupal::root() . "/$path/config";
  // A submodule's own schema is loaded only once it is installed, so its
  // configuration cannot be checked without it.
  if (!$installed('module', $name) && glob("$root/schema/*.yml")) {
    $line('skipped', "{$prefix}config", '', "$name ships its own schema and is not installed");
    continue;
  }
  foreach (['install', 'optional'] as $directory) {
    foreach (glob("$root/$directory/*.yml") ?: [] as $file) {
      $relative = "{$prefix}config/$directory/" . basename($file);
      $data = Yaml::decode(file_get_contents($file)) ?? [];
      // What Drupal would not install, because something it needs is not
      // there, may take its schema from that something.
      foreach (['module', 'theme'] as $type) {
        foreach ($data['dependencies'][$type] ?? [] as $dependency) {
          if ($dependency !== $name && !$installed($type, $dependency)) {
            $line('skipped', $relative, '', "needs $type $dependency, which is not installed");
            continue 3;
          }
        }
      }
      $result = $checker->check($manager, basename($file, '.yml'), $data);
      if ($result === FALSE) {
        $line('problem', $relative, '', 'no schema');
      }
      elseif (is_array($result)) {
        foreach ($result as $key => $message) {
          $line('problem', $relative, (string) $key, (string) $message);
        }
      }
    }
  }
}
print "` + configSchemaDone + `\n";
`
}

// SchemaFinding is one problem in a module's default configuration.
type SchemaFinding struct {
	// File is relative to the module: config/install/x.yml, or
	// modules/demo/config/install/x.yml for a submodule.
	File string
	// Key is the config key, without the config name core prefixes it with;
	// "" when the problem is the whole file.
	Key string
	// Kind is "no schema", or "wrong type: <what core said>", or core's own
	// message when it is neither.
	Kind string
}

// SchemaReport is what the script found.
type SchemaReport struct {
	Findings []SchemaFinding
	// Skipped is each config/optional file not checked, and why.
	Skipped []string
	// Complete is whether the script ran to the end; an incomplete report is
	// never "no problems".
	Complete bool
}

// wrongType is core's message for a value of the wrong type.
var wrongType = regexp.MustCompile(`^variable type is .+ but applied schema class is .+$`)

// ParseSchemaReport reads the script's output.
func ParseSchemaReport(output string) SchemaReport {
	report := SchemaReport{}

	for _, line := range strings.Split(output, "\n") {
		line = strings.TrimRight(line, "\r")
		if line == configSchemaDone {
			report.Complete = true

			continue
		}
		fields := strings.Split(line, "\t")
		if len(fields) != 4 {
			continue
		}

		switch fields[0] {
		case "skipped":
			report.Skipped = append(report.Skipped, fields[1]+" ("+fields[3]+")")
		case "problem":
			report.Findings = append(report.Findings, SchemaFinding{
				File: fields[1],
				Key:  schemaKey(fields[2]),
				Kind: schemaKind(fields[3]),
			})
		}
	}

	return report
}

// schemaKey drops the "<config name>:" core prefixes each key with: the file
// already names it.
func schemaKey(key string) string {
	if _, after, found := strings.Cut(key, ":"); found {
		return after
	}

	return key
}

func schemaKind(message string) string {
	switch {
	case message == "missing schema":
		return "no schema"
	case wrongType.MatchString(message):
		return "wrong type: " + message
	default:
		return message
	}
}

// Describe is the report as lines for the console, and "" when there is
// nothing to say.
func (r SchemaReport) Describe() string {
	if !r.Complete {
		return ""
	}

	lines := []string{}
	if len(r.Findings) > 0 {
		lines = append(lines, fmt.Sprintf(
			"Warning: config schema: %d problem(s) in the module's default configuration "+
				"(a warning for now, not a failure):", len(r.Findings)))
		for _, finding := range r.Findings {
			where := finding.File
			if finding.Key != "" {
				where += " " + finding.Key
			}
			lines = append(lines, "  "+where+": "+finding.Kind)
		}
	}
	for _, skipped := range r.Skipped {
		lines = append(lines, "Config schema: not checked: "+skipped)
	}

	return strings.Join(lines, "\n")
}

// checkConfigSchema runs the schema check after a passing install and adds
// what it found to the result's output, without changing its status.
//
// Every way it can fail to run is said and is never a failure of the
// install: the install passed, and this is a second opinion about the
// configuration it wrote.
func (d *DdevContrib) checkConfigSchema(environment Environment, result check.Result) check.Result {
	scriptPath := filepath.Join(environment.ProjectPath, configSchemaScriptName)
	if err := filesystem.Write(scriptPath, []byte(ConfigSchemaScript(environment.ModuleName)), filesystem.ModeShared); err != nil {
		d.log("Warning: the config schema check could not run: " + err.Error())

		return result
	}
	defer func() { _ = os.Remove(scriptPath) }()

	process := d.runner.Capture(
		siteCLIFor(environment.ProjectPath).command("php:script", configSchemaContainerPath),
		environment.ProjectPath, checkTimeout,
	)
	report := ParseSchemaReport(process.Output)
	if !process.Succeeded() || !report.Complete {
		d.log("Warning: the config schema check did not finish, so the module's default " +
			"configuration was not checked against its schema:\n" + strings.TrimSpace(process.Output))

		return result
	}

	if described := report.Describe(); described != "" {
		d.log(described)
		result.Output = strings.TrimRight(result.Output, "\n") + "\n\n" + described + "\n"
	}

	return result
}
