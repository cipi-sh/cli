# Changelog

What changed in cipi-cli, version by version, for the people who use it. A pull request that changes what cipi-cli does adds its entry under `## [Unreleased]`. A release is a pull request that runs `python3 .github/scripts/changelog.py release`: Unreleased becomes the new version's section, and the version follows from what it holds (Breaking or Removed: a major; Added, Changed or Deprecated: a minor; anything else: a patch). Merging it makes the tag `vX.Y.Z`, the binaries and the GitHub release, with the section as its notes.

Versions are SemVer, X.Y.Z, tagged `vX.Y.Z` from the first release after 1.32. Earlier tags have mixed formats (`v1.20.0`, `1.21`, `1.22.0`, `v1.28`), and there is no 1.2.2 and no 1.30. The sections up to 1.32 were rebuilt from the Git history in December 2026: one per tag, from the commits between it and the tag before.

## [Unreleased]

### Added

- Binaries for Windows on amd64 and arm64 (`cipi-cli-windows-amd64.exe`, `cipi-cli-windows-arm64.exe`), built with the others for every release. `cipi-cli update` updates them: it looks for the `.exe` on Windows, and puts the running binary aside as `cipi-cli.exe.old` (Windows does not let a running program be overwritten), which the next update removes.

### Changed

- The Linux binaries are static, as the macOS and Windows ones already were: `cipi-cli-linux-amd64` linked the system's C library up to 1.32, so it did not start on a system without glibc (Alpine, a `scratch` container).

## [1.32] — 2026-12-21

### Added

- **The commands of Cipi 6** (Cipi 6.0.0, cipi/api 1.63+): `shield`, `waf`, `secscan`, `encryption`, `balancer`, `optimizer`, `traffic`, `analytics`, `swap`, `db pitr`, `db slowlog`, `wp`, `docker`, `mailer`, `storage`, `ssh-port`, `real-ip`, `log-forward`, `cache params` and `cache warm`. They come from one table of operations generated from the API's own (170 of them): a value is checked here first, with the patterns the API uses, and a mistake is said before a request is made. A relay's password and the WPScan token are asked for or read from standard input, never taken as arguments.
- **`balancer deploy <name> <app>`**: a deploy on every server behind a balancer, one at a time. A backend is taken out, deployed on through its own profile, put back and checked before the next one is touched; a failure stops the round.
- **`docker add`** takes any image (`--image=`, `--port=`, `--volume=`, `--command=`), a Compose project from Git (`--git=`, `--branch=`, `--path=`) or one staged with `docker stage <name> compose.yml|-`. Also `docker key`, `docker login <registry> --username= --password-stdin`, `docker logout` and `docker logs --container=`.
- **`php ini`** (`list`, `keys`, `set`, `unset`) and **`apps ini list|set|unset <app>`**: the PHP settings of the server and of each app, with where each value comes from. `set` and `unset` are jobs; PHP-FPM restarts once for all the values of a command. No reset: that is the server's shell. Cipi 6.0.0+, cipi/api 1.63+.
- **`cache cookies <app> [add|remove|set <name>…]`**: the cookies of an app's own that keep a request out of its page cache; `cache show` lists them. Cipi 6.0.0+, cipi/api 1.63+.
- **`backup profile add|edit --buckets`** and **`--scope storage`**: a backup profile keeps buckets of Cipi Storage (Cipi 6.0.0+, cipi/api 1.63+). `backup status` says which buckets a profile keeps.

## [1.31] — 2026-12-17

For Cipi 5.34.0; requires cipi/api 1.62+.

### Added

- **`apps deploy-key show|regenerate <app>`**: the SSH key an app reads its repository with. `--manual` makes a new key without the Git provider, and a refusal of the provider says how to go on.
- **`deploy` and `deploy rollback` take `-v`, `-vv` and `-vvv`** (the Deployer's verbosity) and print what the deploy printed when the job ends.
- **`db uninstall <engine>`**: the plan (`--plan`), replace the database server with the other one of port 3306 (`--switch`), or remove it (`--remove`, `--force`, `--no-dump`). It shows the plan and asks on a terminal; nothing happens without that answer or `--yes`. A removal is followed for as long as the panel lets it run.

### Changed

- `db engines` says when no database server is on the machine.

## [1.29] — 2026-12-15

### Added

- **`ssl trust list|add|remove`** (the CAs of your own the server trusts) and **`ssl acme show|set|remove`** (an ACME CA of your own for new certificates, instead of Let's Encrypt; `--eab-kid` and `--eab-hmac` for an external account binding): for a server on a private network. Cipi 5.33.0, cipi/api 1.61+, ability `ssl-manage`.

### Changed

- Durations are printed as Cipi prints them: `1m 35s`, `1h 2m`.

## [1.28] — 2026-12-11

### Added

- **`aws database`, `aws cache`, `aws queues` and `aws instances`**: RDS, ElastiCache and SQS for an app (Cipi 5.32.0, cipi/api 1.60.0). `aws database <app> on [--dedicated] [--class] [--storage] [--no-copy|--replace] [--force]`, `off --yes`; `aws cache <app> on [--dedicated] [--class] [--sessions|--no-sessions]`, `off`; `aws queues <app> on --names=a,b`, `off`. Long jobs (an instance created, a database copied) are followed for two hours. Every value is checked before a call, and nothing deletes.
- `aws status <app>` shows the app's database, cache and queues (with the jobs waiting); `aws status` the new columns and the instances; `aws policy` the fourth policy.

## [1.27.1] — 2026-12-10

### Fixed

- `cipi-cli ban --help` lists the ban sources one per line. The text wrapped inside "recidive (repeat offenders)", and the test that looks for it failed on `main` after 1.27.0.

## [1.27.0] — 2026-12-10

### Added

- **`ban list [--from]`, `ban check <ip>` and `ban lift <ip> [--from=…]`** (alias `unban`), Cipi 5.31.0+: the bans by jail with the time left of each, one address in every jail and in CrowdSec's decisions, and lifting every ban of an address or only one source's. The address and the source are checked before anything is sent; a range only with `--from=crowdsec`.
- **`serverless`** (alias `lambda`): a Laravel app on AWS Lambda (Cipi 5.31.0+, cipi/api 1.59+). `status [app]`, `setup [--nat]`, `enable <app> --mode=offload --routes=…` or `--mode=primary [--assets] [--routes-vps] [--origin]`, `disable`, `deploy [--force]`, `env sync`, `doctor [--mode=primary]` (exits 1 when something fails), `logs [--since] [--function]`, `eject`, `cutover` and `failback` (both print the DNS records). Prefixes, sizes and the mode are checked before anything is sent; long jobs are followed for up to two hours. `serverless run` and `uninstall` stay in the server's shell.
- `aws policy` shows the third policy, `cipi-server-lambda`, when the server gives it (kept by `--json`).

## [1.26.0] — 2026-12-10

### Added

- **`aws`**: SES mail and S3 storage for an app (Cipi 5.30.0+, cipi/api 1.58+). `aws [status [app]]`, `policy`, `install`, `doctor <app>` (exits 1 when the app still needs something), `mail <app> on|off`, `storage <app> on|off|sync` (a sync is followed for two hours) and `keys <app> rotate`. Values are checked as the API checks them. Destroy and uninstall stay in the server's shell.
- **`audit-log`** also lists the server's own ledger: every change made with `sudo cipi` over SSH, by cron or by a timer (cipi/api 1.58.0+, Cipi 5.30.0+). `--source=api` or `--source=server` reads one side; who opened the trail itself is left out unless `--with-reads`; `--verify` walks both hash chains.

## [1.25.0] — 2026-12-10

### Added

- **`apps sbom <app> [--format] [--dev] [--release] [-o file]`**: what the live release is made of, by ecosystem, with versions and licences, as CycloneDX or SPDX (Cipi 5.29.0+, cipi/api 1.57+).
- **`audit-log [--days] [--app] [--token] [--event] [--status] [--actor] [--limit] [--page] [--verify]`**: what was changed, read or refused through the panel, the API and MCP, and its hash chain (cipi/api 1.57+, ability `audit-view`).
- Every request says who is behind the token, in the `X-Cipi-Actor` header: `CIPI_ACTOR` when it is set, else `<user> (cipi-cli)`.
- **`apps disable-functions list|add <app>`**: the PHP functions disabled in an app's PHP-FPM pool (Cipi 5.28.1+, cipi/api 1.56+). Names are checked before the call; `add` waits for the job. There is no remove: that is `sudo cipi ini disable remove` on the server.

## [1.24.0] — 2026-12-08

No changes from 1.23.0: the tag is on the same commit. Unlike 1.21, 1.22.0 and 1.23.0, it has binaries: only tags that start with `v` run the release workflow.

## [1.23.0] — 2026-12-08

### Added

- **`cipi-cli local`**: the local environment of Cipi Desktop, through its daemon `cipid`. `status`, `sites`, `link`, `unlink`, `park`, `forget`, `php`, `use`, `services`, `start`, `stop`, `restart`, `db create`, `open` and `bind`. `local` is a reserved profile name.
- Go programs can import `pkg/api`, `pkg/config` and `pkg/local` (they were `internal/`). `pkg/api` prints nothing: async jobs report through `api.Reporter`. `pkg/config` has `StoreToken`, `ReadToken` and `ForgetToken`, for Cipi Desktop, which keeps a server's token in the same Keychain item as the cipi-cli profile of the same name.

### Changed

- On macOS, profile tokens are kept in the login Keychain (service `sh.cipi.cli`, one item per profile), through `/usr/bin/security` with the secret on standard input; `config.json` keeps the endpoint and a reference to the token. `CIPI_NO_KEYCHAIN=1` opts out. `profiles keychain` moves older tokens there, and `profiles show` says where the token is.

## [1.22.0] — 2026-12-06

For Cipi 5.26.0+ and cipi/api 1.55+.

### Added

- **`apps clone <app> --domain= [--name] [--branch] [--env] [--no-db]`**: a copy of a Laravel or a custom app as an app of its own. The CLI lists the copy's databases, and what in it still names the source's database.
- **`apps status <app>`** (alias `apps health`): the scheduler, the processes, the databases, Valkey and checks on the `.env`; `--json` as the API gives it.
- `apps create` and `apps edit` take `--shared-dirs` (`none`: only what the type shares) and `--switch bluegreen|recreate`; `apps show` says both.
- `deploy history` and `deploy last` have a COMMIT column, with the commit's title.

## [1.21] — 2026-12-05

### Added

- **Laravel Go apps** (Cipi 5.25.0, cipi/api 1.54.0): `apps create --go` (or `--framework laravel-go`) and `--go-main`, `go status|install|update|clean`, and `apps logs --type go`.
- **`ssl custom show|install|remove <app>`**: a certificate of your own for an app (`--cert`, `--key`, `--chain`), served instead of Let's Encrypt's; `ssl install --replace-custom` issues Let's Encrypt's over it (Cipi 5.25.0, cipi/api 1.54.0, ability `ssl-manage`).
- **`server domain [set|remove|sync]`**: the server's own wildcard domain; **`previews [app]`, `previews create <app> <branch>`, `previews keep` and `previews delete`**: previews of a branch (Cipi 5.24.0+, cipi/api 1.53+).
- `apps webhook show|auto|rotate <app>`, for every type of app (Cipi 5.24.0+).
- `run-commands <app>`: what is worth running in an app of its type. `apps logs --type app|symfony|wordpress|node|rust`.
- `apps create --public`, `apps edit --public|--no-public`: a public repository that is not yours, read over https with no deploy key.

## [1.20.0] — 2026-12-02

### Added

- **WordPress, Symfony and Laravel Rust apps** (Cipi 5.23.0, cipi/api 1.52+): `apps create --wordpress`, `--symfony` or `--rust` (or `--framework wordpress|symfony|laravel-rust`), with `--no-db`, `--no-queue` and `--no-scheduler`; `--docroot` goes with WordPress (`web` for Bedrock) and Symfony. A repository is required for the three, and the refusal points at `--custom` for a site uploaded over SFTP. Combinations the server refuses are refused before anything is asked or sent. `apps list` has a TYPE column and `apps show` a Type line.
- `apps create --ssr` for a Laravel Rust app, and `apps edit --queue on|off --scheduler on|off --ssr on|off`. `--worker[=transports]` and `--scheduler` for a Symfony app, which has its database unless `--no-db`.
- **`rust status|install|update|prune|clean <app>`**: the Rust toolchain of Laravel Rust apps (Cipi 5.23.0+, cipi/api 1.52+).
- **`nginx wildcards [--sync]`**: the names held under another app's wildcard, with the command that ends each (Cipi 5.23.0+).

## [1.19.0] — 2026-11-29

### Added

- **`nginx http2 [status|on|off]` and `nginx http3 [status|on|off]`**: HTTP/2 and HTTP/3 for the whole server, each off until turned on (Cipi 5.22.0, cipi/api 1.51). `status` says on or off and, for HTTP/3, the app vhosts that answer it, the apps left out, the state of 443/udp and the nginx it runs on; `--json` prints `protocols`. A refusal of the server is shown as it said it; there is no `--force`. `off` asks first (`-y`). The commands it suggests for the server are written as `sudo cipi …`.

## [1.18.0] — 2026-11-29

For Cipi 5.20.0 and cipi/api 1.50.

### Added

- **`cache storage <app> [memory|disk]`** and `cache on --storage`: where the page cache keeps its pages, with the RAM a tmpfs takes; the cache list says where each app keeps them.
- **`cache object show|on|off|flush <app>`** (`on --memory 128mb`): the object cache of a WordPress app on a Valkey of its own, and the step left in WordPress.

## [1.17.0] — 2026-11-28

### Added

- **`sync push [app...] --to <profile> | --host <address>`**: send the apps of a server to another one (Cipi 5.18.0+, cipi/api 1.48+, ability `sync-manage`). `--to` adds this server's key to the target and takes it out when the transfer ends (`--keep-trust` leaves it); `--host` alone is for a server that is not a profile and trusts the source already. Nothing starts before a check; `sync check` asks the same without sending. `sync key`, `sync trust` and `sync untrust` (`--from <profile>`, `--key-file`). No passphrase is asked for: the source makes one for the transfer. A transfer is followed for two hours. Node apps are skipped.
- **`zt join <tailscale|netbird>`, `zt leave`, `zt lock|unlock <ssh|http>` and `zt ssh on|off`**: the mesh network managed from here (Cipi 5.18.0, cipi/api 1.48, ability `zt-manage`). The key is asked at a prompt or read from `--key-file` or `--key`; `--adopt` for a client already connected; `--hostname`, `--tags`, `--control-url`, `--direct`, `--accept-dns`, `--accept-routes`, `--ssh`, `--reauth`. The flags are checked before a key is asked for. Closing and leaving ask first (`-y`).
- **`cache purge <app> <page>...`**: some pages of the page cache, not all (Cipi 5.18.0, cipi/api 1.48). Pages are checked as the server checks them; `cache clear` keeps its `flush` alias.
- **`apps create --custom|--node --db NAME`**: a database created with the app and linked to it (Cipi 5.18.0+; `--engine` picks its engine), also asked in the interactive flow. A Laravel app refuses the flag, with the command for one more database.
- **`deploy config set --build-timeout S` (60-3600) and `--step-timeout S` (60-1800)**: the seconds the frontend build and every other command of a deploy may run (Cipi 5.18.0+). Checked before the request.
- **Backups set up from here**: `backup configure` sets up the local folder and the nightly profile on the server (Cipi 5.19.0+). `backup destination add|edit|key|remove` for SFTP servers (Cipi 5.18.0+) and S3 buckets (Cipi 5.19.0+) on a par, with `--use=<profiles>` to send profiles there (Cipi 5.19.1+). `backup key show|rotate` and `backup prune [--profile] [--dry-run]`. A secret key is never a flag: it is asked at a prompt that does not show it, or read with `--secret-file` or `--secret-stdin`, and sent once. cipi/api 1.48+ (SFTP) and 1.49+, ability `backups-manage`.
- **`updates`**: how the server updates Cipi, the release signature check (`--verify`, `--fingerprint`) and the delay (`--delay`) (Cipi 5.18.0+, cipi/api 1.48+, abilities `updates-view`, `updates-manage`). It says that signed releases are not available yet.

### Changed

- `cipi-cli zt` prints a summary a terminal can read: the tunnel, then the mesh (Tailscale, NetBird) — connected or not, the server's address on it, peers, the node key's expiry, how to SSH in over it, its locks, the server's warnings, the last SSH login over the mesh, how this client reaches the server and what the server would refuse from here. `details` on one line is gone from the default output; `--json` has everything, as before. A server without `details` keeps the output it had.

### Fixed

- **A deploy with a long frontend build "timed out after polling" while it was still going**: the CLI stopped waiting for any job after 120 polls, under nine minutes. It now waits as long as the API lets the job run, and a minute more: two hours for `deploy` and for `jobs wait <id>`, ten minutes for every other command. When the wait ends first, the command says that the job is still running and how to pick it up again (`cipi-cli jobs wait <id>`).

## [1.16.0] — 2026-11-27

For Cipi 5.17.0 and cipi/api 1.47.

### Added

- **`cache list|show|on|off|ttl|clear`**: the nginx page cache of an app.
- **`cache exclude <app> [add|remove|set <path>…]`** and `cache on --exclude`: the paths an app never caches. A path is checked here as the server checks it.
- **`octane show`, `octane php <app> <version>`, `octane restart`, `octane builds` and `octane upgrade`**.
- **`valkey list`, `valkey isolate <app>|--all`, `valkey share`, `valkey restart` and `valkey flush-shared`**.
- `notifications settings|timezone|server-name`.

## [1.15.0] — 2026-11-25

For Cipi 5.14.0 and cipi/api 1.44.

### Added

- **`nginx show|edit|set|reset <app>`**: an app's own nginx directives. `edit` opens the text in `$VISUAL` or `$EDITOR` on this computer and sends it when it changed. A refused text changes nothing on the server, its reasons are printed line by line, and the editor can be opened again on it.
- **`packages install <id>` and `packages remove <id> [-y]`** (ability `packages-manage`): `packages` and `packages list` print the catalog as a table (status, what a partial install misses, the commands each entry brings or "libraries"). An id that is not one is refused before calling the server.

### Changed

- `packages` has a VERSION column (`ubuntu`, the pinned version, or `2.16.1 → 2.17.0`) and an `outdated` status; `packages install` updates an outdated entry and names the version in its success line.

## [1.14.0] — 2026-11-24

For Cipi 5.13.0 and cipi/api 1.43.

### Added

- **`apps env order <app> KEY... [--after|--before KEY]`** and `apps env set --order`: the order of the keys in an app's `.env`.
- `backup profile --exclude-paths`: paths left out of the app archives.
- `deploy status` shows the paused commit (the one whose automatic deploy failed); `deploy unlock` says when it resumed one.
- `db engines` is a table with a SERVER column, which says MySQL where `cipi db switch mysql` ran on the server.

### Changed

- `apps basicauth status` prints a readable state, also from the raw output of an older API.

### Fixed

- `apps env show` printed nothing useful: it looked for `variables`. It prints the keys in the file's order.

## [1.13.0] — 2026-11-23

### Added

- **`notifications`**: every channel and trigger (Cipi 5.12, cipi/api 1.42). Channels of type smtp, resend, ses, slack, discord, mattermost, googlechat, telegram, ntfy, pushover and webhook are added, updated, enabled, disabled, removed and tested; triggers are turned on and off. `cipi-cli smtp …` keeps working.

## [1.12.0] — 2026-11-23

For Cipi 5.11.0 and cipi/api 1.41.0.

### Added

- **`metrics`** (the overview) and `metrics show|uptime|events|settings|retention|probe|collector|heartbeat`, with sparklines in the terminal for trends and uptime per day. Abilities `metrics-view`, `metrics-manage`.
- `apps basicauth agent <app> [public|protected]`: whether cipi/agent's routes are reachable without basic auth.

## [1.11.0] — 2026-11-19

### Added

- PHP 8.6: `php install 8.6`, and apps on 8.6 (Cipi 5.9.1+, cipi/api 1.39.2+).

### Changed

- `php list` marks PHP 7.4 to 8.2 `(legacy)`, on servers installed before Cipi 4.5.4. The apps on them keep running and can be moved to a current version; no app can be created on or moved to one.

## [1.10.0] — 2026-11-17

### Added

- **`deploy status <app> [--tail N]`**: whether a deploy is running, queued or interrupted, and the last run (Cipi 5.8.4+, cipi/api 1.37+). **`deploy history <app>`** (the recorded runs of one app) and **`deploy last`** (the last run of every app), Cipi 5.9.0+, cipi/api 1.39+.
- **`backup`**: `status`, `runs`, `run`, `verify`, `profile add|edit|enable|disable|remove` and `destination test` (Cipi 5.9.0+, cipi/api 1.39+, abilities `backups-view`, `backups-manage`). Destinations are read-only, as in the API.
- **`node install|upgrade|default|remove`**: Node runtimes, as jobs behind the `node-runtimes-manage` ability; only even majors are accepted.
- `db create --app`, `db link` and `db unlink` tie a database to an app. `db list` shows ENGINE and APP when the server sends them, and `apps show` lists the app's databases. `db upload-limits` prints what the server accepts, and `db backup` prints the dump file.
- `status` has an API column, and the detail of a server a "Cipi API" line (cipi/api 1.39.1+).

### Changed

- A failed job reports the reason the server recorded instead of "job failed"; `jobs show --json` and `jobs wait --json` include the job's output; a 403 on the new commands names the missing token ability.

### Fixed

- **`db restore` sent no file**, which the API rejects. It takes the dump explicitly: `--file` for a `.sql.gz` on the server, or `--upload` for a local `.sql` or `.sql.gz`, sent in chunks with retries and cancelled on Ctrl-C.

## [1.9.1] — 2026-10-28

Documentation only: the README says that `jobs show` and `jobs wait` need the ability the job was created under (cipi/api 1.36.1+). The token that queued a job can always read it; any other gets `404 Job not found`.

## [1.9.0] — 2026-10-27

### Added

- **`apps create --env` and `apps edit --env`**: an app's environment label (`production` by default, `staging`, or any lowercase label of 1 to 32 characters), checked before the API is called. `apps list` has an ENV column; `apps show` and the result of a create print the environment. After a create or an edit the CLI reads the app back and warns when an older server dropped the label. Requires Cipi 5.8.0+, cipi/api 1.36+.

### Changed

- The `yml` commands show the environment and the file in use (`cipi-<env>.yml`, else `cipi.yml`), and say when an app that is not production uses the shared file. The auto-apply warning names the deploy branch.

## [1.8.0] — 2026-10-22

### Added

- **`yml plan`, `yml apply` and `yml auto`**: what applying the live release's `cipi.yml` would change, applying it (the app-yml-apply job, with its outcome), and turning apply-after-deploy on or off (Cipi 5.6.4+, cipi/api 1.35+).

## [1.7.0] — 2026-10-15

### Added

- **`apps create --node-build`**: the asset build of a Laravel app, run inside every deploy, with an optional prompt in the interactive flow (Cipi 5.6.0+, cipi/api 1.34+).
- `apps create` and `apps edit` print the job's result: the credentials, the deploy key, the webhook, the build and, with Cipi 5.6.0+ and cipi/api 1.34+, whether the deploy key can read the repository.

## [1.6.0] — 2026-10-09

### Added

- **`disk`** (the server's filesystem, then every app's share) and **`disk db`** (aliases `dbs`, `databases`: every database per engine), with `--json`. The server measures when asked, so the CLI waits up to three minutes. Requires Cipi 5.5.2+, cipi/api 1.33+ and the `disk-view` ability.

## [1.5.0] — 2026-10-09

### Added

- **`db anonymize <app> --email <address> [--url] [--token]`**: an anonymised dump from cipi/agent in the Laravel app, and **`db anonymize download "<signed url>" [-o file|-] [-f]`** to fetch it. The CLI reads the app's URL (`APP_URL`, else `https://<domain>`) and `CIPI_ANONYMIZER_TOKEN` from its `.env` through the API, then calls the app itself. It says what to do when the anonymizer is disabled, the token or the configuration is missing, the token is wrong, or the app redirects (redirects are not followed).

## [1.4.0] — 2026-10-07

### Added

- **`php list`** and **`php install <version>`**; **`services list [name]`** and **`services restart <name>`**; **`ssh-keys list|add|remove`**; **`db install <engine>`** (mariadb or pgsql); **`apps webhook recreate <app> [--rotate-secret]`**. Cipi 5.0.6+, cipi/api 1.15+.
- **`smtp show|set|test|enable|disable|delete`** and **`health list|show|set|unset|check`** (`check` exits 1 when the app is unhealthy). Cipi 5.0.7+, cipi/api 1.15+.

### Changed

- `apps show` prints the engine, Octane, Node, the HTTPS and www redirects, basic auth, redirects and proxies when the API sends them.
- `db delete` works only with cipi/api below 1.19: 1.19 removed deleting a database and setting the default engine through the API (`cipi db delete` and `cipi db default` on the server).

### Fixed

- `apps create` for a Node app no longer asks for a PHP version and sends none (Cipi 5.4.0+).

## [1.3.0] — 2026-09-18

For the endpoints of cipi/api 1.31.

### Added

- **`apps env show|set`**, **`apps auth show|create|update|delete`** (the shared `auth.json`), **`apps artisan`**, **`apps run`** and **`run-commands`**, and **`deploy config show|set`** (Cipi 5.0.3+).
- **Node apps**: `apps create --node` with `--framework`, `--node-version`, `--build`, `--start`, `--output` and `--health-path`; `apps node status|restart`; `node list` (Cipi 5.4.0+). `deploy audit <app> [--days N]` (Cipi 5.4.0+).
- **`redirect list|set|unset|enable|disable|add|remove`** and **`proxies list|add|remove`** (Cipi 5.4.1+).
- **`www status|add|force-to-root|force-from-root|clear`**, `ssl force`, `db engines`, and `--engine` on `apps create` and `db create` (Cipi 4.8+). `apps create --octane`.
- `apps basicauth status|enable|disable`; `apps fix-permissions` (Cipi 5.2.1+); `apps search enable|disable` and `search status` (Meilisearch, Cipi 5.2.2+).
- `ip-whitelist show|set|add|remove|allow-all` (Cipi 5.0.8+); `monitor` and `zt` (Cloudflare Zero Trust), Cipi 5.3.0+; `packages`, the catalog of optional packages.

### Fixed

- `aliases add` and `aliases remove` call `/api/apps/{app}/aliases/{domain}`, the path of cipi/api 1.31.

## [1.2.5] — 2026-07-26

### Changed

- Every command's help has a longer description, examples and clearer argument placeholders, and says how to run it on another server.

## [1.2.4] — 2026-07-26

### Fixed

- Table columns are aligned when a cell is coloured: colour codes no longer count as width.

## [1.2.3] — 2026-07-26

### Fixed

- **`cipi-cli update` could install an older version**: it took the release GitHub marks as latest, which can be an older tag. It installs the highest version among the published releases, and leaves an installed version newer than that alone unless `--force`.

### Changed

- Only tags that start with `v` make a release with binaries.

## [1.2.1] — 2026-07-26

### Changed

- `status` is an overview of every server, one row each (NAME, IP, CPU, RAM, HDD, APPS, SVC, CIPI); `status <profile>` gives one server's details. `--all` and `--details` are gone.

## [1.2.0] — 2026-07-25

### Added

- **`status`**: a server's status, the same data as `cipi status` on the server (`GET /api/status`, ability `status-view`); `status <profile>` or `<profile> status` for one server, `status --all [--details]` for every one.
- `api token add [profile]`: add or update the token of a named profile.

### Changed

- Adding a server without a profile name asks for one; it no longer writes to `default` without saying so.

## [1.1.1] — 2026-07-25

### Added

- **`completion install [--shell zsh|bash|fish]`**: writes the completion script under `~/.cipi/completions/` (or fish's completions folder) and, for zsh and bash, adds a line that loads it to the shell's rc file.

## [1.1.0] — 2026-07-25

### Added

- `profiles add [name]`, `profiles use <profile>` (the same as `profiles default`), and `servers` or `server` for `profiles`.

### Changed

- The help, the output of `configure` and `profiles`, and the messages when nothing is configured speak of one profile per server.

## [1.0.7] — 2026-06-30

### Fixed

- An API error that carries `error` instead of `message` is shown, with its HTTP status. `apps logs` on a server whose cipi/api has no logs route says to update cipi/api to 1.11.9+, and a server error points at `storage/logs/laravel.log` on the API's host.

## [1.0.6] — 2026-06-30

### Added

- **`apps logs <app> [--type all|nginx|php|worker|deploy|laravel] [--page] [--per-page]`**: an app's logs, page 1 the most recent lines, up to 1000 per page (cipi/api 1.11.9+).

## [1.0.5] — 2026-06-30

### Changed

- The new look of 1.0.4 is undone: the output is as in 1.0.3.

## [1.0.4] — 2026-06-30

### Changed

- A new look: bordered tables with zebra rows, key-value pairs aligned with dots, coloured status badges (active and suspended, yes and no, a job's status), and a welcome screen with quick-start hints when `cipi-cli` runs with no arguments.

## [1.0.3] — 2026-06-30

### Fixed

- `apps create` asks for the Git repository and branch when they are not given, and refuses an app without a repository before the request unless it is `--custom`.

## [1.0.2] — 2026-06-09

No changes from 1.0.1: the tag is on the same commit.

## [1.0.1] — 2026-06-09

### Added

- **`domains`** (alias `domain`): every domain and alias of every app, built from `/api/apps` (Cipi 4.5.5+).

### Changed

- `apps edit --domain` is documented as renaming the app's primary domain (Cipi 4.6.2+, cipi/api 1.9.0+).
- `apps create` offers PHP 8.3, 8.4 and 8.5 for a new app; 8.2 is no longer offered (Cipi 4.5.4+).
- When a release has no binary for this computer, `cipi-cli update` says whether the release has no binaries at all, or lists the ones it has.

## [1.0.0] — 2026-06-09

### Added

- **Profiles, one per server**: `configure --profile <name>`, then `cipi-cli <profile> <command>` runs a command on that server, and a default profile is used when none is named. `profiles [list]`, `profiles show [profile]`, `profiles default <profile>` and `profiles delete <profile> [-y]`. The configuration of 0.1 becomes the profile `default`.

## [0.1.3] — 2026-06-03

### Added

- **`cipi-cli update`** (aliases `self-update`, `upgrade`): downloads the latest release's binary for this computer, checks its SHA-256 checksum and replaces the running binary.
- `apps suspend <app>` and `apps unsuspend <app>`, and the suspended state in `apps list` and `apps show` (cipi/api 1.8.1).

## [0.1.2] — 2026-04-03

### Fixed

- `db list` works when the API answers with a job (202) instead of the list: the CLI waits for the job and prints the databases. `jobs show` and `jobs wait` read a job's answer in both of its forms.

## [0.1.1] — 2026-04-02

### Changed

- `apps create` takes `--user` and sends `user` (it was `--name` and `name`).

### Fixed

- `apps list` and `apps show` print the app's name from the `app` field the API sends; they read `name`.

## [0.1.0] — 2026-04-02

### Added

- The first release of cipi-cli, the client of a Cipi server's API. `configure` and `configure show`: the API's endpoint and a token, kept in `~/.cipi/config.json` (mode 0600).
- `apps list|show|create|edit|delete`, `deploy <app>`, `deploy rollback`, `deploy unlock`, `ssl install`, `aliases list|add|remove`, `db list|create|delete|backup|restore|password`, `jobs show|wait` and `version`.
- `--json` and `--no-color` on every command. A command that queues a job waits for it, with a spinner.
- Binaries for Linux and macOS on amd64 and arm64, with their SHA-256 checksums.
