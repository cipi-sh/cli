package cmd

import (
	"fmt"
	"regexp"
	"strings"
)

// App types a framework names (Cipi 5.23.0+, cipi/api 1.52.0+): WordPress and
// Symfony, deployed from Git in zero-downtime releases, and Laravel Rust,
// compiled on deploy and switched blue/green. `apps create --wordpress` is
// `--framework wordpress`, as on the server's own CLI.
const (
	frameworkWordPress   = "wordpress"
	frameworkSymfony     = "symfony"
	frameworkLaravelRust = "laravel-rust"
)

// appTypeFlags is what `apps create` was given about the kind of app.
type appTypeFlags struct {
	WordPress, Symfony, Rust bool
	Framework                string
	Custom                   bool
	Octane, Node             string
	Start, Output            string
	NoDB                     bool
	DB                       string
	NoQueue, NoScheduler     bool
	// SSR: a Laravel Rust app's Inertia server-side rendering. Worker and
	// Scheduler: a Symfony app's Messenger workers, made with the app.
	SSR, Scheduler bool
	Worker         string
}

// messengerTransports is what --worker takes: transport names separated by commas.
var messengerTransports = regexp.MustCompile(`^[A-Za-z0-9_][A-Za-z0-9_.-]{0,62}(,[A-Za-z0-9_][A-Za-z0-9_.-]{0,62}){0,7}$`)

// appFrameworkLabel is how a type is named to a person.
func appFrameworkLabel(framework string) string {
	switch framework {
	case frameworkWordPress:
		return "WordPress"
	case frameworkSymfony:
		return "Symfony"
	case frameworkLaravelRust:
		return "Laravel Rust"
	}
	return framework
}

// isAppTypeFramework reports whether a framework is an app type of its own,
// not a Node preset (next, nuxt, vite…).
func isAppTypeFramework(framework string) bool {
	return framework == frameworkWordPress || framework == frameworkSymfony || framework == frameworkLaravelRust
}

// resolveAppType turns --wordpress / --symfony / --rust / --framework into the
// one framework the API takes, and refuses the combinations the server would
// refuse — before anything is asked or sent. The second value is "" for a
// Laravel, a custom or a plain Node app.
func resolveAppType(f appTypeFlags) (string, error) {
	framework := strings.TrimSpace(f.Framework)
	picked := []string{}
	if f.WordPress {
		picked = append(picked, frameworkWordPress)
	}
	if f.Symfony {
		picked = append(picked, frameworkSymfony)
	}
	if f.Rust {
		picked = append(picked, frameworkLaravelRust)
	}
	if len(picked) > 1 {
		return "", fmt.Errorf("--wordpress, --symfony and --rust exclude each other")
	}
	if len(picked) == 1 {
		if framework != "" && framework != picked[0] {
			return "", fmt.Errorf("--%s cannot be combined with --framework %s", flagOfFramework(picked[0]), framework)
		}
		framework = picked[0]
	}
	if !isAppTypeFramework(framework) {
		if f.NoQueue || f.NoScheduler || f.SSR {
			return "", fmt.Errorf("--no-queue, --no-scheduler and --ssr are for Laravel Rust apps (--rust)")
		}
		if f.Worker != "" || f.Scheduler {
			return "", fmt.Errorf("--worker and --scheduler are for Symfony apps (--symfony)")
		}
		return framework, nil
	}

	label := appFrameworkLabel(framework)
	flag := flagOfFramework(framework)
	if f.Custom || f.Octane != "" {
		return "", fmt.Errorf("--%s cannot be combined with --custom or --octane", flag)
	}
	if f.NoDB && strings.TrimSpace(f.DB) != "" {
		return "", fmt.Errorf("--db and --no-db exclude each other")
	}
	if framework == frameworkLaravelRust {
		if f.Node != "" && f.Node != "ssr" {
			return "", fmt.Errorf("--rust cannot be combined with --node %s: a Laravel Rust app is a server", f.Node)
		}
		if f.Start != "" || f.Output != "" {
			return "", fmt.Errorf("--start and --output are not for Laravel Rust apps: the app starts the binary Cipi builds")
		}
		if f.Worker != "" || f.Scheduler {
			return "", fmt.Errorf("--worker and --scheduler are for Symfony apps: a Laravel Rust app has its queue worker and scheduler on (--no-queue, --no-scheduler)")
		}
		return framework, nil
	}
	if f.Node != "" {
		return "", fmt.Errorf("--%s cannot be combined with --node: a %s app is served by PHP-FPM", flag, label)
	}
	if f.NoQueue || f.NoScheduler || f.SSR {
		return "", fmt.Errorf("--no-queue, --no-scheduler and --ssr are for Laravel Rust apps (--rust)")
	}
	if framework != frameworkSymfony && (f.Worker != "" || f.Scheduler) {
		return "", fmt.Errorf("--worker and --scheduler are for Symfony apps: WordPress's cron already runs from the app's crontab")
	}
	if f.Worker != "" && !messengerTransports.MatchString(f.Worker) {
		return "", fmt.Errorf("--worker takes Messenger transport names separated by commas, e.g. async or high,async")
	}
	return framework, nil
}

func flagOfFramework(framework string) string {
	if framework == frameworkLaravelRust {
		return "rust"
	}
	return framework
}

// appTypeBody adds to a create request what a type's own flags say. docroot
// goes with WordPress (web: Bedrock) and Symfony as it does with a custom app.
func appTypeBody(body map[string]interface{}, framework, docroot string, f appTypeFlags) {
	if f.NoDB {
		body["no_db"] = true
	}
	if !isAppTypeFramework(framework) {
		return
	}
	body["framework"] = framework
	if framework != frameworkLaravelRust {
		if docroot != "" {
			body["docroot"] = docroot
		}
		if framework == frameworkSymfony {
			if f.Worker != "" {
				body["worker"] = f.Worker
			}
			if f.Scheduler {
				body["scheduler"] = true
			}
		}
		return
	}
	if f.NoQueue {
		body["queue"] = false
	}
	if f.NoScheduler {
		body["scheduler"] = false
	}
	if f.SSR {
		body["ssr"] = true
	}
}

// onOff reads --queue / --scheduler of `apps edit`: on|off (and what people type instead).
func onOff(value string) (bool, error) {
	switch strings.ToLower(strings.TrimSpace(value)) {
	case "on", "true", "yes", "1":
		return true, nil
	case "off", "false", "no", "0":
		return false, nil
	}
	return false, fmt.Errorf("%q is not on or off", value)
}

// appTypeName is the kind of app, for `apps list` and `apps show`: the
// framework when the server reports one, else what the older fields say.
func appTypeName(app map[string]interface{}) string {
	if fw, ok := app["framework"].(string); ok && isAppTypeFramework(fw) {
		return appFrameworkLabel(fw)
	}
	if boolVal(app, "node") {
		if mode, ok := app["node_mode"].(string); ok && mode != "" {
			return "Node (" + mode + ")"
		}
		return "Node"
	}
	if boolVal(app, "custom") {
		return "Custom"
	}
	if octane, ok := app["octane"].(string); ok && octane != "" {
		return "Laravel (Octane)"
	}
	return "Laravel"
}
