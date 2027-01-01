package adapter

// The clean install is Drupal's own installer, driven non-interactively by a
// PHP script, on every core (#108).
//
// It was `drush site:install`, which Drush 15 no longer has. `dr install`, its
// obvious successor, is core's SQLite quick-start: it forces an SQLite
// database in sites/default/files and, measured on a real ddev project with
// core 11.5.1, reported "Drupal is already installed" over a MySQL database
// with no tables. install_drupal() is what site:install called underneath,
// and with ddev's settings.php already naming the database the installer
// skips its settings form and installs there — verified on the same project.
// One path for every core means the install does not depend on which CLI an
// environment has, and no longer needs Drush at all.

// siteInstallScriptName is the script's file name at the project root.
const siteInstallScriptName = ".upkeep-site-install.php"

// siteInstallContainerPath is where the script is in the web container.
const siteInstallContainerPath = "/var/www/html/" + siteInstallScriptName

// siteInstallDone is the script's last line. An installer that returns
// without throwing has finished, but a marker is what the caller can check
// without trusting that.
const siteInstallDone = "UPKEEP-SITE-INSTALL-DONE"

// SiteInstallScript installs Drupal with the minimal profile, in English,
// with an admin account whose password is "admin" — what site:install was
// asked for before. The web root is the project's web/ directory, as the
// throwaway project is configured.
const SiteInstallScript = `<?php

declare(strict_types=1);

$autoloader = require __DIR__ . '/vendor/autoload.php';
chdir(__DIR__ . '/web');
require_once 'core/includes/install.core.inc';

install_drupal($autoloader, [
  'interactive' => FALSE,
  'parameters' => ['profile' => 'minimal', 'langcode' => 'en'],
  'forms' => [
    'install_configure_form' => [
      'site_name' => 'Drupal',
      'site_mail' => 'admin@example.com',
      'account' => [
        'name' => 'admin',
        'mail' => 'admin@example.com',
        'pass' => ['pass1' => 'admin', 'pass2' => 'admin'],
      ],
      'enable_update_status_module' => NULL,
      'enable_update_status_emails' => NULL,
    ],
  ],
]);

echo "` + siteInstallDone + `\n";
`
