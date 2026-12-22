<p align="center">
  <a href="https://cipi.sh">
    <picture>
      <source media="(prefers-color-scheme: dark)" srcset="https://cipi.sh/brand/cipi-logo-dark.svg">
      <img src="https://cipi.sh/brand/cipi-logo.svg" alt="Cipi" height="56">
    </picture>
  </a>
</p>

# cipi-cli

Command-line interface for [Cipi](https://cipi.sh) — manage servers, apps, databases, backups, SSL certificates, deployments, PHP and Node runtimes, services, SMTP, healthchecks, disk usage, and an app's `cipi.yml` from the terminal.

## Installation

### From source

```bash
git clone https://github.com/cipi-sh/cli.git
cd cli
make build
sudo make install
```

### Download binary

Download the latest release for your platform from the [Releases](https://github.com/cipi-sh/cli/releases) page, then:

```bash
chmod +x cipi-cli-*
sudo mv cipi-cli-* /usr/local/bin/cipi-cli
```

## Quick start

### Mental model: one profile = one server

A **profile** is a named connection to a Cipi server (API endpoint + token).  
Use as many profiles as you have servers. The alias `servers` works like `profiles`.

```bash
cipi-cli prod apps list          # explicit profile
cipi-cli apps list               # uses the default profile
```

### 1. Add servers

Create a token on the Cipi host first (`cipi api token create`), then store it locally under a profile name:

```bash
cipi-cli api token add prod
cipi-cli api token add staging
# or: cipi-cli configure --profile prod
# or: cipi-cli profiles add staging
```

You will be prompted for:

- **Profile name** — alias for this server (e.g. `prod`, `staging`) if you omit it
- **API endpoint** — the URL of your Cipi API (e.g. `https://api.example.com`)
- **Token** — the Sanctum token from the server

Profiles are stored in `~/.cipi/config.json` (permissions `0600`). **On macOS the token is kept in the login Keychain** (service `sh.cipi.cli`, one item per profile) and `config.json` holds only the endpoint — Cipi Desktop reads the same items, so a server added in one is there in the other. Move the tokens of older profiles with `cipi-cli profiles keychain`; set `CIPI_NO_KEYCHAIN=1` to keep them in the file. On Linux the token stays in the file.  
Omitting the profile name does **not** write silently to `default` — you will be asked.

Non-interactive:

```bash
cipi-cli api token add prod --endpoint https://api.example.com --token "1|yourtoken..."
cipi-cli profiles add staging --endpoint https://staging.example.com --token "1|yourtoken..."
```

### 2. Manage servers

```bash
cipi-cli profiles                 # list servers (alias: cipi-cli servers)
cipi-cli profiles show prod       # inspect one server
cipi-cli profiles use prod        # set default server
cipi-cli profiles delete staging  # remove a local server profile (-y to skip confirm)
```

Deleting a profile only removes local credentials — nothing changes on the remote server.

### 3. Run commands

Prefix any command with the profile name to target that server:

```bash
cipi-cli prod apps list
cipi-cli staging apps show myapp
cipi-cli prod deploy myapp
cipi-cli prod ssl install myapp
cipi-cli status                   # overview of all profiles
cipi-cli status prod              # details for one server
```

After `cipi-cli profiles use prod`, you can omit the prefix:

```bash
cipi-cli apps list                # uses the default profile (prod)
```

Every command has detailed help:

```bash
cipi-cli --help
cipi-cli profiles --help
cipi-cli apps --help
cipi-cli deploy --help
```

## Local environment (Cipi Desktop)

On a Mac with Cipi Desktop, `cipi-cli local` drives the local environment run by its daemon, `cipid`: every project on `https://<name>.test` with the PHP version its `cipi.yml` asks for, next to MariaDB, MySQL, PostgreSQL, Valkey and a mail catcher matched to your servers. `local` is a reserved word — no profile can be called that.

```bash
cipi-cli local status                 # DNS, HTTPS, proxy, PHP, services
cipi-cli local link                   # this folder on https://<folder>.test
cipi-cli local park ~/Code            # every folder in ~/Code on <folder>.test
cipi-cli local sites                  # what is served, its PHP and where it comes from
cipi-cli local php                    # this site's PHP: cipi.yml, .php-version, pin or default
cipi-cli local php 8.5                # pin it ("auto" follows cipi.yml again)
cipi-cli local use 8.6                # default PHP of the environment
cipi-cli local services               # mariadb, mysql, pgsql, valkey, meilisearch, mail
cipi-cli local start pgsql
cipi-cli local db create shop --engine pgsql
cipi-cli local bind prod shop         # this site deploys to "shop" on "prod"
cipi-cli local open
```

cipid listens on `~/.cipi/local/cipid.sock` (`CIPI_LOCAL_SOCKET` to change it).

## Using cipi-cli from Go

The API client, the profiles and the local socket API are importable packages with no dependencies besides the standard library — Cipi Desktop's daemon is built on them:

- `github.com/cipi-sh/cli/pkg/api` — the REST API client (`api.NewClientForProfile("prod")`); it never writes to the terminal, async jobs report through `api.Reporter`
- `github.com/cipi-sh/cli/pkg/config` — profiles, with tokens in the macOS Keychain
- `github.com/cipi-sh/cli/pkg/local` — the types and client of cipid's socket API

## Commands

### Apps

```
cipi-cli apps list                          List all applications (ENV column: environment label)
cipi-cli apps show <name>                   Show application details
cipi-cli apps create [flags]                Create a new application
                                            --custom / --node: --db NAME creates a database with the app and links it
                                            --wordpress / --symfony / --rust / --go: WordPress, Symfony, Laravel Rust, Laravel Go from Git
                                            (5.18.0+; --engine picks its engine). A Laravel app has its own.
cipi-cli apps edit <name> [flags]           Edit an application
cipi-cli apps clone <name> --domain D       Copy an app as an app of its own [--name] [--branch] [--env] [--no-db]
                                            (a custom app with its files and databases: 5.26.0+)
cipi-cli apps status <name>                 Scheduler, processes, database and Valkey sizes, checks on the .env (5.26.0+)
cipi-cli apps delete <name> [-y]            Delete an application
cipi-cli apps suspend <name>                Suspend an application (HTTP 503)
cipi-cli apps unsuspend <name>              Bring a suspended application back online
cipi-cli apps logs <name> [flags]           Read application logs
cipi-cli apps fix-permissions <name>        Restore app home permissions (Cipi 5.2.1+)
cipi-cli apps artisan <name> [command...]   Run Artisan (async job, Cipi 5.0.3+)
cipi-cli apps run <name> [command...]       Run whitelisted command (Cipi 5.0.3+)
cipi-cli apps env show|set <name>           Read/update .env keys (Cipi 5.0.3+)
cipi-cli apps env order <name> KEY... [--after|--before KEY]  Move .env keys (5.13.0+)
cipi-cli apps auth show|create|update|delete  Manage shared auth.json (Cipi 5.0.3+)
cipi-cli apps basicauth status|enable|disable HTTP Basic Auth
cipi-cli apps disable-functions list|add <name> PHP functions disabled in the app's PHP-FPM pool (5.28.1+)
cipi-cli apps ini list <name>                The app's PHP settings (php.ini), with the server's value it follows (6.0.0+)
cipi-cli apps ini set <name> <key>=<value>… Set some in its PHP-FPM pool: upload_max_filesize=64M memory_limit=512M
cipi-cli apps ini unset <name> <key>…       Take them back: it follows the server again
cipi-cli apps sbom <name> [-o file]         What the release is made of: CycloneDX, SPDX (5.29.0+)
cipi-cli audit-log [--days] [--app] [--verify] The panel API's audit trail and its hash chain (API 1.57+)
cipi-cli apps node status|restart <name>    Node app status / blue-green restart (5.4.0+)
cipi-cli apps search enable|disable <name>  Meilisearch/Scout per app (5.2.2+)
cipi-cli apps webhook show <name>           Where a push goes, who answers it, automatic deploys [--show-secret] (5.24.0+)
cipi-cli apps webhook auto <name> on|off    A push deploys by itself, or is ignored (5.24.0+)
cipi-cli apps webhook rotate <name>         A new webhook secret, for any type of app (5.24.0+)
cipi-cli apps webhook recreate <name>       Recreate Git webhook [--rotate-secret] (5.0.6+)
cipi-cli apps deploy-key show <name>        The SSH key the app reads its repository with, where it is [--raw] (5.34.0+)
cipi-cli apps deploy-key regenerate <name>  A new deploy key [--manual] [-y] (5.34.0+)
cipi-cli run-commands [app]                 Whitelisted commands; with an app, what is worth running in it by its type
```

Alias: `app` → `apps`.

**Create flags:** `--user`, `--domain`, `--php`, `--repository`, `--branch`, `--custom`, `--docroot`, `--engine`, `--octane`, `--node`, `--framework`, `--node-version`, `--build`, `--start`, `--output`, `--health-path` (Node apps take no `--php`), `--node-build` (Laravel apps only: the asset build run inside every deploy before go-live, e.g. `--node-build "npm ci && npm run build"`; must start with npm/npx/yarn/pnpm/bun/node, `&&` and `;` allowed, no pipes/redirects/backticks/`$( )`, max 200 chars; requires Cipi 5.6.0+ / API 1.34+). The interactive flow offers an optional build command prompt for Laravel apps.

**WordPress, Symfony and Laravel Rust** (Cipi 5.23.0+ / API 1.52+): `apps create --wordpress`, `--symfony` or `--rust` (the same as `--framework wordpress|symfony|laravel-rust`). Each deploys from Git with zero downtime, so `--repository` is required, as for a Laravel app — a site uploaded over SFTP, with no repository, is `--custom`. WordPress: `--docroot web` for Bedrock, a MySQL/MariaDB database named like the app unless `--db NAME` or `--no-db`. Symfony: a database named like the app unless `--db NAME` or `--no-db` (`--engine` names its engine); `--worker` (the `async` transport, or `--worker=high,async`) and `--scheduler` make its Messenger workers with the app. Laravel Rust (experimental): a database unless `--no-db`, a queue worker and the scheduler unless `--no-queue` / `--no-scheduler`, `--ssr` for Inertia server-side rendering (one app per server); later `apps edit <name> --queue on|off --scheduler on|off --ssr on|off`. **Laravel Go** (experimental; Cipi 5.25.0+ / API 1.54+): `apps create --go` (or `--framework laravel-go`) takes what `--rust` takes — built with `go build` at every deploy, switched blue/green — `--ssr` gives each app an SSR server on a port of its own, and `--go-main ./cmd/server` names the main package when it is not the repository's root (`apps edit <name> --go-main …` later); `apps logs <name> --type go` reads its log. `apps list` has a `TYPE` column and `apps show` a `Type` line. Combinations the server would refuse (`--wordpress --custom`, `--rust --start …`) are refused before anything is sent.

**Shared directories and the deploy switch** (Cipi 5.26.0+ / API 1.55+): `apps create --shared-dirs public/uploads,var/data` keeps those directories in `shared/` and links them into every release, beyond what the type shares (`storage/` for Laravel, Laravel Rust and Laravel Go, `var/log` and `var/sessions` for Symfony, the uploads for WordPress) — for every type but custom; `apps edit <name> --shared-dirs …` sets the whole list (`none` for only what the type shares) for the next deploy. `--switch recreate` (Node SSR, Laravel Rust, Laravel Go) stops the serving release before the new one starts, for an app that cannot run twice — an SQLite file, a lock, a fixed port; `bluegreen` is the default. `apps show` says both.

**Clone and status** (Cipi 5.26.0+ / API 1.55+): `apps clone <name> --domain staging.example.com --env staging` copies a Laravel app (its `.env` without secrets, Octane, Reverb, search, a copy of the database) or a custom app — its files, and for each database one of its own whose user signs in with the source's password; the CLI lists them, and what in the copy still names the source's database. `--no-db` makes them empty. Node, Laravel Rust, Laravel Go, WordPress and Symfony apps are copied as a preview (`previews create`). `apps status <name>` (alias `apps health`) says how the app is doing inside: the scheduler's last run, the processes Supervisor runs for it, the size of its databases and Valkey, and what is wrong in its `.env` — APP_DEBUG on in production, a queue with no worker, Horizon not running, an SQLite file inside the release. `--json` prints it as the API gives it.

**PHP functions disabled for one app** (Cipi 5.28.1+ / API 1.56+): `apps disable-functions list <name>` shows the functions disabled in the app's PHP-FPM pool — web requests only: queue workers, artisan and cron run on PHP's CLI — and what Cipi's webhook pools disable; `apps disable-functions add <name> exec,shell_exec,system` adds them (an async job: the PHP-FPM of the app's PHP version restarts). Nothing is disabled unless you add it. Taking a function off the list is the server's: `sudo cipi ini disable remove <function> --app=<name>` — there is no remove here, and the API has none either.

**PHP settings (php.ini)** (Cipi 6.0.0+ / API 1.63+): `php ini` shows every setting of the server with its value and where it comes from — the server's own (written for every PHP installed, FPM and CLI: web requests, queue workers, artisan and cron alike), what Cipi writes for the server's RAM, or PHP's default; `apps ini list <name>` the same for one app, with the server's value it follows and whether it has one of its own in its PHP-FPM pool. `php ini set upload_max_filesize=64M max_input_vars=5000` and `apps ini set <name> memory_limit=512M` are async jobs: every pair is checked before any is written, PHP-FPM restarts once, and `post_max_size` and `memory_limit` are raised with an upload size they would cap — the command says so. `unset` takes a value back. Only the settings `php ini keys` lists can be written: `open_basedir`, `disable_functions`, `auto_prepend_file`, `extension` and the like are refused, with why. Resetting everything at once is the server's: `sudo cipi ini reset`.

**The deploy key of an app** (Cipi 5.34.0+ / API 1.62+): `apps deploy-key show <name>` prints the SSH key the app reads its Git repository with — alone on its line, to be copied; `--raw` prints the key and nothing else — its fingerprint, the repository, whether Cipi put it on the Git provider and, when it did not, where to add it. `apps deploy-key regenerate <name>` makes a new one: with a token for the provider saved on the server the new key is put on the repository first, checked, and the old one taken off. It asks first on a terminal and needs `-y` without one, and it is refused while a deploy of the app runs. **When the provider refuses the new key** — typically HTTP 404: the saved token may not manage that repository's deploy keys — nothing changes and the command says why and how to go on: `apps deploy-key regenerate <name> --manual` does not ask the provider at all — the key is made and printed, you add it to the repository's deploy keys, and deploys of the app fail until you do. As on the server, `apps deploy-key <name>` shows it and `apps deploy-key <name> --regenerate [--manual]` makes a new one. `show` needs the `apps-view` or the `deploy-manage` ability, `regenerate` `deploy-manage`.

**The SBOM of an app** (Cipi 5.29.0+ / API 1.57+): `apps sbom <name>` lists every component of the live release — read on the server from the files its package managers left in it, never fetched: Composer, `Cargo.lock`, the Go binary or `go.mod`, `package-lock.json`, WordPress core, plugins and themes — by ecosystem, with versions and licenses. `-o shop.cdx.json` writes the CycloneDX 1.6 document (what Dependency-Track, OSV-Scanner and Grype read), `--format spdx -o shop.spdx.json` SPDX 2.3; `--dev` adds development dependencies, `--release 20261209101500` reads a release still kept on the server. `--json` prints the document as the API gives it.

**The audit trail** (API 1.57+, ability `audit-view`): `audit-log` lists what was changed, read (an app's `.env`, the backup key) or refused through the panel, the API and MCP, newest first — the token, its address, the person it acted for, the app, the job; `--days 30`, `--app`, `--token`, `--event auth.denied`, `--status 4xx`, `--limit`. `audit-log --verify` walks its hash chain. cipi-cli tells the API who is behind the token (header `X-Cipi-Actor`, recorded as claimed): `CIPI_ACTOR` when set, else your OS user.

**Environments:** `--env` labels the environment of an app — `production` (the default), `staging` or any label of 1 to 32 lowercase letters, digits, `-` or `_` (`apps create --env staging`, `apps edit <name> --env staging`; the CLI rejects anything else before calling the server). `apps list` shows it in the ENV column and `apps show` as Environment (`production` when the server sends none), and it selects the file the `yml` commands read: `cipi-<env>.yml` first, then `cipi.yml`. Requires Cipi 5.8.0+ / API 1.36+; older servers drop the field, so after create/edit the CLI reads the app back and warns when the label did not stick.

When the create job completes the CLI prints the app credentials (SSH, database), deploy key, webhook and build. With Cipi 5.6.0+ / API 1.34+, `apps create` and `apps edit --repository/--branch` also report whether the deploy key can read the repository: reachable (with the branch), reachable but the branch is missing, or not readable (the first deploy will fail; git's error and the fix command to run on the server are shown). Older servers report nothing. With `--json`, the job result is printed as `{"data": …}`, `repository_access` and `build` included.

**Edit flags:** `--php`, `--repository`, `--branch`, `--domain` (rename primary domain; requires Cipi 4.6.2+ / API 1.9.0+), `--env` (environment label; requires Cipi 5.8.0+ / API 1.36+), plus Node flags above

**Logs flags:** `--type` (default `all`: nginx, php, worker, deploy, laravel), `--page` (default `1` = most recent), `--per-page` (default `50`, max `1000`; requires API 1.11.9+)

### The server's domain, webhooks without cipi/agent, previews

```
cipi-cli server domain                      The server's own wildcard domain (5.24.0+)
cipi-cli server domain set '*.example.com'  Set it: checks the DNS, issues the certificate [--no-ssl] [--skip-dns-check]
cipi-cli server domain sync                 Write every app's webhook endpoint again
cipi-cli server domain remove [-y]          Remove it
cipi-cli previews [app]                     Previews of a branch, of the server or of one app
cipi-cli previews create <app> <branch>     Create one [--db empty|copy|none] [--keep] [--no-deploy] [--no-ssl]
cipi-cli previews keep <preview> [on|off]   Keep it when its branch is deleted (or not)
cipi-cli previews delete <preview> [-y]     Delete it: address, certificate, database, files
```

One wildcard DNS record that points at the server — `*.example.com`, or a level down, `*.cipi.example.com` — and Cipi makes the names it needs under it (Cipi 5.24.0+, cipi/api 1.53+):

- **`webhooks.<domain>/<app>`** — the Git webhook of every app, answered by Cipi. A Laravel app deploys on push **without the `cipi/agent` package**; where the package is installed, its own webhook comes first. `apps webhook show` says which of the two answers (`Answered by`), the URL and whether the Git provider has it; `apps webhook auto <app> off` makes pushes ignored — the app then deploys only when asked — and `apps webhook rotate` makes a new secret for any type of app, printed when the server could not register it on the provider itself.
- **`<app>-<branch>-<random>.<domain>`** — a **preview** of a branch: an app of its own, made like the one it comes from (type, PHP, build, the `.env` without the app's own keys), with its own database (`--db empty`, the default, `copy` or `none`) and HTTPS. It deploys at every push to the branch and is removed when the branch is deleted from the repository, unless `--keep`. Its environment is `preview`, so `cipi-preview.yml` is read before `cipi.yml`. A preview is an app: `cipi-cli deploy`, `apps logs`, `apps env` work on it by its name. For Laravel, WordPress, Symfony, Node and Laravel Rust apps.
- **`api.<domain>`** — what `cipi api` suggests on the server when no domain is given.

`server domain set` and `remove` run as jobs: the server checks that `webhooks.<domain>` and a name nobody made both reach it before it changes anything, and a record that does not is the job's failure. Abilities: `apps-view` to read the domain and list previews, `nginx-manage` to change the domain, `apps-edit` for an app's webhook, `apps-create` / `apps-delete` for previews.

**A public repository that is not yours**: `apps create --public --repository https://github.com/org/repo.git …` (and `apps edit <name> --public` / `--no-public`). It is read over https, with no deploy key; only its owner can add a webhook to it, so pushes cannot deploy the app — `cipi-cli deploy <app>` does.

**Every type of app**: `apps env` and `deploy config` work on WordPress, Symfony, Node and Laravel Rust apps (cipi/api 1.53+); `run-commands <app>` lists what is worth running in an app of its type — `apps run myblog wp plugin list`, `apps run myapi php bin/console cache:clear`; and `apps logs <name> --type app` reads the application's own log whatever the app is (`laravel`, `symfony`, `wordpress`, `node`, `rust` by name).

### Domains

```
cipi-cli domains                            List every domain and alias across all apps
```

Alias: `domain` → `domains`.  
For managing aliases on one app, see **Aliases** below.

### Deploy

```
cipi-cli deploy <app> [-v|-vv|-vvv]         Trigger a deployment; -v… is the Deployer's verbosity (5.34.0+)
cipi-cli deploy status <app> [--tail N]     Running, queued or interrupted + the last run (5.8.4+)
cipi-cli deploy history <app> [--limit N]   Every recorded run of one app, newest first (5.9.0+)
cipi-cli deploy last                        The last run of every app (5.9.0+)
cipi-cli deploy rollback <app> [-y] [-v|-vv|-vvv]  Rollback to previous release
cipi-cli deploy unlock <app>                Unlock a stuck deployment, resume a paused commit
cipi-cli deploy config show|set <app>       Structured deploy.php options (5.0.3+)
                                            [--keep-releases N] [--build-timeout S] [--step-timeout S] [--migrate] [--node-build CMD] …
                                            --build-timeout / --step-timeout (5.18.0+): seconds the frontend build may run (60-3600,
                                            1800 unless set) and every other command of a deploy (60-1800, 300 unless set).
                                            A Node app takes --keep-releases, --predeploy-snapshot and these two.
cipi-cli deploy audit <app> [--days N]      Deploy audit ledger (5.4.0+)
```

`deploy status` says whether a deploy is running (with its phase, trigger, branch and how long ago it started), queued behind another one, or interrupted — a run that never ended with nothing running it, in which case the CLI points at `deploy unlock` — and prints the last finished run (result, release, duration, trigger, branch). With Cipi 5.13.0+ it also shows **Paused**: the commit whose automatic deploy failed, which the webhook does not deploy again by itself; the next push does, and so do a deploy that succeeds and `deploy unlock`. `--tail N` adds the last N lines of the deploy log (max 500). Requires Cipi 5.8.4+ / API 1.37+ and the `deploy-manage` ability.

`deploy <app> -v`, `-vv` and `-vvv` (also `--verbose`, `--verbose=1` to `3`; the same on `deploy rollback`) run the Deployer with that verbosity: `-vvv` shows every command it runs on the server, which is how to find the one a deploy is waiting on — a port closed between the server and the Git provider, for instance. What the deploy printed is shown when the job ends, whether it went well or not; it is in the deploy log like every other line, so while the deploy runs `deploy status <app> --tail 60` from another terminal shows it. Requires Cipi 5.34.0+ / API 1.62+ — an older server ignores the option — and no more than `-vvv` is sent.

`deploy history` lists the recorded runs of one app (`--limit`, default 30, max 500) and `deploy last` the last run of every app, `never deployed` for an app without one; with Cipi 5.26.0+ the COMMIT column has the commit of each release that went live and its title. Both require Cipi 5.9.0+ / API 1.39+ and the `apps-view` or `deploy-manage` ability.

### cipi.yml

```
cipi-cli yml <app>                          What applying the app's cipi.yml would change
cipi-cli yml plan <app>                     Same (aliases: show, status, diff)
cipi-cli yml apply <app> [-y]               Apply it (async job: preview + confirmation unless -y)
cipi-cli yml auto <app> [on|off|status]     Apply after every successful deploy (default: status)
```

The `cipi.yml` an app ships in its repository describes the server state it expects (aliases, www redirect, basic auth, redirects, proxies, PHP version and settings, limits, extra databases, workers, healthcheck, deploy options, crons, backups, post-deploy steps); these commands mirror `cipi yml` on the host and read the file of the live release, so commit it and deploy first. An app with an environment label (`apps create --env staging`) reads `cipi-<env>.yml` first and falls back to the shared `cipi.yml`, so one repository can ship a file per environment (Cipi 5.8.0+ / API 1.36+); `deploy.branch` in the file is the git branch the app deploys.

`yml plan` prints the environment label and the file in use (and says when a non-production app is on the shared `cipi.yml`), whether auto-apply is on, validation errors and warnings, the changes, the blockers (while any is listed, apply changes nothing) and what happens after the next deploy; it exits 1 when there is no file, it is not valid or something blocks the apply (`--json` prints the data and exits 0). `yml apply` previews the plan and asks before dispatching the `app-yml-apply` job (`-y` skips both), then prints the outcome — applied, unchanged, partial (with the failed changes), blocked, invalid or no-file — and exits 1 unless it is applied or unchanged; `--json` prints the job result as `{"data": …}`. `yml auto <app> on` covers CLI, panel and Git webhook deploys: anyone who can commit to the repository can then change the app's aliases, PHP settings, limits, workers, deploy branch and recipe, scheduled commands, databases and backup schedule (for a Node app also its mode, Node version, build and start commands), so the CLI says so and asks for confirmation unless `-y` is passed.

Requires Cipi 5.6.4+, API 1.35+ and the `yml-view` (plan, auto status) / `yml-manage` (apply, auto on|off) token abilities — existing tokens do not get them: create a token with them (`cipi api token create`). Cipi 5.6.4 is also the release that applies `cipi.yml` on Git webhook deploys when auto-apply is on.

### SSL

```
cipi-cli ssl install <app>                  Install Let's Encrypt certificate [--replace-custom]
cipi-cli ssl force <app>                    Re-apply HTTP → HTTPS redirect (4.8+)
cipi-cli ssl custom show <app>              The certificate of its own an app has: names, issuer, expiry (5.25.0+)
cipi-cli ssl custom install <app>           Install one, or the next one over it: --cert --key [--chain] (5.25.0+)
cipi-cli ssl custom remove <app>            Remove it: back to Let's Encrypt [-y] (5.25.0+)
cipi-cli ssl trust list                     The CAs of your own the server trusts (5.33.0+)
cipi-cli ssl trust add <ca.pem>             Trust one on the server [--name] (5.33.0+)
cipi-cli ssl trust remove <name>            Stop trusting it [-y] (5.33.0+)
cipi-cli ssl acme show                      Where new certificates are asked for (5.33.0+)
cipi-cli ssl acme set --server <url>        An ACME CA of your own [--eab-kid --eab-hmac] (5.33.0+)
cipi-cli ssl acme remove                    Back to Let's Encrypt (5.33.0+)
```

**A certificate of your own** — bought from a CA, issued by a company's CA, made by hand — is served instead of the Let's Encrypt one (Cipi 5.25.0+, cipi/api 1.54+, ability `ssl-manage`):

```
cipi-cli ssl custom install myapp --cert fullchain.pem --key privkey.pem
cipi-cli ssl custom install myapp --cert cert.pem --key key.pem --chain ca-bundle.pem
cipi-cli ssl custom show myapp
```

`--cert` is the certificate in PEM with its chain after it, `--key` its private key without a passphrase, `--chain` the CA's certificates when they are a file of their own. The files are read on your machine and sent in one request; the server hands the key to Cipi on standard input and keeps it nowhere else — it is never queued and never returned. What can be told from the files is refused before anything is sent (a key where the certificate goes, a key with a passphrase, a `.p12`); the server checks the rest — the key is the certificate's, the dates, the app's domain — and its refusal is the error, in its words. What it only warns about is printed after the result: an alias the certificate does not cover, an expiry within 30 days, a missing chain.

Nothing renews such a certificate: `ssl custom show` says how many days are left, and the next one is installed the same way. The Let's Encrypt certificate the app had stays on the server and keeps renewing — it is what `ssl custom remove` goes back to. `ssl install` leaves an app served with a certificate of your own as it is, and says so; `ssl install <app> --replace-custom` issues Let's Encrypt's over it.

**A private network** (Cipi 5.33.0+, cipi/api 1.61+, ability `ssl-manage`) — a server the internet cannot reach, whose apps, panels and Git server have certificates of your company's CA:

```
cipi-cli ssl trust add root-ca.pem
cipi-cli ssl acme set --server https://ca.internal:9000/acme/acme/directory
cipi-cli ssl acme show
```

`ssl trust add` puts the CA in the server's trusted CAs: curl and the post-deploy health check, PHP, Git, Composer and certbot on the server then trust what it signs. One CA certificate per name; a server's certificate or an expired one is refused by the server. `ssl acme set` asks every new certificate — apps, previews, panels — of the ACME server of that CA (step-ca, Vault PKI, EJBCA…) instead of Let's Encrypt, with `--eab-kid` and `--eab-hmac` when it asks for an external account binding; the server is asked for its directory first, so trust its root before. Each certificate renews where it was issued; `ssl acme remove` goes back to Let's Encrypt for new ones.

### WWW redirects

```
cipi-cli www status <app>                   Show www/apex redirect status
cipi-cli www add <app>                      Add www/apex counterpart alias
cipi-cli www force-to-root <app>            301 redirect www → apex
cipi-cli www force-from-root <app>          301 redirect apex → www
cipi-cli www clear <app>                    Clear www canonical redirect
```

### Redirects & proxies

```
cipi-cli redirect list <app>                List whole-app + path redirects (5.4.1+)
cipi-cli redirect set|unset|enable|disable <app>
cipi-cli redirect add|remove <app>          Path redirects (--from, --to)
cipi-cli proxies list|add|remove <app>      Prefix reverse proxies (5.4.1+)
```

Alias: `redirects` → `redirect`, `proxy` → `proxies`.

DNS for the app domain (and aliases) must already point to the server.

### Nginx directives

```
cipi-cli nginx show <app>                   Print the app's own nginx directives
cipi-cli nginx edit <app>                   Edit them in $VISUAL / $EDITOR, on this computer
cipi-cli nginx set <app> --file <path>      Replace them with a file's content (- for stdin)
cipi-cli nginx reset <app>                  Remove them
```

Headers, caching, limits, rewrites, `location` blocks of your own: Cipi keeps them and includes them in the app's server block, so they survive every change of the vhost (Cipi 5.14.0+, cipi/api 1.44+, abilities `nginx-view` / `nginx-manage`). The server tests every change with `nginx -t` before the reload; a refused text changes nothing and the reasons are printed line by line — `edit` then offers to open the editor again on your text.

From the API a **subset of nginx's language** is taken: no `access_log` or `error_log` with a path, `include`, `listen`, `server_name`, `*_pass`, certificates; `root` and `alias` only under the app's home. Reverse proxies and redirects are the commands above; the whole language is `cipi nginx edit <app>` on the server.

### HTTP/2 and HTTP/3

```
cipi-cli nginx http2                        HTTP/2 on or off, and the nginx it runs on
cipi-cli nginx http2 on                     HTTP/2 for every HTTPS vhost of the server
cipi-cli nginx http2 off                    Back to HTTP/1.1 over TLS  (-y)
cipi-cli nginx http3                        HTTP/3 on or off, the vhosts that answer it, 443/udp
cipi-cli nginx http3 on                     HTTP/3 (QUIC, 443/udp) for every app with a certificate
cipi-cli nginx http3 off                    The apps answer over TCP only  (-y)
cipi-cli nginx wildcards                    Names under another app's wildcard, held until they have HTTPS of their own (5.23.0+)
cipi-cli nginx wildcards --sync             Write the guard again from what nginx loads (a vhost changed by hand)
```

A server Cipi installs answers HTTP/1.1 over TLS, with nginx's HTTP/2 and HTTP/3 code out of reach. Each of the two is one setting for the whole server, off until turned on (Cipi 5.22.0+, cipi/api 1.51+, abilities `firewall-view` / `firewall-manage`). **HTTP/2**: every HTTPS vhost — the apps, the panel, its API. **HTTP/3**: QUIC on 443/udp for every app with a certificate; the server opens the port in its firewall — unless a Zero Trust lock keeps 80/443 closed, which closes it with them — and tells browsers with `Alt-Svc`. The panel and its API stay on TCP, and a firewall in front of the server (the provider's) has to let 443/udp through too.

The server tests nginx before it reloads and puts every file back when nginx refuses or does not open the port. It turns neither on over an nginx that cannot do it or lacks the latest security fixes: the reason is shown as the server said it, and there is no `--force` from here. `status` says where 443/udp stands (`open`, closed with 80/443 by Zero Trust, not filtered, closed), which apps on HTTPS were left out, and whether nginx is patched and updated every night. `--json` prints `protocols` as the API gives it.

### Page cache

```
cipi-cli cache                              Every app: cache on or off, pages kept, space taken
cipi-cli cache show <app>                   One app: on or off, time kept, pages and bytes now
cipi-cli cache on <app> [--ttl 10m] [--size 256m] [--storage disk|memory] [--exclude '/cart*,/feed'] [--deploy-clear=false]
cipi-cli cache off <app>                    Every request runs PHP again; the cached pages are deleted
cipi-cli cache ttl <app> <time>             How long a page is kept: 30s, 10m, 1h, 7d
cipi-cli cache storage <app> [memory|disk]  Where the pages are kept: a tmpfs of its own, or the disk (5.20.0+)
cipi-cli cache exclude <app>                The paths of its own the app never caches
cipi-cli cache exclude <app> add '/cart*' /feed
cipi-cli cache exclude <app> remove /feed   --all for none of its own
cipi-cli cache exclude <app> set '/cart*,/feed'
cipi-cli cache cookies <app>                The cookies of its own that keep a request out of the cache (6.0.0+)
cipi-cli cache cookies <app> add wmc_current_currency 'pll_*'
cipi-cli cache cookies <app> remove <name>  --all for none of its own
cipi-cli cache cookies <app> set 'pll_*,currency'
cipi-cli cache clear <app>                  Delete the cached pages now
cipi-cli cache purge <app> <page>...        Delete some pages only: /blog/post/, '/blog/*', a URL of the app (5.18.0+)
cipi-cli cache object show <app>            WordPress: the object cache — Valkey, keys, reads found, the step left (5.20.0+)
cipi-cli cache object on <app> [--memory 64mb]
cipi-cli cache object flush <app>           Empty it
cipi-cli cache object off <app>             Its lines leave wp-config.php, its Valkey goes
```

`cache purge` leaves the rest of the cache warm. A path is that page on every domain and alias of the app, http and https, with its `?utm_…` variants; a trailing `*` is every page under it (quote it); a URL is that page on that domain only. Up to 500 at once (cipi/api 1.48+). From the app's own code: the WordPress plugin [cipi-sh/cache-wp](https://github.com/cipi-sh/cache-wp) and the PHP package [cipi-sh/cache-php](https://github.com/cipi-sh/cache-php).

The page cache is nginx's: it keeps the page PHP made and answers the next visitors with it, without running PHP at all — `fastcgi_cache` for an app on PHP-FPM (Laravel, WordPress, any PHP app), `proxy_cache` for one on Octane (Cipi 5.17.0+, cipi/api 1.47+, abilities `nginx-view` / `nginx-manage`).

It is **not OPcache**. OPcache is on already on every Cipi server and keeps PHP's compiled code in memory: PHP no longer parses its files at every request, but it still runs — WordPress boots, loads its plugins, asks the database and builds the same page again for every visitor. With the page cache none of that happens for a page that is kept: it comes back in about a millisecond, and a small server holds a traffic peak that would have filled its PHP pool.

Never cached: anything but GET and HEAD, signed-in visitors (WordPress, WooCommerce carts, PHP and Laravel sessions), an `Authorization` header, `/wp-admin`, `wp-login.php`, `/wp-json`, a query string (tracking parameters apart), and whatever the app marks `private` / `no-cache` or gives a cookie. A Laravel app marks every response `no-cache, private` by default, so it caches only the routes it marks public itself. `X-Cache-Status` in the response says `HIT`, `MISS`, `BYPASS`, `EXPIRED` or `STALE`.

**In memory** (`cache storage <app> memory`, Cipi 5.20.0+, cipi/api 1.50+): a tmpfs of the app's own on the same folder — for a slow or shared disk, where every new page is a write next to the database's. Its size and a quarter more of RAM at most, empty after a reboot; every cache in memory together may take a quarter of the server's RAM, and more is refused with the numbers. A link with tracking parameters only (`?fbclid=…`, `?gclid=…`, `?utm_…`) is one cached copy for all of them, apart from the page without parameters.

**The WordPress object cache** (`cache object`, Cipi 5.20.0+, cipi/api 1.50+, abilities `services-view` / `services-manage`): what the page cache never answers — wp-admin, signed-in visitors, carts — keeps in memory what WordPress would ask MariaDB again at every request. The app gets a Valkey of its own (a memory limit, the least recently used keys evicted, nothing saved to disk) and Cipi writes its `WP_REDIS_*` lines in wp-config.php, as the app's user; in WordPress, install Redis Object Cache and press *Settings → Redis → Enable Object Cache*. No password ever travels through the API.

Cipi empties the cache after every successful deploy and rollback. In a deploy script, a cron or a plugin of your own — on the server, as the app's user:

```
sudo /usr/local/bin/cipi-cache-clear <app>
```

### Aliases

```
cipi-cli aliases list <app>                 List aliases
cipi-cli aliases add <app> <domain>         Add an alias
cipi-cli aliases remove <app> <domain> [-y] Remove an alias
```

Alias: `alias` → `aliases`.

### Databases

```
cipi-cli db engines                         List DB engines + default (4.8+); SERVER says MySQL where `cipi db switch mysql` ran (5.13.0+);
                                            says when no database server is on the machine (5.34.0+)
cipi-cli db install <engine>                Install an engine: mariadb|pgsql (5.0.6+)
cipi-cli db uninstall <engine>              Replace a database server with the other one, or remove it: mariadb|mysql|pgsql
                                            [--plan] [--switch | --remove] [--force] [--no-dump] [-y] (5.34.0+)
cipi-cli db list                            List all databases (engine, size, app)
cipi-cli db create <name> [--engine] [--app] Create a database, optionally shown as an app's
cipi-cli db link <database> <app>           Tie a database to an app (5.9.0+)
cipi-cli db unlink <database>               Remove that tie (5.9.0+)
cipi-cli db delete <name> [-y]              Delete a database (API < 1.19 only)
cipi-cli db backup <name>                   Create a backup; prints the dump file on the server
cipi-cli db restore <name> --file <path>    Restore from a .sql.gz on the server [-y]
cipi-cli db restore <name> --upload <file>  Upload a local .sql / .sql.gz and restore it [-y] (5.9.0+)
cipi-cli db upload-limits                   Largest dump, chunk size and extensions the server takes (5.9.0+)
cipi-cli db password <name> [-y]            Regenerate password and update .env
cipi-cli db anonymize <app> --email <addr>  Request an anonymized dump via cipi/agent
cipi-cli db anonymize download <url> [-o F] Download the dump from the signed link
```

Aliases: `database`, `dbs` → `db`.  
API 1.19+ removed database deletion and setting the default engine: use `cipi db delete` / `cipi db default` on the host.

**Uninstalling a database server** (Cipi 5.34.0+ / API 1.62+, ability `dbs-manage`): `db uninstall <engine>` does one of two things. It **replaces** the server of port 3306 with the other one — MariaDB with MySQL, MySQL with MariaDB (`--switch`) — only on a server with no databases and no apps there, because data is not converted. Or it **removes** the server (`--remove`), for a machine whose apps read their database elsewhere, like RDS: a last dump of every database is kept, the data directory is moved aside (not deleted), the command-line clients stay, and the default engine moves to the other engine when there is one. The name is the server that runs: `mariadb` or `mysql` for port 3306, `pgsql`.

```bash
cipi-cli db uninstall mariadb --plan            # what would happen: databases, apps, what is possible
cipi-cli db uninstall mariadb                   # on a terminal: the plan, then you choose — replace, remove, or cancel
cipi-cli db uninstall mariadb --remove --yes    # no MariaDB on the machine any more
cipi-cli db uninstall mariadb --switch --yes    # MySQL in its place (an empty server only)
```

On a terminal the plan is shown before anything is asked, and replacing is offered only when it is possible. Without a terminal nothing is ever implicit: `--switch` or `--remove`, with `--yes`. A removal is refused while the `.env` of an app still reads this server, unless `--force` — on a terminal you are asked, with the names of those apps, which stop working; `--no-dump` skips the last dump, and is what a server that does not answer any more needs. The job is waited for, then the command prints where the dumps are, where the data directory went and the default engine afterwards. Once no database server is left, `db engines` says *No database server on this machine* (`"local": false` in `--json`); `db install <engine>` puts one back.

**App link:** `db create --app <app>` and `db link <database> <app>` show a database as an app's — `db list` gets an APP column (`shop (own)` for the app's own database, `shop (linked)` for a linked one) and `apps show` a Databases line. It is a label: the database keeps its own user and password and stays when the app is deleted; a database is linked to one app at most, and `db unlink` removes the tie. `--engine` picks the engine when the name exists on both. Requires Cipi 5.9.0+ / API 1.39+ and `dbs-manage`; on an older server `--app` is dropped, so after `db create --app` the CLI reads the list back and warns when the label did not stick.

**Restore:** `db restore` needs exactly one of `--file` (a `.sql.gz` already on the server, e.g. the file `db backup` printed) or `--upload` (a local `.sql` or `.sql.gz`). An upload is sent in chunks with a progress indicator, restored, and deleted on the server when the restore ends; a chunk that fails on a network or server error is sent again up to three times, and Ctrl-C cancels the upload on the server. The size limit is the server's (`db upload-limits`, 2 GB unless configured otherwise) — copy a larger dump to the server and use `--file`. The content must match the name: a `.sql.gz` must be gzip-compressed, a `.sql` must not. `--upload` requires Cipi 5.9.0+ / API 1.39+.

#### Anonymized dumps (cipi/agent)

`db anonymize` talks to the [cipi/agent](https://github.com/cipi-sh/agent) package installed in a Laravel app, not to the Cipi API: it reads the app URL (`APP_URL`, else `https://<primary domain>`) and `CIPI_ANONYMIZER_TOKEN` from the app `.env` through the API (`apps-view` + `apps-env` abilities), then calls `POST /<CIPI_ROUTE_PREFIX>/db` on the app. The agent runs the job in the app queue and emails a signed download link valid 15 minutes.

```bash
# one-time setup on the app
cipi-cli apps artisan myapp cipi:service anonymize --enable
cipi-cli apps artisan myapp cipi:generate-token anonymize
cipi-cli apps artisan myapp cipi:init-anonymize      # then edit /home/<user>/.db/anonymization.json

# request a dump, then download it from the link in the email
cipi-cli prod db anonymize myapp --email dev@example.com
cipi-cli db anonymize download "<signed url>" -o myapp.sql
cipi-cli db anonymize download "<signed url>" -o - | mysql -u root myapp_local
```

**Anonymize flags:** `--email` / `-e` (prompted if omitted), `--url` (override the app base URL, e.g. when the app redirects to `www`), `--token` (override the bearer token)  
**Download flags:** `--output` / `-o` (`-` for stdout), `--force` / `-f` (overwrite)

### Backups

```
cipi-cli backup                             Status (same as backup status)
cipi-cli backup status                      Destinations, profiles, last runs, what no profile covers
cipi-cli backup runs [--profile P]          The runs each destination holds, per profile
cipi-cli backup run [profile]               Start a run now, in the background
cipi-cli backup verify [profile]            Check that the newest run opens (async job)
cipi-cli backup profile add <name> --dest local,s3 [flags]
cipi-cli backup profile edit <name> [flags]
cipi-cli backup profile enable|disable <name>
cipi-cli backup profile remove <name> [-y]
cipi-cli backup destination test [name]     Can the server reach each destination; exits 1 when one fails
cipi-cli backup configure                   Set up backups on the server (5.19.0+)
cipi-cli backup destination add|edit|key|remove …        S3 buckets (5.19.0+) and SFTP servers (5.18.0+), on a par
cipi-cli backup key show|rotate             The encryption key (5.19.0+)
cipi-cli backup prune [--profile P] [--dry-run]          Apply the retention now (async job, 5.19.0+)
```

Aliases: `backups` → `backup`, `profiles` → `profile`, `destinations` / `dest` → `destination`, `backup list` → `backup runs`.

The server backups of `cipi backup` on the host. A profile says what a run takes, when, where to and for how long it is kept; `backup status` shows each profile with its schedule, retention, last run and state (enabled, disabled, overdue, running), the reason of a failed run, and the apps and databases no enabled profile covers. `backup run` only starts the run — follow it with `backup status`. `backup verify` waits for the job and prints what the server reported.

**Profile flags:** `--scope all|files|db`, `--apps`, `--databases`, `--exclude-databases`, `--exclude-tables` (comma-separated names or globs, e.g. `--exclude-tables "*.jobs,*.sessions"`), `--exclude-paths` (paths left out of the app archives, relative to the app: `storage/app/uploads,*.mp4`, `shop:public/media` for one app only — Cipi 5.13.0+ / API 1.43+), `--every 30m|6h|1d` or `--cron "0 2 * * *"` (not both), `--dest local,s3,<named>` (required on `add`), `--keep`, `--keep-days`, `--keep-weeks`, `--encrypt` (client-side AES-256; `--encrypt=false` turns it off). `profile edit` sends only the flags you pass; an empty exclusion list (`--exclude-tables ""`, `--exclude-paths ""`) clears it. The three `--keep` flags are one retention policy: giving any of them sets the others to 0, so pass together the ones you want.

Setting backups up and their destinations: below (*Backups set up from here*, *Backups to SFTP*). `backup fetch` (download and decrypt a run) and `profile remove --purge` are run on the server.

Requires Cipi 5.9.0+, API 1.39+ and the `backups-view` (status, runs) / `backups-manage` (everything else) token abilities — existing tokens do not get them.

### PHP

```
cipi-cli php list                           Installed versions, FPM status, default (5.0.6+)
cipi-cli php install <version>              Install PHP 8.3 / 8.4 / 8.5 / 8.6
cipi-cli php ini                            The server's PHP settings (php.ini): value, and where it comes from (6.0.0+)
cipi-cli php ini keys                       What can be set, and what cannot with why
cipi-cli php ini set <key>=<value>…         Set some for every PHP installed, FPM and CLI: upload_max_filesize=64M
cipi-cli php ini unset <key>…               Take them back: PHP's own default again
cipi-cli octane show <app>                  Octane: which PHP answers requests, which runs the rest (5.17.0+)
cipi-cli octane php <app> <version>         Put an Octane app on a PHP version, by its number
cipi-cli octane restart <app>               Restart Octane on its build and check that it answers
cipi-cli octane builds                      The FrankenPHP build of every Octane app (5.10.0+)
cipi-cli octane upgrade [app]               Newest FrankenPHP build on the app's own PHP
```

Switching the default PHP version and removing versions are host-only (`cipi php switch|remove`).

An **Octane** app runs two PHP: the one built into its FrankenPHP binary answers the requests, the server's `php<X.Y>` runs Composer, artisan, cron and the queue workers. `octane show` prints both and, when they differ, the command that puts them on one. `octane php <app> 8.5` takes the version by its number, as for any other app: the FrankenPHP build that carries it is activated (and fetched from FrankenPHP's releases when the server has none), Octane is restarted and checked — the previous build comes back when it does not answer — then the rest of the app moves. That PHP has to be installed on the server (`php install`). Requires Cipi 5.17.0+, cipi/api 1.47+ and `php-view` / `php-manage`.

A server installed before Cipi 4.5.4 can still have PHP 7.4–8.2. `php list` shows them marked `(legacy)`: the apps on them keep running and can be moved to a current version (`apps edit <app> --php 8.5`), and no app can be created on or moved to one — the API answers `422`.

### Server services & SSH keys

```
cipi-cli services list [name]               System services and status (5.0.6+)
cipi-cli services restart <name>            Restart a service (nginx, mariadb, …)
cipi-cli valkey                             Valkey per app: own, shared, external (5.17.0+)
cipi-cli valkey isolate <app> [--no-copy] [-y]   Give an app its own Valkey instance
cipi-cli valkey isolate --all [-y]          The same for every app still on the shared instance
cipi-cli valkey share <app> [-y]            Move it back to the shared instance
cipi-cli valkey restart <app>               Restart an app's own instance
cipi-cli valkey flush-shared [-y]           Empty the shared instance and change its password
cipi-cli ssh-keys list                      Authorized keys of the cipi user (5.0.6+)
cipi-cli ssh-keys add [key] [--file F]      Add a public key (inline or from a .pub file)
cipi-cli ssh-keys remove <id> [-y]          Remove a key by id
```

Aliases: `service` → `services`, `ssh` → `ssh-keys`.

**Valkey per app:** a Laravel app keeps cache, sessions and queues in Valkey. On the server's shared instance every app holds the same password, so each can read and write the others' keys; an app with an instance of its own cannot. `valkey isolate` copies the app's keys with the app in maintenance mode for the seconds that takes, switches its `.env` and restarts its workers (`--no-copy` starts it empty). Once nobody is left on the shared instance, `valkey flush-shared` empties it and changes its password — the new one stays on the server (`cipi credentials`): no password ever travels through the API. Requires Cipi 5.17.0+, cipi/api 1.47+ and `services-view` / `services-manage`.

### SMTP notifications

```
cipi-cli smtp show                          Current SMTP config (password never shown, 5.0.7+)
cipi-cli smtp set [flags]                   Configure; omitted flags keep current values
cipi-cli smtp test                          Send a test email
cipi-cli smtp enable|disable                Toggle notifications
cipi-cli smtp delete [-y]                   Remove the configuration
```

**Set flags:** `--host`, `--port` (587), `--user`, `--password` (required the first time), `--from`, `--to`, `--tls` (default on), `--enabled` (default on), `--no-test`

### Healthchecks

```
cipi-cli health list                        All configured app healthchecks (5.0.7+)
cipi-cli health show <app>                  One app's healthcheck and state
cipi-cli health set <app> [--url] [--expect] Enable/update (default https://<domain>/up, 200)
cipi-cli health unset <app>                 Disable
cipi-cli health check <app>                 Run now; exits 1 when unhealthy
```

### Metrics & health history

Cipi 5.11.0+ with cipi/api 1.41.0+ (abilities `metrics-view`, `metrics-manage`).

```bash
cipi-cli metrics                                  Server and apps now, last-hour trend, uptime 24h/30d, recent events
cipi-cli metrics show [--app shop] [--metrics cpu,mem_mb] [--range 7d]
cipi-cli metrics uptime [shop] [--range 30d]      Uptime, minutes down, incidents, per day
cipi-cli metrics events [--app] [--source deploy] [--range 7d] [--limit 50]
cipi-cli metrics settings                         Collector, database, retention, heartbeat, OpenMetrics
cipi-cli metrics retention --raw 7 --rollup 30 --resolution 15 --events 90
cipi-cli metrics probe on|off                     Probe each app's healthcheck URL every minute
cipi-cli metrics collector on|off
cipi-cli metrics heartbeat set <url> [--every 1]  An outside service alerts when the calls stop
cipi-cli metrics heartbeat off|test
cipi-cli apps basicauth agent <app> [public|protected]   cipi/agent routes outside basic auth or not
```

### Notifications

Cipi 5.12.0+ with cipi/api 1.42.0+ (abilities `notifications-view`, `notifications-manage` — or `smtp-view`, `smtp-manage`). Every enabled trigger reaches every enabled channel.

```bash
cipi-cli notifications                                  Channels (SMTP first) and how many triggers are on
cipi-cli notifications add slack ops --url https://hooks.slack.com/services/… [--test]
cipi-cli notifications add telegram oncall --token 123456:ABC… --chat-id -1001234
cipi-cli notifications add resend mail --api-key re_… --from alerts@example.com --to ops@example.com
cipi-cli notifications add webhook siem --url https://example.com/hooks/cipi --secret '…'
cipi-cli notifications add smtp --host … --user … --password … --from … --to …
cipi-cli notifications update <id> [--to …] [--clear-secret] [--enable|--disable]   Flags left out (secrets too) are kept
cipi-cli notifications enable|disable|remove <id>
cipi-cli notifications test [<id>|all]                  Exits 1 when the channel refuses it
cipi-cli notifications triggers                         Every trigger by category, on or off
cipi-cli notifications triggers off deploy_success ssh_login
cipi-cli notifications triggers all-off --except deploy_fail,backup_fail,health_fail
cipi-cli notifications triggers reset
cipi-cli notifications settings                         The time zone and the server name notifications use (5.17.0+)
cipi-cli notifications timezone Europe/Rome             The Time line of every notification ("server": the server's own)
cipi-cli notifications server-name production           "production (vmi12334)" instead of the hostname alone (--clear: back)
```

Types: smtp, resend, ses, slack, discord, mattermost, googlechat, telegram, ntfy, pushover, webhook. `cipi-cli smtp …` keeps working.

### Status

```
cipi-cli status                             Global overview — one row per server
cipi-cli status <profile>                   Full details for one server
cipi-cli <profile> status                   Same, via profile prefix
```

Global columns: NAME, IP, CPU, RAM, HDD, APPS, SVC, CIPI, API.  
API is the installed cipi/api release (`Cipi API` in the detail view); servers on cipi/api older than 1.39.1 do not report it and show `—`.  
Requires the API token ability `status-view` (`GET /api/status`, same data as `cipi status` on the host).

### Disk

```
cipi-cli disk                               Disk usage: the server filesystem, then every app (GB and %)
cipi-cli disk db                            Every database per engine, in MB
```

Aliases: `dbs`, `databases` → `disk db`.  
The figures of `cipi disk` on the host: an app is its home (releases, shared storage, logs) plus its database, largest first; the LIMIT column shows the soft limit set with `cipi app limits <app> --disk=<GB>` and flags apps over it. `disk db` lists MariaDB and PostgreSQL databases in MB, Valkey databases with their keys and memory, Meilisearch indexes with their documents. Sizes are measured by the server when asked, so the CLI waits up to three minutes. Requires Cipi 5.5.2+ (API sudoers), API 1.33+ and the `disk-view` ability.

### Jobs

```
cipi-cli jobs show <id>                     Show job status
cipi-cli jobs wait <id>                     Wait for a job to complete
cipi-cli run-commands                       List whitelisted app run binaries (5.0.3+)
```

Alias: `job` → `jobs`.  

`jobs show` and `jobs wait` need the ability the job was created under (cipi/api 1.36.1+): `deploy-manage` for a deploy, `dbs-manage` for a database password, `apps-create` for an app create, and so on. The token that queued a job can always read it; any other gets `404 Job not found`.
Most write commands wait for jobs automatically; use these to inspect a job by ID. When a job fails, the CLI prints the reason the server recorded; with `--json`, `jobs show` and `jobs wait` include the job's `output` when the server sends it.

### Search, Node, and host insights

```
cipi-cli search status                      Meilisearch status (5.2.2+)
cipi-cli node list                          Installed Node runtimes (5.4.0+)
cipi-cli node install <major>               Install a Node major, e.g. 24 (5.9.0+)
cipi-cli node upgrade [major] [--restart]   Latest patch of one major, or of every installed one (5.9.0+)
cipi-cli node default <major|system>        Set the server-wide Node (5.9.0+)
cipi-cli node remove <major> [-y]           Remove a Node major (5.9.0+)
cipi-cli rust status                        The Rust toolchain, pinned toolchains, Laravel Rust apps (5.23.0+)
cipi-cli rust install | update | prune      Stable Rust; the latest stable; remove toolchains no app builds with
cipi-cli rust clean <app>                   Remove a Laravel Rust app's build cache
cipi-cli go status                          The server's Go, the Laravel Go apps and the Go each runs on (5.25.0+)
cipi-cli go install | update                The latest stable Go; apps are rebuilt by their next deploy
cipi-cli go clean <app>                     Remove a Laravel Go app's module cache and build cache
cipi-cli monitor                            System monitor checks (5.3.0+)
cipi-cli packages                           Optional host packages: the catalog and what is installed
cipi-cli packages install <id>              Install an entry, e.g. browsershot, libreoffice (5.14.0+)
cipi-cli packages remove <id> [-y]          Remove an entry, and only what nothing else needs (5.14.0+)
cipi-cli zt                                 Zero Trust status: Cloudflare Tunnel (5.3.0+) and the mesh network — Tailscale, NetBird (5.18.0+)
cipi-cli zt join <tailscale|netbird>        Put the server on a mesh network (5.18.0+)  [--key-file --hostname --tags --control-url --direct --adopt …]
cipi-cli zt lock <ssh|http> [-y]            Close SSH, or 80/443, to the world: open on the mesh only (5.18.0+)
cipi-cli zt unlock <ssh|http>               Reopen it (5.18.0+)
cipi-cli zt ssh <on|off>                    Tailscale SSH (5.18.0+)
cipi-cli zt leave [-y]                      Take the server off the network: reopens what the locks closed (5.18.0+)
```

`zt` reads both sides of Zero Trust. Cloudflare Tunnel publishes the sites; a mesh network — Tailscale or NetBird — is how the people who run the server reach it. The tunnel's lines come first (state as Cloudflare sees it, locks, how many hostnames); then the mesh: connected or not and the client's own word for why, the server's address and name on the network, peers online, the node key's expiry (Tailscale), the command to SSH in over it and the last SSH login the server saw come over the mesh, whether port 22 and 80/443 are closed to the world, the server's warnings, how this client reaches the server (`via mesh`, `tunnel`, `public`…) and, on `refused` lines, what the server would not do from here and why. `--json` has everything the server said, hostnames and Access included.

**The mesh is managed from here too** (Cipi 5.18.0+, cipi/api 1.48+, ability `zt-manage`); Cloudflare's tunnel is changed at the server's shell (`cipi zt`).

```bash
cipi-cli zt join tailscale --tags cipi          # asks for the auth key; a tagged machine's key never expires
cipi-cli zt join netbird --key-file ~/nb.key --control-url https://netbird.example.com
cipi-cli zt                                     # the address on the network: ssh cipi@100.x.y.z once, from a device of it
cipi-cli zt lock ssh                            # port 22 from the network only
cipi-cli zt lock http                           # 80/443 too — private sites, or sites published through Cloudflare
cipi-cli zt unlock http
cipi-cli zt leave
```

- **`zt join`** installs the client on the server, signs in and lets the mesh through the firewall; it closes nothing and takes a minute or two. The key is asked for at a prompt, read from `--key-file`, or given with `--key` (which leaves it in the shell's history); the server uses it once and keeps it nowhere. `--adopt` takes a client that is already installed and connected on the server. Options: `--hostname`, `--control-url` (a Headscale, a self-hosted NetBird), `--direct` (also open the client's UDP port), `--accept-dns`, `--accept-routes`, and for Tailscale `--tags`, `--ssh`, `--reauth`.
- **`zt lock ssh|http`** asks for confirmation (`-y` skips it). **The server refuses what would lock people out, and says why** — there is no `--force` over the API: `ssh` until sshd has accepted a login that came over the mesh, while the node key can expire, with the firewall off, or with Tailscale SSH on; `http` while an app renews its certificate over HTTP-01, and when this client reaches the API on the public address the lock would close. For that last one, point the profile's endpoint at the server's mesh name or address (or at its hostname on the Cloudflare tunnel) and run it again.
- **`zt leave`** is refused when this client reaches the server over the mesh itself; that is done at the server's shell.
- **`zt ssh on|off`** is Tailscale SSH: the tailnet's policy says who signs in. Tailscale only.

`zt-manage` is as strong as `ssh-manage` — whoever holds it can put the server on a network of their own. A token made with a list of abilities does not have it until it is created again with `zt-manage` in the list; a `--full-access` token has it.

`node install|upgrade|default|remove` are async jobs and take even (LTS) majors only — the CLI rejects anything else before calling the server. `node upgrade --restart` moves the SSR apps on the upgraded runtime to the new binary blue/green; without it they take it at their next deploy. Requires Cipi 5.9.0+, API 1.39+ and the `node-runtimes-manage` ability — existing tokens do not get it.

`packages install|remove` are async jobs on the server's **closed catalog** (Cipi 5.14.0): `image-optimizers`, `avif`, `ffmpeg`, `imagemagick`, `poppler-utils`, `browsershot` (the libraries and fonts the Chrome Puppeteer downloads needs — Chrome itself comes with `npm install puppeteer` in the app), `fonts-cjk`, `pdftk`, `libreoffice` (headless), `pandoc`, `tesseract`, and the security scanners [Hackly](https://github.com/andreapollastri/hackly) runs: `sec-recon` (nmap, dig, whois) and `sec-gitleaks` from Ubuntu; `sec-nuclei`, `sec-zap`, `sec-nikto`, `sec-wpscan`, `sec-trivy`, `sec-semgrep`, `sec-checkov` as upstream releases Cipi pins by version and SHA-256. The list shows what each entry brings (`ffmpeg, ffprobe`, or *libraries*), its VERSION (`ubuntu`, or the pinned one — `2.16.1 → 2.17.0` when an older one is installed) and, for a partial install, what is missing — `install` completes a partial entry and updates an outdated one. `remove` asks for confirmation unless `-y`; a library entry keeps whatever other software still uses. Requires Cipi 5.14.0+, API 1.44+ and the `packages-manage` ability.

### Backups to SFTP

```
cipi-cli backup destination add <name> --host <h> --user <u> [--port 22] [--path <dir>]   An SFTP destination (5.18.0+)
cipi-cli backup destination edit <name> [--host] [--port] [--user] [--path] [--new-key]
cipi-cli backup destination key <name>           The public key the remote must accept
cipi-cli backup destination test [name]          Write and remove a file there
cipi-cli backup destination remove <name> [-y]   One no profile uses (its archives stay)
```

A server reached over SSH is a backup destination next to `local` and the S3 ones: a VPS with a user of its own for backups, a **Hetzner Storage Box** (`--port 23`), a NAS. Cipi makes a key for it on the server and prints its public half with how to install it — `ssh-copy-id -p 23 -s …` for a Storage Box, the `authorized_keys` line elsewhere. No password is asked for or sent; only SFTP is asked of the remote. A profile names it like any other: `--dest local,box`.

### Backups set up from here

```
cipi-cli backup configure                                       On the server: the local folder and a nightly profile
cipi-cli backup destination add <name> --bucket <b> --key <id> [--region R] [--endpoint URL] [--use P,…]   An S3 bucket
cipi-cli backup destination add <name> --host <h> --user <u> [--port 22] [--path <dir>] [--use P,…]        An SFTP server
cipi-cli backup destination edit <name> [--bucket] [--key] [--region] [--endpoint URL|none] [--use P,…]
cipi-cli backup key show                                        The encryption key (logged and notified on the server)
cipi-cli backup key rotate [-y]                                 A new key for the runs to come
cipi-cli backup prune [--profile P] [--dry-run]                 Apply the retention now
```

Backups start on the server: `configure` sets up the local folder and a nightly profile that keeps every app and database there. **S3 buckets and SFTP servers are then destinations on a par**, each with a name (`s3`, `offsite`, `sftp`, `box`…); `--use default` sends those profiles there too (Cipi 5.19.1+). **A secret key is never a flag** (it would stay in the shell's history): it is asked at a prompt, not shown as it is typed, or read from the first line of `--secret-file <path>` or of standard input (`--secret-stdin`), and sent once — the server reads it on its standard input, and no answer carries it back. On a change, a key or a secret left out stays as the server has it; a new `--key` asks for the secret that goes with it. **Every bucket is reached with its keys before anything is saved.** `--endpoint` for every provider but AWS: Hetzner `https://fsn1.your-objectstorage.com`, Cloudflare R2 `https://<account-id>.r2.cloudflarestorage.com` (`--region auto`), DigitalOcean `https://fra1.digitaloceanspaces.com`, Backblaze B2 `https://s3.eu-central-003.backblazeb2.com`, Scaleway `https://s3.fr-par.scw.cloud`, MinIO. The local and temp folders are set on the server. Requires Cipi 5.19.0+, API 1.49+ and `backups-manage`.

### How the server updates Cipi

```
cipi-cli updates                                        What is set, trusted, waiting (5.18.0+)
cipi-cli updates --delay 12h                            Wait before installing a new release (hours, days; off)
cipi-cli updates --verify on --fingerprint SHA256:…     Only releases signed by a trusted key
cipi-cli updates --verify off --delay off
```

Both safeguards are off by default: every night the server installs the latest Cipi, as before. **Signed releases are not available yet**: Cipi releases are not signed at the moment, so the server refuses `--verify on` and `updates` says so — use `--delay` meanwhile. Once they are, `--verify on` installs a release only when its tag `v<version>` is signed by a key the server trusts and points at what was downloaded; the first trust takes the fingerprint of a shipped key, compared with the one published at [cipi.sh](https://cipi.sh/docs/self-update#signers). `--delay` installs a new release once the server has seen it for that long. Starting an update is not done from cipi-cli. Abilities `updates-view`, `updates-manage`.

### Transfers between servers

```
cipi-cli sync push [app...] --to <profile>      Send apps to another server of yours and import them there (5.18.0+)
cipi-cli sync push [app...] --host <address>    …to a server that is not a profile (it must trust this server's key)
                                                [--port 22 --with-db --with-storage --keep-trust -y]
cipi-cli sync check <host> [--port 22]          Can this server send to that one: key accepted, Cipi answers
cipi-cli sync key [--raw]                       This server's sync key
cipi-cli sync trust [key]                       Let another server send apps here  [--from <profile> | --key-file <file>]
cipi-cli sync untrust [key]                     Take that key back out             [--from <profile> | --key-file <file>]
```

`sync` copies apps from one Cipi server to another — a move to a bigger machine, production copied onto staging, a second server kept ready. **The server of the profile in use is the source**: it exports the apps (settings, `.env`, deploy recipe, workers, crons — and databases and uploaded files when asked), encrypts the archive, sends it over SSH and has the target import it. Apps that are not on the target are created there; apps that are, updated. Nothing is removed or stopped on the source, and DNS is yours to move.

```bash
cipi-cli prod sync push --to staging --with-db            # every app of prod, onto the server of the staging profile
cipi-cli prod sync push shop blog --to staging --with-db --with-storage
cipi-cli prod sync push --to new --host 10.0.0.12         # same, over a private address
cipi-cli prod sync push shop --host 203.0.113.9           # a server that is not a profile
```

- **`--to <profile>` does the preparation**: this server's key is added on the target, the way is checked, the transfer runs, and the key is taken out again when it ends — whatever its end. `--keep-trust` leaves it, for transfers that repeat; a key that was trusted before is left where it was. The address is the host of that profile's endpoint unless `--host` names another (a private or mesh address, or the real one of a server whose API sits behind a proxy).
- **`--host` alone** is for a server this client has no profile for. It has to trust the source first: `cipi-cli sync key` here, `cipi sync trust` there.
- **Nothing starts before a check**: the source is asked whether the target accepts its key and runs a Cipi that can take the transfer, and the answer is said in words — not trusted yet, no SSH answer at that address, a host key that changed, SSH but no Cipi, a Cipi too old. `sync check` asks the same without sending anything.
- **Encryption is the server's**: the archive is encrypted (AES-256) with a passphrase the source makes for that one transfer and hands to the target over the same SSH connection. There is no flag for it: it is never shown and never passes through this client or the API. The archive is removed from both servers when the import ends.
- **`--with-db`** dumps the databases on the source and restores them on the target, **replacing the database of an app that is already there**. **`--with-storage`** adds each app's `shared/storage`, which can be large. Without either, an app arrives with its settings and an empty database.
- **Laravel and custom apps travel; Node apps are skipped** — `cipi sync` does not recreate them yet. Create them on the target (`apps create --node …`): the code comes from Git with the first deploy.
- The transfer is an async job, followed for up to two hours; its output is printed when it ends. `-y` skips the confirmation.
- **`sync trust` gives the holder of that key a shell as `cipi` on the server**: only the key of a server of yours. `--from <profile>` reads the key from that server, so nothing is copied by hand: `cipi-cli staging sync trust --from prod`.

Requires Cipi 5.18.0+ on both servers, cipi/api 1.48+ and the `sync-manage` ability — on the source, and on the target for `--to`, `trust` and `untrust`. `sync-manage` is as strong as `ssh-manage`: whoever holds it can have the server send its apps, databases included, to a host of their choosing. Exports to a file (`cipi sync export|import|list`) stay at the server's shell.

### AWS: SES and S3 for an app

```
cipi-cli aws [status]                       AWS on the server: EC2, account, role, metadata guard, apps with SES or S3 (5.30.0+)
cipi-cli aws status <app>                   An app's SES identity (DKIM records to add, sandbox, quota) and bucket
cipi-cli aws policy                         The IAM policies to create once, with the server's account filled in
cipi-cli aws install                        Set up AWS on the server: the role checked, only root may use it
cipi-cli aws mail <app> on --domain D       Send the app's mail through SES [--force] — off: the earlier settings back
cipi-cli aws storage <app> on               Its files on a bucket of its own [--public=avatars/,media/] [--force]
cipi-cli aws storage <app> sync             Copy existing files to the bucket --from=<folder in ~/shared> [--to=<prefix>]
cipi-cli aws storage <app> off              Back to the server's disk; the bucket and its files stay
cipi-cli aws doctor <app>                   What the app's code still needs (Composer packages, WordPress plugins); exits 1 if anything
cipi-cli aws keys <app> rotate              A new access key for the app's IAM user; the old one is deleted
```

For Laravel, Symfony and WordPress apps on a Cipi server that runs on EC2. Once per server: `aws policy` prints the IAM policies — `cipi-app-boundary`, the most any app may ever do, and `cipi-server`, for the role attached to the instance, plus `cipi-server-lambda` for the same role when apps go on [Lambda](#lambda-a-laravel-app-on-aws-lambda) — create them in the AWS console, attach the role, then `aws install`. It checks the role and turns on the metadata guard, a firewall rule that lets only root reach the instance metadata, so no app can borrow the role.

```bash
cipi-cli aws mail shop on --domain=example.com            # then add the three CNAME records `aws status shop` lists
cipi-cli aws storage shop on --public=avatars/            # private but for avatars/
cipi-cli aws storage shop sync --from=storage/app/public --to=avatars/
cipi-cli aws doctor shop                                  # aws/aws-sdk-php, league/flysystem-aws-s3-v3, …
```

- **Each app gets an IAM user of its own** (`cipi-<app>`), held by that boundary, with its key written where the app reads it: Laravel `MAIL_MAILER=ses`, `FILESYSTEM_DISK=s3`, `AWS_BUCKET`; Symfony `MAILER_DSN=ses+api://…`, `AWS_BUCKET`; WordPress the settings of WP Offload SES and WP Offload Media (`.env` for Bedrock, Cipi's block in `wp-config.php` otherwise). Keys an app already has for AWS are refused unless `--force`.
- **The bucket** is `cipi-<app>-<random>` in the server's region, with versioning (old versions kept 30 days), ACLs off and HTTPS only; anyone may read only what is under the `--public` prefixes. Running `on` again with other prefixes replaces them.
- **A new SES account is in the sandbox**: it sends only to verified addresses until AWS grants production access (the SES console). `aws status <app>` says so.
- `sync` copies, never deletes, and resumes when run again; it is followed for up to two hours. A classic WordPress copies `wp-content/uploads` without `--from`.
- **Off is not delete.** `mail off` and `storage off` put the app's earlier settings back; the identity, the bucket and its files stay. Deleting them, and removing AWS from the server, is the server's shell only: `sudo cipi aws mail|storage <app> destroy --confirm=<app>`, `sudo cipi aws uninstall`.

Requires Cipi 5.30.0+, cipi/api 1.58+ and the abilities `aws-view` (status, policy, doctor) and `aws-manage` (the rest).

### AWS: the database on RDS, the cache on ElastiCache, the jobs on SQS

```
cipi-cli aws database <app> on              Copy the app's database to RDS and use it there [--dedicated] [--class=db.t4g.micro] [--storage=20] [--no-copy|--replace] [--force]
cipi-cli aws database <app> off --yes       Back to the database on the server, as it was; the one on RDS stays
cipi-cli aws cache <app> on                 Cache (and --sessions) on ElastiCache for Valkey [--dedicated] [--class=cache.t4g.micro] [--no-sessions]
cipi-cli aws cache <app> off                Back to Valkey on the server
cipi-cli aws queues <app> on --names=a,b    Jobs on SQS queues of the app's own, each with a dead-letter queue
cipi-cli aws queues <app> off               Back to the app's own queue connection; the queues stay
cipi-cli aws instances                      The RDS and ElastiCache instances of the server, and the apps on each
```

On a server set up with `aws install` (Cipi 5.32.0+, cipi/api 1.60+).
- **Setup.** `aws policy` prints a fourth policy, `cipi-server-data`, to attach to the role, and the boundary's `AppQueues` statement for SQS.
- **Instances.** One RDS instance and one ElastiCache instance per server are shared by the apps, as MariaDB and Valkey are on the server; `--dedicated` gives an app one of its own. An instance is created on first use, which takes 5 to 15 minutes; it is followed for up to two hours, and it costs by the hour (`aws instances`).

```bash
cipi-cli aws database shop on                  # Laravel in maintenance during the copy
cipi-cli aws cache shop on --sessions          # everyone signs in again once
cipi-cli aws queues shop on --names=default,pdf
cipi-cli aws status shop                       # where each one is, the jobs waiting
```

- **The database** uses the engine and version of the server (MariaDB, MySQL or PostgreSQL), so the copy is a dump and a restore. The app gets a database, a user and a password of its own, read over TLS by Laravel.
  - WordPress and Symfony have no maintenance mode: copying them needs `--force`.
  - `--no-copy` switches without copying. A later move refuses to copy over what RDS already holds without `--replace`.
  - `off --yes` goes back to the database on the server, as it was: what the app wrote on RDS since then stays there.
- **The cache**: on the shared instance the app's user reaches only its keys, so `php artisan cache:clear` is refused there; `--dedicated` reaches everything.
- **The queues** are `<queue>-cipi-<app>`, each with a dead-letter queue after 5 receives; the first name is the default queue. Laravel's workers of those queues read SQS. Refused with Horizon.
- **Deleting** a database, a cache, queues or an instance is the server's shell only: `sudo cipi aws database|cache|queues <app> destroy --confirm=<app>`, `sudo cipi aws instances destroy <id> --confirm=<id>`.

Abilities: `aws-view` for `instances` and `status`, `aws-manage` for the rest.

### Lambda: a Laravel app on AWS Lambda

```
cipi-cli serverless [status]                Lambda on the server: subnet, NAT, proxy, ports open to the functions, apps (5.31.0+)
cipi-cli serverless status <app>            Mode, version live and its release, routes; in primary mode the certificate's DNS records and CloudFront
cipi-cli serverless doctor <app>            What the app still needs (Bref packages, sessions not on files, vendor/ size…) [--mode=primary]; exits 1 if anything
cipi-cli serverless enable <app> --mode=offload --routes=/pdf/,/exports/   Those prefixes on Lambda [--memory=1024] [--timeout=30] [--concurrency=10]
cipi-cli serverless enable <app> --mode=primary                            The whole app behind CloudFront [--assets=build,favicon.ico] [--routes-vps=/exports/] [--origin=host]
cipi-cli serverless deploy <app>            The release live on EC2, to Lambda — checked before it goes live [--force]
cipi-cli serverless env sync <app>          The .env to SSM, then a version that reads it
cipi-cli serverless logs <app>              The function's CloudWatch logs [--since=1h] [--function=web|artisan]
cipi-cli serverless eject <app>             A serverless.yml for plain Bref, on standard output
cipi-cli serverless cutover <app>           Primary: checks CloudFront, then the CNAME records to set
cipi-cli serverless failback <app>          Primary: the A records back to the server
cipi-cli serverless disable <app>           Functions, secrets, routes and CDN removed; the app stays on the server
cipi-cli serverless setup [--nat=gateway]   The functions' network (enable does it the first time); --nat=gateway: an AWS NAT gateway
```

A Laravel app on AWS Lambda with Bref, driven from its Cipi server: the database, Valkey, the queues and the scheduler stay there, and every deploy and rollback of the app moves Lambda with it. Needs `aws install` first, and two changes in IAM: the Lambda statements in `cipi-app-boundary` and the `cipi-server-lambda` policy on the role (`aws policy` prints both). The app needs `bref/bref` 3, `bref/laravel-bridge` and `bref/secrets-loader`.

```
cipi-cli serverless doctor shop
cipi-cli serverless enable shop --mode=offload --routes=/pdf/,/exports/ --memory=2048 --timeout=120
cipi-cli serverless logs shop --since=30m
```

- **offload**: nginx sends the prefixes to a signing proxy on the server, which invokes the function; every header reaches the app, its own bearer tokens included. Requests up to about 4 MB, up to 900 seconds.
- **primary**: CloudFront → API Gateway → the function, the assets of `public/` on S3, `--routes-vps` and Let's Encrypt back to the server. The first `enable` asks for the certificate: `status` lists its DNS records; once they are in place, `enable` again creates CloudFront. Try the CloudFront URL, then `cutover` (it checks, then prints the CNAME records — DNS is yours to change). `failback` prints the records back. Up to 28 seconds per request.
- **Secrets** go to SSM Parameter Store; the function has references to them. After changing `.env`: `env sync`.
- `enable`, `disable`, `deploy`, `env sync` and `setup` are followed for up to two hours (CloudFront takes a quarter of an hour to go).
- artisan on Lambda and removing Lambda from the server are the server's shell only: `sudo cipi serverless run <app> -- <args>`, `sudo cipi serverless uninstall`.

Requires Cipi 5.31.0+, cipi/api 1.59+ and the abilities `serverless-view` (status, doctor, logs, eject) and `serverless-manage` (the rest).

### Cipi 6: security in front of an app

```
cipi-cli shield                             Every app and what protects it
cipi-cli shield show <app>                  Its rules: rate, ip, block, bots, waf
cipi-cli shield apply <app> <rules.json>    Any of them at once — a file, - for standard input, or '{…}'; a part left out stays
cipi-cli shield harden <app>                The rules that fit the kind of app (adds, takes nothing away)
cipi-cli shield events <app> [--action=blocked|would-block|flagged] [--limit=50] [--path=/login]
cipi-cli shield top <app> [--range=24h]     Who and what the WAF met most
cipi-cli shield test <app> <path> [--method=POST] [--data='a=1'] [--agent=…] [--ip=…]
cipi-cli shield off <app>                   Every rule gone, the WAF off
cipi-cli waf [install|upgrade|restart]      The engine itself (Coraza) — one for the server
cipi-cli waf failure open|closed            What happens to requests when the engine fails

cipi-cli secscan                            Every app: scanned or not, when, what was found
cipi-cli secscan on <app> [--profile=standard] [--schedule=weekly] [--at=03:30] [--notify=issues] [--engines=standard]
cipi-cli secscan scan <app> [--profile=quick|standard|deep]
cipi-cli secscan issues <app> [--severity=high] [--status=open] [--category=…]
cipi-cli secscan issue <app> <code> ack|fixed|false-positive|reopen [--note='…']
cipi-cli secscan report <app> [id]          The last report, or one by id — JSON with --json
cipi-cli secscan page <app> <id> --format=html --out=report.html
cipi-cli secscan tools [install|update]     The engines: Trivy, Gitleaks, Nuclei, WPScan, Nikto, Semgrep, ZAP
cipi-cli secscan wpscan-token               Asked for, or --token-stdin: never an argument
cipi-cli encryption                         Encryption at rest: its state, and nothing else
```

`shield apply` tests nginx before it is reloaded: rules it refuses change nothing. A WAF goes to `detect` first — `shield events <app> --action=would-block` shows what it would have stopped — and to `block` once that is clean. The scanner probes only the server's own apps, through 127.0.0.1; an issue keeps its code (`SHOP-12`) from scan to scan. The `pentest` profile, which submits forms, runs only with `--profile=pentest --pentest-confirmed`. Removing the WAF engine and everything about a disk's key (`cipi encryption enable|unlock|passphrase`) are the server's shell.

### Cipi 6: a balancer, and a deploy without a gap

```
cipi-cli balancer create <name> <backend>... --domain=<domain> [--method=least-conn] [--health=/up] [--aliases=a,b]
cipi-cli balancer create <name> <backend>... --tcp --port=3307 [--health-tcp] [--allow=10.0.0.0/8] [--proxy-protocol]
cipi-cli balancer show <name>               Backends and their state, method, health check, canary
cipi-cli balancer ssl <name>                A certificate for its name
cipi-cli balancer apply <name> <config.json>   Any of: backends, method, health, canary, routes, options…
cipi-cli balancer drain|undrain <name> <backend>
cipi-cli balancer maintenance <name> on|off
cipi-cli balancer stats <name>
cipi-cli balancer deploy <name> <app>       A deploy on every backend, one at a time
cipi-cli balancer deploy <name> <app> --server 10.0.0.11=web1 --server 10.0.0.12=web2 [--only=web1] [--dry-run]
```

A balancer lives on one server; each backend is a Cipi server with a profile of its own here. `balancer deploy` takes a backend out, deploys on it through its own panel, puts it back and waits until it passes its check before it touches the next: the name never stops answering. Which profile is which backend is found — a profile named as the backend's label, or whose address is the backend's — or said with `--server <backend>=<profile>`; a backend nobody answers for stops the command before anything is done. A deploy that fails stops the round and puts that backend back on the release it had (`--keep-drained` leaves it out): the backends before it run the new release, the ones after it the old. A backend found drained is deployed on and left as it was; the last one serving is deployed on without being taken out.

### Cipi 6: mail and storage for the apps

```
cipi-cli mailer install <hostname> [--port=587] [--implicit=465|off]
cipi-cli mailer check [domain]              Can this server deliver? Is each domain's DNS right?
cipi-cli mailer port <port> [--implicit=…]  The port clients sign in on — another where a provider blocks 587
cipi-cli mailer access <address>... | access-open
cipi-cli mailer domain add <domain> [--limit=5000]    Its DKIM key, the records to publish, its first user
cipi-cli mailer domain show|limit|rotate|remove <domain>
cipi-cli mailer user add|password|remove <user@domain>
cipi-cli mailer relay set <host> --user=<user> [--port=587] [--password-stdin] | relay off
cipi-cli mailer test <from@domain> <to>
cipi-cli mailer queue [flush|delete <id>|clear]
cipi-cli mailer log [--hours=24] [--domain=…] [--lines=100]

cipi-cli storage install                    Garage, one node: S3 on 127.0.0.1:3900
cipi-cli storage bucket create <name> [--quota=20G] [--max-objects=…]
cipi-cli storage bucket show|quota|delete <bucket>
cipi-cli storage link <bucket> <app> [--scope=read|write|read-write] [--no-env]
cipi-cli storage unlink <bucket> <app>
cipi-cli storage key create|show|delete <name>
cipi-cli storage allow <bucket> <key> [--scope=read|write|read-write|full] | deny <bucket> <key>
cipi-cli storage lifecycle <bucket> [--expire-days=30] [--prefix=tmp/] [--abort-days=7] | lifecycle-off <bucket>
cipi-cli storage cors <bucket> <origin>... | cors-off <bucket>
cipi-cli storage public <bucket> --domain=<domain> | private <bucket>
cipi-cli storage endpoint <domain> | endpoint-off
```

A password or a key's secret is printed by the command that made it, once — `mailer domain add`, `mailer user add|password`, `storage key create` — with the lines for a Laravel app's `.env`. A relay's password is asked for, or read with `--password-stdin`: it is never an argument. Delivery to the recipients is always their port 25: the port chosen here is the one clients sign in on; where the server's own provider blocks 25, `mailer check` says so and `mailer relay set` sends through a provider's SMTP. `storage link` gives each app a key of its own on the same bucket: a multi-tenant project shares its storage, not its credentials. Garage has no IAM policies, no versions of an object and no object lock — add the buckets to a backup profile (`cipi backup profile add … --scope=storage --buckets=…` on the server). Removing either service, and a bucket to or from a file, are the server's shell.

### Cipi 6: what an app answers, what it is doing, its data

```
cipi-cli optimizer init <app>               A starter optimizer.json in the app's home
cipi-cli optimizer preview <app> <path> [--rules=rules.json]   A page before and after, nothing applied
cipi-cli optimizer apply <app> [rules.json] With a file: written and applied. Without: the one in the app's home
cipi-cli optimizer on|off <app> · versions <app> · rollback <app> [version]
cipi-cli optimizer tm <app> <lang> · tm-set <app> <lang> <entries.json> · missing <app> [--lang=it]
cipi-cli optimizer images <app> [--formats=webp,avif] [--quality=80]

cipi-cli traffic [--range=24h] · traffic show <app> [--range=1h] [--top=20] · traffic timing [on|off]
cipi-cli analytics on <app> [--retention=12] [--anonymize] · analytics show <app> [--range=30d | --from= --to=]
cipi-cli analytics off <app> [--purge] · analytics purge <app> [--before=2026-01-01] · analytics geo [update]

cipi-cli db pitr [on --days=7 | off | base [database]]
cipi-cli db pitr points <database>          How far back it can go
cipi-cli db pitr recover <database> --ago=15m | --to='2026-12-18 14:30:00' [--as=<new name>]
cipi-cli db slowlog [on --seconds=0.5 | off | clear] · db slowlog digest [--app=shop] [--range=24h]

cipi-cli wp · wp status <app> · wp update <app> [--what=plugins] [--only=a,b] · wp rollback <app> [snapshot] · wp login <app>
cipi-cli docker add <name> --preset=mailpit|gotenberg|rabbitmq|mongodb [--app=<app>] [--env NAME=value] · docker show|env|logs|remove <name>
cipi-cli docker add <name> --image=vendor/name:tag --port=8080 [--volume=/data] [--command='…']      any image
cipi-cli docker stage <name> compose.yml|- [--env NAME=value] · docker add <name> --staged [--env NAME=value]   a Compose project from a file
cipi-cli docker key <name> · docker add <name> --git=<repository> [--branch=…] [--path=…]              …or from Git
printf '%s' "$TOKEN" | cipi-cli docker login <registry> --username=<user> --password-stdin · docker logout <registry>
cipi-cli swap [resize 2G | on | off | swappiness 10]
cipi-cli ssh-port move <port> · ssh-port confirm · ssh-port revert
cipi-cli real-ip [cdn bunny | proxy <address>... | tunnel | url <https://…> | proxy-protocol <address>...]
cipi-cli cache params <app> [param...] · cache warm <app> on|off [--max=50] · cache warm-now <app>
cipi-cli log-forward [test]
```

A recovery never writes over the database that is there: it makes a new one, with a user of its own, and the command prints its name and password. `ssh-port move` opens the new port beside the old one; without `ssh-port confirm` the server goes back by itself. A Docker service — a preset, an image, or a Compose project whose file the server reads and checks before anything runs (`docker stage` says what it would run, or each reason it will not) — is published on 127.0.0.1 only; a compose file goes as its text, and a registry's token only on standard input. Each of these checks its values before a request is made, with the patterns the API itself uses, and `--json` prints the API's answer as it is.

### Banned addresses: lift one ban, or all

```
cipi-cli ban list [--from=recidive]         Who fail2ban and CrowdSec keep out, by jail, with what is left of each ban
cipi-cli ban check <ip>                     Where one address is banned now, and until when (5.31.0+)
cipi-cli ban lift <ip>                      Every ban of the address: each jail that holds it, and CrowdSec (unban: the same)
cipi-cli ban lift <ip> --from=recidive      That ban only (5.31.0+): a jail — recidive, sshd, any other — or crowdsec
```

fail2ban's `sshd` jail bans after failed SSH logins; `recidive` keeps out, for a week, an address banned again and again within a day. `ban lift <ip> --from=recidive` is `fail2ban-client set recidive unbanip <ip>` on the server, without a shell there; the other bans of the address stay, and the server says where. Lifting a ban in a jail also clears the address's record there, so its next ban starts short. The address and the source are checked before anything is sent; a range goes with `--from=crowdsec` only.

Requires the abilities `firewall-view` (list, check) and `firewall-manage` (lift); `check` and `lift --from` need Cipi 5.31.0+ and cipi/api 1.59+.

### IP whitelist

```
cipi-cli ip-whitelist show                  Show API client IP allowlist (5.0.8+)
cipi-cli ip-whitelist set <entries...>      Replace whitelist (* = allow all)
cipi-cli ip-whitelist add|remove <ip>
cipi-cli ip-whitelist allow-all
```

### Configuration & servers (profiles)

```
cipi-cli api token add [profile]            Add/update API token for a named profile
cipi-cli configure [--profile NAME]         Add/update a server profile (endpoint + token)
cipi-cli profiles                           List configured servers
cipi-cli profiles list                      Same as bare profiles
cipi-cli profiles add [name]                Add/update a server profile
cipi-cli profiles show [profile]            Show one or all server profiles
cipi-cli profiles use <profile>             Set the default server (alias: default)
cipi-cli profiles delete <profile> [-y]     Delete a local server profile
```

Aliases:

- `servers` / `server` → `profiles`
- `profiles use` → `profiles default`
- `configure list|show|delete|default` → prefer the `profiles` equivalents

Always pass a profile name (`prod`, `staging`, …) when adding credentials — otherwise the CLI prompts for one.

### Update

```
cipi-cli update                             Update the CLI to the latest release
cipi-cli update --force                     Reinstall even if already up to date (allows downgrade)
```

Aliases: `self-update`, `upgrade`.

Downloads the matching binary from GitHub Releases (highest semver, not GitHub’s “latest” flag), verifies its SHA-256 checksum, and replaces the running binary in place. If installed in a system path (e.g. `/usr/local/bin`), run `sudo cipi-cli update`.

### Shell completion

```
cipi-cli completion install                 Auto-detect shell and install completion
cipi-cli completion install --shell zsh     Install for a specific shell (zsh|bash|fish)
cipi-cli completion zsh                     Print script only (same for bash / fish)
```

Writes the script under `~/.cipi/completions/` (or fish’s completions dir) and, for zsh/bash, appends a source line to your rc file. Reload the shell afterwards.

### Other

```
cipi-cli version                            Print version and build time
cipi-cli --help                             Root help
cipi-cli <command> --help                   Command help
```

## Global flags

| Flag         | Description                           |
| ------------ | ------------------------------------- |
| `--json`     | Output in JSON format (for scripting) |
| `--no-color` | Disable colored output                |

## Async operations

Write operations (create, edit, delete, deploy, SSL, etc.) are asynchronous on the Cipi API. The CLI automatically polls for job completion and displays a spinner while waiting. If you prefer to handle polling manually, use `cipi-cli jobs show <id>` or `cipi-cli jobs wait <id>`.

**How long it waits:** as long as the server lets the job run, and a minute more — two hours for `deploy` (the frontend build of a release alone has 30 minutes, and up to an hour where the app asks for it), ten minutes for every other command. A job the API stops there ends as failed and the CLI says why. If the wait itself is over first, the command says that the job is still running and how to pick it up again: `cipi-cli jobs wait <id>`, which waits for as long as a deploy may take. (Before, the CLI stopped after 120 polls — under nine minutes — and a deploy with a long build "timed out after polling" while it was still going.)

## Changelog and releases

What changed in each version is in [CHANGELOG.md](CHANGELOG.md). A pull request that changes what cipi-cli does adds its entry under `## [Unreleased]`.

A release is a pull request that runs `python3 .github/scripts/changelog.py release`: Unreleased becomes the new version's section, and the version follows from what it holds (Breaking or Removed: major; Added, Changed or Deprecated: minor; anything else: patch). When it is merged, the **Release** workflow tags `vX.Y.Z`, builds the binaries for Linux, macOS and Windows on amd64 and arm64 with their SHA-256 checksums, and publishes the GitHub release with the version's section as its notes. Nothing is pushed to `main`.

A `v` tag pushed by hand is built and released the same way. If a release is missing binaries, run the **Release** workflow from GitHub Actions with its tag.

### Manual cross-compilation

```bash
make release
```

## Requirements

The Cipi server must have the [API package](https://github.com/cipi-sh/api) installed and configured:

```bash
cipi api <domain>
cipi api ssl
cipi api token create
```

See the [Cipi API documentation](https://cipi.sh/docs/advanced#cipi-api) for details.

A token only has the abilities it was created with: a feature added later (backups, Node runtimes, …) answers `403` until you create a new token that includes its ability. On Cipi 5.9.0+ `cipi api token create --full-access` creates a token with every ability, present and future.

| Feature | Minimum Cipi | Minimum API |
| --- | --- | --- |
| Suspend / unsuspend | 4.5.8 | 1.8.1 |
| Rename primary domain (`apps edit --domain`) | 4.6.2 | 1.9.0 |
| Multi-engine DB (`db engines`, `--engine`) | 4.8 | 1.12+ |
| WWW / SSL force | 4.8 | 1.12+ |
| Env / auth.json / artisan / run / deploy config | 5.0.3 | 1.14+ |
| PHP / SSH keys / services / `db install` / webhook recreate | 5.0.6 | 1.15+ |
| SMTP / healthchecks | 5.0.7 | 1.15+ |
| IP whitelist | 5.0.8 | 1.15+ |
| Fix permissions | 5.2.1 | 1.31+ |
| Search (Meilisearch) / packages | 5.2.2 | 1.31+ |
| Monitor / Zero Trust | 5.3.0 | 1.31+ |
| Redirects / proxies (API sudoers) | 5.4.1 | 1.31+ |
| Node apps / deploy audit | 5.4.0 | 1.31+ |
| Disk usage (`disk`, `disk db`) | 5.5.2 (API sudoers) | 1.33+ |
| `apps create --node-build`, repository access check on create/edit | 5.6.0 | 1.34+ |
| cipi.yml (`yml plan`, `yml apply`, `yml auto`) | 5.6.4 | 1.35+ (`yml-view` / `yml-manage`) |
| Environment labels (`apps create/edit --env`, ENV column, `yml` env + file, `cipi-<env>.yml`) | 5.8.0 | 1.36+ |
| Deploy status (`deploy status`) | 5.8.4 | 1.37+ |
| Deploy history (`deploy history`, `deploy last`) | 5.9.0 | 1.39+ |
| Node runtimes (`node install`, `upgrade`, `default`, `remove`) | 5.9.0 | 1.39+ (`node-runtimes-manage`) |
| Backups (`backup …`) | 5.9.0 | 1.39+ (`backups-view` / `backups-manage`) |
| Database app link (`db create --app`, `db link`, `db unlink`, APP column) | 5.9.0 | 1.39+ |
| Dump upload (`db restore --upload`, `db upload-limits`) | 5.9.0 | 1.39+ |
| API release in `status` (API column, `Cipi API`) | — | 1.39.1+ |
| Anonymized dumps (`db anonymize`) | 5.0.3 | 1.14+ (plus cipi/agent 1.1.1+ in the app) |
| App logs (`apps logs`) | — | 1.11.9 |
| Server status (`status`) | — | with `GET /api/status` + `status-view` |
| Global domain map (`domains`) | 4.5.5 | — (built from `/api/apps`) |
| Aliases add/remove path | — | 1.31+ (`/aliases/{domain}`) |
| `.env` order (`apps env order`, `apps env set --order`), paused commit in `deploy status`, `backup profile --exclude-paths`, MySQL in `db engines`, basic auth agent in `apps basicauth status` | 5.13.0 | 1.43+ |
| Optional packages install / remove (`packages install`, `packages remove`), PROVIDES, VERSION and missing in `packages` | 5.14.0 | 1.44+ (`packages-manage`) |
| Page cache (`cache`), Octane PHP (`octane show|php|restart`), Valkey per app (`valkey`), notification time zone and server name (`notifications settings|timezone|server-name`) | 5.17.0 | 1.47+ (no new ability: `nginx-*`, `php-*`, `services-*`, `notifications-*`) |
| The page cache in memory (`cache storage`, `cache on --storage`), the WordPress object cache (`cache object`) | 5.20.0 | 1.50+ (no new ability: `nginx-*`, `services-*`) |
| PHP functions disabled for one app (`apps disable-functions list|add`) | 5.28.1 | 1.56+ (`apps-view`, `apps-edit`) |
| The SBOM of an app (`apps sbom`) | 5.29.0 | 1.57+ (`apps-view`) |
| The audit trail (`audit-log`, `audit-log --verify`) | — | 1.57+ (`audit-view`) |
| SES and S3 for an app (`aws`) | 5.30.0 (on EC2) | 1.58+ (`aws-view`, `aws-manage`) |
| HTTP/2 and HTTP/3 for the whole server (`nginx http2`, `nginx http3`) | 5.22.0 | 1.51+ (no new ability: `firewall-*`) |
| The mesh network in `zt` (Tailscale, NetBird: address, peers, node key, locks, warnings) | 5.18.0 | 1.48+ (`zt-view`, no new ability) |
| Managing the mesh (`zt join`, `zt leave`, `zt lock`, `zt unlock`, `zt ssh`) | 5.18.0 | 1.48+ (`zt-manage`) |
| Transfers between servers (`sync push`, `sync check`, `sync key`, `sync trust`, `sync untrust`) | 5.18.0 | 1.48+ (`sync-manage`) |
| SFTP backup destinations (`backup destination add|edit|key|remove`) | 5.18.0 | 1.48+ (`backups-manage`) |
| Backups set up from here (`backup configure`), S3 destinations, `backup key show|rotate`, `backup prune`; "not available yet" for signed releases in `updates` | 5.19.0 | 1.49+ (`backups-manage`) |
| A destination named `s3` like any other, `--use` (send profiles there) | 5.19.1 | 1.49+ (`backups-manage`) |
| Update policy (`updates`) | 5.18.0 | 1.48+ (`updates-view`, `updates-manage`) |
| WordPress, Symfony and Laravel Rust apps (`apps create --wordpress/--symfony/--rust`, `--no-db`, `--worker`, `--scheduler`, `--ssr`, `apps edit --queue/--scheduler/--ssr`, `TYPE`) | 5.23.0 | 1.52+ |
| The Rust toolchain (`rust status/install/update/prune/clean`) and names under a wildcard (`nginx wildcards`) | 5.23.0 | 1.52+ |
| Laravel Go apps (`apps create --go`, `--go-main`, `apps logs --type go`) and the server's Go (`go status/install/update/clean`) | 5.25.0 | 1.54+ |
| A certificate of your own (`ssl custom show/install/remove`, `ssl install --replace-custom`) | 5.25.0 | 1.54+ |
| The CAs of a private network (`ssl trust list/add/remove`, `ssl acme show/set/remove`) | 5.33.0 | 1.61+ |
| The deploy key of an app (`apps deploy-key show/regenerate`, `--manual`), the Deployer's verbosity (`deploy -v/-vv/-vvv`, `deploy rollback -v…`), a database server replaced or removed (`db uninstall`, `--plan/--switch/--remove`), no database server on the machine in `db engines` | 5.34.0 | 1.62+ (`deploy-manage`, `dbs-manage`) |
| The PHP settings of the server and of each app (`php ini`, `php ini keys|set|unset`, `apps ini list|set|unset`), an app's own cookies in the page cache (`cache cookies`) | 6.0.0 | 1.63+ (no new ability: `php-view`, `php-manage`, `apps-view`, `apps-edit`, `nginx-manage`) |
| Cipi 6: `shield`, `waf`, `secscan`, `balancer` (and `balancer deploy`), `optimizer`, `traffic`, `analytics`, `swap`, `db pitr`, `db slowlog`, `wp`, `docker`, `mailer`, `storage`, `encryption`, `ssh-port`, `real-ip`, `log-forward`, `cache params|warm` | 6.0.0 | 1.63+ (`shield-*`, `secscan-*`, `balancer-*`, `optimizer-*`, `analytics-*`, `wordpress-*`, `docker-*`, `mailer-*`, `storage-*` — each `-view` and `-manage`; the others use `metrics-*`, `dbs-*`, `ssh-*`, `firewall-*`, `nginx-manage`, `status-view`) |

New app PHP versions must be **8.3**, **8.4**, **8.5** (Cipi 4.5.4+), or **8.6** (Cipi 5.9.1+ / API 1.39.2+).

## License

MIT
