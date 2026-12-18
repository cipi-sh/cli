package cmd

import (
	"encoding/json"
	"fmt"
	"net/url"
	"sort"
	"strings"
	"time"

	"github.com/cipi-sh/cli/internal/output"
	"github.com/cipi-sh/cli/pkg/api"
	"github.com/cipi-sh/cli/pkg/config"
	"github.com/spf13/cobra"
)

// A deploy on every server behind a balancer, one at a time (Cipi 6.0.0,
// cipi/api 1.63.0): a backend is taken out, deployed on, checked and put
// back before the next is touched — the name never stops answering.
//
// The balancer lives on one server (the profile in use); each backend is a
// Cipi server of its own, with its own panel and its own profile here. Which
// profile is which backend is said with --server, or found: a profile named
// as the backend's label, or whose address is the backend's.

// lbBackend is a backend as the balancer shows it.
type lbBackend struct {
	ID      string
	Label   string
	Address string
	Port    string
	State   string
	Serving bool
	Backup  bool
	Drain   bool
}

// lbStep is one backend and the profile its server answers to.
type lbStep struct {
	Backend lbBackend
	Profile string
}

func lbName(b lbBackend) string {
	if b.Label != "" {
		return fmt.Sprintf("#%s %s (%s)", b.ID, b.Label, b.Address)
	}
	return fmt.Sprintf("#%s %s", b.ID, b.Address)
}

// lbBackends reads the backends out of "balancer show".
func lbBackends(data interface{}) []lbBackend {
	var out []lbBackend
	for _, r := range c6Rows(c6Map(data)["backends"]) {
		out = append(out, lbBackend{
			ID: c6Text(r["id"]), Label: c6Text(r["label"]), Address: c6Text(r["address"]), Port: c6Text(r["port"]),
			State: c6Text(r["state"]), Serving: c6True(r["serving"]), Backup: c6True(r["backup"]), Drain: c6True(r["drain"]),
		})
	}
	return out
}

// lbHost is the host of a profile's address.
func lbHost(endpoint string) string {
	u, err := url.Parse(endpoint)
	if err != nil || u.Host == "" {
		return ""
	}
	return strings.ToLower(u.Hostname())
}

// lbResolve says which profile deploys on which backend. explicit maps a
// backend — its number, its label or its address — to a profile; profiles
// maps every profile to the host of its address. Every backend has to find
// its profile, and no profile serves two: a deploy that would skip a server,
// or run twice on one, is not started.
func lbResolve(backends []lbBackend, explicit map[string]string, profiles map[string]string, only []string) ([]lbStep, error) {
	if len(backends) == 0 {
		return nil, fmt.Errorf("the balancer has no backend")
	}
	used := map[string]bool{}
	for ref := range explicit {
		found := false
		for _, b := range backends {
			if ref == b.ID || ref == "#"+b.ID || (b.Label != "" && ref == b.Label) || ref == b.Address || ref == b.Address+":"+b.Port {
				found = true
			}
		}
		if !found {
			return nil, fmt.Errorf("--server %s=…: the balancer has no backend %s", ref, ref)
		}
	}
	wanted := map[string]bool{}
	for _, o := range only {
		wanted[o] = true
	}
	var steps []lbStep
	var unresolved []string
	seenProfile := map[string]string{}
	for _, b := range backends {
		if len(wanted) > 0 && !(wanted[b.ID] || wanted["#"+b.ID] || (b.Label != "" && wanted[b.Label]) || wanted[b.Address]) {
			continue
		}
		profile := ""
		for _, ref := range []string{b.ID, "#" + b.ID, b.Label, b.Address, b.Address + ":" + b.Port} {
			if ref != "" && explicit[ref] != "" {
				profile = explicit[ref]
				break
			}
		}
		if profile == "" && b.Label != "" {
			if _, ok := profiles[b.Label]; ok {
				profile = b.Label
			}
		}
		if profile == "" {
			var names []string
			for name, host := range profiles {
				if host != "" && host == strings.ToLower(b.Address) {
					names = append(names, name)
				}
			}
			sort.Strings(names)
			if len(names) == 1 {
				profile = names[0]
			}
		}
		if profile == "" {
			unresolved = append(unresolved, lbName(b))
			continue
		}
		if _, ok := profiles[profile]; !ok {
			return nil, fmt.Errorf("there is no profile %q (cipi-cli profiles list)", profile)
		}
		if other, twice := seenProfile[profile]; twice {
			return nil, fmt.Errorf("the profile %q would deploy on two backends (%s and %s): each server has a profile of its own", profile, other, lbName(b))
		}
		seenProfile[profile] = lbName(b)
		used[b.ID] = true
		steps = append(steps, lbStep{Backend: b, Profile: profile})
	}
	if len(unresolved) > 0 {
		return nil, fmt.Errorf("no profile was found for %s — say which with --server <backend>=<profile> (a backend is its number, its label or its address), or name the profile as the backend's label", strings.Join(unresolved, ", "))
	}
	if len(steps) == 0 {
		return nil, fmt.Errorf("--only names no backend of the balancer")
	}
	return steps, nil
}

// lbOthersServing counts the backends that take requests, apart from one.
func lbOthersServing(backends []lbBackend, id string) int {
	n := 0
	for _, b := range backends {
		if b.ID != id && b.Serving && !b.Drain {
			n++
		}
	}
	return n
}

// lbShow reads the balancer.
func lbShow(client *api.Client, balancer string) ([]lbBackend, error) {
	var result struct {
		Data json.RawMessage `json:"data"`
	}
	if err := client.Get("/api/balancers/"+url.PathEscape(balancer), &result); err != nil {
		return nil, err
	}
	var data interface{}
	dec := json.NewDecoder(strings.NewReader(string(result.Data)))
	dec.UseNumber()
	if err := dec.Decode(&data); err != nil {
		return nil, err
	}
	return lbBackends(data), nil
}

// lbClientFor makes the client of a profile. Replaced in tests.
var lbClientFor = func(profile string) (*api.Client, error) { return api.NewClientForProfile(profile) }

// lbSleep waits. Replaced in tests.
var lbSleep = time.Sleep

// lbWaitServing waits until a backend takes requests again.
func lbWaitServing(client *api.Client, balancer, id string, wait time.Duration) (bool, error) {
	deadline := time.Now().Add(wait)
	for {
		// Ask the balancer to check now, then read it.
		_, _ = client.DoAsyncAndWaitResult("POST", "/api/balancers/"+url.PathEscape(balancer)+"/check", nil)
		backends, err := lbShow(client, balancer)
		if err != nil {
			return false, err
		}
		for _, b := range backends {
			if b.ID == id && b.Serving && !b.Drain && b.State != "down" {
				return true, nil
			}
		}
		if !time.Now().Before(deadline) {
			return false, nil
		}
		lbSleep(3 * time.Second)
	}
}

type lbOptions struct {
	DrainWait   time.Duration
	HealthyWait time.Duration
	KeepDrained bool
}

// lbDeploy runs the deploy, backend by backend. It stops at the first that
// fails: the ones before it run the new release, the ones after it the old.
func lbDeploy(lb *api.Client, balancer, app string, steps []lbStep, opt lbOptions) error {
	base := "/api/balancers/" + url.PathEscape(balancer) + "/backends/"
	for i, step := range steps {
		b := step.Backend
		output.Header(fmt.Sprintf("%d/%d  %s  →  profile %s", i+1, len(steps), lbName(b), step.Profile))
		target, err := lbClientFor(step.Profile)
		if err != nil {
			output.Error("%s", err)
			return err
		}
		current, err := lbShow(lb, balancer)
		if err != nil {
			output.Error("The balancer could not be read: %s", featureErrorHint(err, cipi6MinAPI, "balancer-view"))
			return err
		}
		wasDrained := false
		for _, c := range current {
			if c.ID == b.ID {
				wasDrained = c.Drain
			}
		}
		drain := !wasDrained && lbOthersServing(current, b.ID) > 0
		switch {
		case wasDrained:
			output.Info("It is drained already: deployed on, and left as it was found")
		case !drain:
			output.Warn("No other backend takes requests: it is deployed on without being taken out (a Cipi deploy switches releases at once)")
		default:
			output.Info("Taking it out: no new request, the ones under way end...")
			if err := lb.DoAsyncAndWait("POST", base+url.PathEscape(b.ID)+"/drain", nil); err != nil {
				output.Error("It could not be drained: %s", featureErrorHint(err, cipi6MinAPI, "balancer-manage"))
				return err
			}
			lbSleep(opt.DrainWait)
		}

		output.Info("Deploying '%s' on %s...", app, step.Profile)
		job, err := target.DoAsyncAndWaitResultFor("POST", appAPIPath(app, "/deploy"), nil, api.DeployJobWait)
		if err != nil {
			output.Error("The deploy failed on %s: %s", step.Profile, err)
			if drain && !opt.KeepDrained {
				// A failed deploy leaves the release that was live: the backend
				// answers as the ones not deployed yet do.
				if uerr := lb.DoAsyncAndWait("POST", base+url.PathEscape(b.ID)+"/undrain", nil); uerr != nil {
					output.Warn("It is still drained: cipi-cli balancer undrain %s %s", balancer, b.ID)
				} else {
					output.Info("It is back in, on the release it had")
				}
			} else if drain {
				output.Warn("It is left drained (--keep-drained): cipi-cli balancer undrain %s %s", balancer, b.ID)
			}
			lbStopped(steps, i)
			return err
		}
		if job != nil && job.Status == "failed" {
			err := fmt.Errorf("%s", job.FailureMessage())
			output.Error("The deploy failed on %s: %s", step.Profile, err)
			lbStopped(steps, i)
			return err
		}
		output.Success("Deployed on %s", step.Profile)

		if !drain {
			continue
		}
		if err := lb.DoAsyncAndWait("POST", base+url.PathEscape(b.ID)+"/undrain", nil); err != nil {
			output.Error("It could not be put back: %s — cipi-cli balancer undrain %s %s", err, balancer, b.ID)
			lbStopped(steps, i+1)
			return err
		}
		ok, err := lbWaitServing(lb, balancer, b.ID, opt.HealthyWait)
		if err != nil {
			output.Error("The balancer could not be read: %s", err)
			return err
		}
		if !ok {
			err := fmt.Errorf("%s is back in the balancer and does not pass its check after %s", lbName(b), opt.HealthyWait)
			output.Error("%s — the deploy stops here, so that no more capacity is taken out: cipi-cli balancer show %s", err, balancer)
			lbStopped(steps, i+1)
			return err
		}
		output.Success("It is back and takes requests")
	}
	return nil
}

// lbStopped says where a deploy stopped: which backends run the new release.
func lbStopped(steps []lbStep, done int) {
	if done > 0 {
		var names []string
		for _, s := range steps[:done] {
			names = append(names, lbName(s.Backend))
		}
		output.Warn("On the new release: %s", strings.Join(names, ", "))
	}
	if done < len(steps) {
		var names []string
		for _, s := range steps[done:] {
			names = append(names, lbName(s.Backend))
		}
		output.Warn("Not deployed: %s", strings.Join(names, ", "))
	}
}

var balancerDeployCmd = &cobra.Command{
	Use:   "deploy <name> <app>",
	Short: "A deploy on every server behind a balancer, one at a time",
	Long: `Deploy an app on every backend of a balancer, one at a time (Cipi 6.0.0+,
cipi/api 1.63.0+): a backend is taken out of the balancer, deployed on,
checked and put back before the next is touched. The name never stops
answering, and a deploy that fails stops the round: the backends before it
run the new release, the ones after it the old.

The balancer is on the server of the profile in use. Each backend is a Cipi
server with a profile of its own; which is which is found — a profile named
as the backend's label, or whose address is the backend's — or said:

  cipi-cli balancer deploy shoplb shop
  cipi-cli balancer deploy shoplb shop --server 10.0.0.11=web1 --server 10.0.0.12=web2
  cipi-cli balancer deploy shoplb shop --dry-run          who would deploy where
  cipi-cli balancer deploy shoplb shop --only=web1        one backend, as a canary

A backend found drained is deployed on and left as it was. With a single
backend serving, it is deployed on without being taken out.

Abilities: balancer-view and balancer-manage on the balancer's server,
deploy-manage on each backend's.`,
	Args: cobra.ExactArgs(2),
	RunE: func(cmd *cobra.Command, args []string) error {
		balancer, app := args[0], args[1]
		if !c6ReBalancer.MatchString(balancer) {
			err := fmt.Errorf("%q is not a balancer's name", balancer)
			output.Error("%s", err)
			return err
		}
		if !c6ReApp.MatchString(app) {
			err := fmt.Errorf("%q is not an app's name", app)
			output.Error("%s", err)
			return err
		}
		pairs, _ := cmd.Flags().GetStringArray("server")
		explicit := map[string]string{}
		for _, p := range pairs {
			ref, profile, found := strings.Cut(p, "=")
			if !found || ref == "" || profile == "" {
				err := fmt.Errorf("--server %q is not <backend>=<profile>", p)
				output.Error("%s", err)
				return err
			}
			explicit[ref] = profile
		}
		onlyRaw, _ := cmd.Flags().GetString("only")
		var only []string
		for _, o := range strings.FieldsFunc(onlyRaw, func(r rune) bool { return r == ',' }) {
			only = append(only, strings.TrimSpace(o))
		}
		drainWait, _ := cmd.Flags().GetInt("drain-wait")
		healthyWait, _ := cmd.Flags().GetInt("healthy-wait")
		if drainWait < 0 || drainWait > 600 || healthyWait < 5 || healthyWait > 1800 {
			err := fmt.Errorf("--drain-wait is 0 to 600 seconds, --healthy-wait 5 to 1800")
			output.Error("%s", err)
			return err
		}

		client, err := mustClient()
		if err != nil {
			return err
		}
		backends, err := lbShow(client, balancer)
		if err != nil {
			output.Error("The balancer could not be read: %s", featureErrorHint(err, cipi6MinAPI, "balancer-view"))
			return err
		}
		names, _, err := config.ListProfiles()
		if err != nil {
			output.Error("%s", err)
			return err
		}
		profiles := map[string]string{}
		for _, n := range names {
			if p, err := config.LoadNamed(n); err == nil {
				profiles[n] = lbHost(p.Endpoint)
			}
		}
		steps, err := lbResolve(backends, explicit, profiles, only)
		if err != nil {
			output.Error("%s", err)
			return err
		}

		output.Header(fmt.Sprintf("Deploy of '%s' behind %s", app, balancer))
		t := output.NewTable("#", "BACKEND", "STATE", "PROFILE")
		for i, s := range steps {
			t.Row(fmt.Sprintf("%d", i+1), lbName(s.Backend), colorStatus(s.Backend.State), s.Profile)
		}
		t.Flush()
		fmt.Println()
		if dry, _ := cmd.Flags().GetBool("dry-run"); dry {
			output.Info("Nothing was done (--dry-run)")
			return nil
		}
		if yes, _ := cmd.Flags().GetBool("yes"); !yes {
			if !stdinIsTerminal() {
				err := fmt.Errorf("a deploy on %d server(s), one at a time — pass --yes to go ahead", len(steps))
				output.Error("%s", err)
				return err
			}
			if !output.Confirm(fmt.Sprintf("Deploy '%s' on these %d server(s), one at a time?", app, len(steps))) {
				output.Info("Left as it is")
				return nil
			}
		}
		keep, _ := cmd.Flags().GetBool("keep-drained")
		if err := lbDeploy(client, balancer, app, steps, lbOptions{
			DrainWait: time.Duration(drainWait) * time.Second, HealthyWait: time.Duration(healthyWait) * time.Second, KeepDrained: keep,
		}); err != nil {
			return err
		}
		fmt.Println()
		output.Success("'%s' is on its new release on every backend of %s", app, balancer)
		return nil
	},
}

func init() {
	balancerDeployCmd.Flags().StringArray("server", nil, "Which profile is a backend's server: <backend>=<profile> (may be repeated)")
	balancerDeployCmd.Flags().String("only", "", "Only these backends, with commas (number, label or address)")
	balancerDeployCmd.Flags().Int("drain-wait", 10, "Seconds given to the requests under way after a backend is taken out")
	balancerDeployCmd.Flags().Int("healthy-wait", 120, "Seconds a backend has to pass its check after it is put back")
	balancerDeployCmd.Flags().Bool("keep-drained", false, "Leave a backend out of the balancer when its deploy fails")
	balancerDeployCmd.Flags().Bool("dry-run", false, "Say who would deploy where, and do nothing")
	balancerDeployCmd.Flags().BoolP("yes", "y", false, "Do not ask for confirmation")
}
