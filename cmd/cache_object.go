package cmd

import (
	"fmt"
	"regexp"
	"strconv"
	"strings"

	"github.com/cipi-sh/cli/internal/output"
	"github.com/spf13/cobra"
)

// The WordPress object cache of an app: GET|PUT /api/apps/{name}/cache/object,
// POST …/object/flush (cipi/api 1.50, Cipi 5.20.0; abilities services-view,
// services-manage — the ones of Valkey per app).

const objectCacheMinAPI = "1.50.0"

// objectCache is the data of GET /api/apps/{app}/cache/object. No password is ever in it.
type objectCache struct {
	App       string `json:"app"`
	Supported bool   `json:"supported"`
	WordPress bool   `json:"wordpress"`
	Enabled   bool   `json:"enabled"`
	Memory    string `json:"memory"`
	MemoryMB  int    `json:"memory_mb"`
	Ready     bool   `json:"ready"`
	Config    struct {
		Path     *string `json:"path"`
		State    string  `json:"state"`
		Conflict *string `json:"conflict"`
	} `json:"config"`
	Dropin     string   `json:"dropin"`
	Instance   *string  `json:"instance"`
	Port       *int     `json:"port"`
	UsedMemory *string  `json:"used_memory"`
	Keys       *int64   `json:"keys"`
	Hits       *int64   `json:"hits"`
	Misses     *int64   `json:"misses"`
	Evicted    *int64   `json:"evicted"`
	HitRatio   *float64 `json:"hit_ratio"`
	Flushed    *int     `json:"flushed,omitempty"`
}

type objectCacheResponse struct {
	Data objectCache `json:"data"`
}

var objectCacheMemoryRe = regexp.MustCompile(`^([1-9][0-9]{0,4})(m|mb|g|gb)$`)

// objectCacheMemory is a size as Valkey writes it ("64mb", "1gb"), 16 MB to
// 8 GB, or the reason it is not one.
func objectCacheMemory(s string) (string, error) {
	m := objectCacheMemoryRe.FindStringSubmatch(strings.ToLower(strings.TrimSpace(s)))
	if m != nil {
		n, _ := strconv.Atoi(m[1])
		unit := m[2][:1]
		mb := n
		if unit == "g" {
			mb *= 1024
		}
		if mb >= 16 && mb <= 8192 {
			return m[1] + unit + "b", nil
		}
	}
	return "", fmt.Errorf("invalid memory %q: megabytes or gigabytes, 16mb to 8gb (64mb, 256mb, 1gb)", s)
}

func objectCachePath(app, suffix string) string {
	return cachePath(app, "/object"+suffix)
}

func objectCacheFail(action string, err error, ability string) error {
	output.Error("%s: %s", action, featureErrorHint(err, objectCacheMinAPI, ability))
	return err
}

// state says where the app stands, as the panel does.
func (o objectCache) state() string {
	switch {
	case !o.Supported:
		return "n/a (not a custom PHP app)"
	case !o.WordPress:
		return "n/a (no WordPress)"
	case !o.Enabled && o.Config.State == "disabled":
		return "off (WP_REDIS_DISABLED while the drop-in is there)"
	case !o.Enabled:
		return "off"
	case o.Instance == nil || *o.Instance != "running":
		return "on — its Valkey is not running"
	case o.Config.State != "on":
		return "on — Cipi's lines are not in wp-config.php"
	case o.Dropin == "redis-cache":
		return "on — WordPress uses it"
	case o.Dropin == "none":
		return "on — one step left in WordPress"
	}
	return "on — another plugin's drop-in"
}

func printObjectCache(o objectCache) {
	output.Header("Object cache — " + o.App)
	state := o.state()
	if o.Ready {
		state = output.Green.Sprint(state)
	}
	output.KeyValue(nil, "Cache", state)
	if !o.Supported || !o.WordPress {
		fmt.Println()
		return
	}
	output.KeyValue(nil, "Memory", o.Memory+"  (a Valkey of its own, nothing saved to disk)")
	if o.Enabled && o.Port != nil {
		output.KeyValue(nil, "Instance", fmt.Sprintf("127.0.0.1:%d", *o.Port))
	}
	if o.Keys != nil {
		line := fmt.Sprintf("%d key(s)", *o.Keys)
		if o.UsedMemory != nil {
			line += ", " + *o.UsedMemory
		}
		if o.HitRatio != nil {
			line += fmt.Sprintf(", %.1f%% of the reads found", *o.HitRatio)
		}
		output.KeyValue(nil, "Now", line)
	}
	if o.Config.Path != nil {
		output.KeyValue(nil, "wp-config.php", *o.Config.Path+"  ("+o.Config.State+")")
	}
	if o.Config.Conflict != nil {
		output.Warn("wp-config.php defines %s itself: it would win over Cipi's lines — remove the WP_REDIS_* lines of your own", *o.Config.Conflict)
	}
	if o.Enabled && o.Dropin == "none" {
		output.Info("One step in WordPress: Plugins → Add New → Redis Object Cache → Install, Activate; then Settings → Redis → Enable Object Cache")
	}
	fmt.Println()
}

var cacheObjectCmd = &cobra.Command{
	Use:   "object",
	Short: "The WordPress object cache of an app, on a Valkey of its own",
	Long: `The page cache answers the visitors who are not signed in without PHP. The
object cache speeds up what it never answers — wp-admin, signed-in visitors,
carts and checkouts — by keeping in memory what WordPress would ask MariaDB
again at every request: options, posts, terms, transients.

For a custom app that runs WordPress. The app gets a Valkey of its own (a
memory limit, the keys used least recently evicted, nothing saved to disk) and
Cipi writes its WP_REDIS_* constants in wp-config.php, as the app's user.
WordPress uses it once the plugin Redis Object Cache has installed its
drop-in: Plugins → Add New → Redis Object Cache, then Settings → Redis →
Enable Object Cache. No password is ever in an answer.

Requires Cipi 5.20.0+, cipi/api 1.50+ and the services-view / services-manage
abilities.

  cipi-cli cache object show blog
  cipi-cli cache object on blog --memory 128mb
  cipi-cli cache object flush blog
  cipi-cli cache object off blog

` + multiServerTip,
	Args: cobra.NoArgs,
	RunE: func(cmd *cobra.Command, args []string) error {
		return cmd.Help()
	},
}

var cacheObjectShowCmd = &cobra.Command{
	Use:     "show <app>",
	Aliases: []string{"status"},
	Short:   "The object cache of one app",
	Args:    cobra.ExactArgs(1),
	RunE: func(cmd *cobra.Command, args []string) error {
		client, err := mustClient()
		if err != nil {
			return err
		}
		var result objectCacheResponse
		if err := client.Get(objectCachePath(args[0], ""), &result); err != nil {
			return objectCacheFail("Failed to read the object cache", err, "services-view")
		}
		if jsonFlag {
			output.PrintJSON(result)
			return nil
		}
		printObjectCache(result.Data)
		return nil
	},
}

var cacheObjectOnCmd = &cobra.Command{
	Use:     "on <app>",
	Aliases: []string{"enable"},
	Short:   "Turn the object cache on, or change its memory",
	Long: `Turn the object cache on: a Valkey of its own and its WP_REDIS_* lines in
wp-config.php. On an app whose object cache is on already, --memory changes
its limit and what it holds stays.

Refused, with nothing changed: an app that is not a custom PHP app running
WordPress, a wp-config.php that defines a WP_REDIS_ constant itself or is a
link, more memory than the server gives caches (a quarter of its RAM, with
the page caches kept in memory).

  cipi-cli cache object on blog
  cipi-cli cache object on blog --memory 256mb`,
	Args: cobra.ExactArgs(1),
	RunE: func(cmd *cobra.Command, args []string) error {
		body := map[string]interface{}{"enabled": true}
		if raw, _ := cmd.Flags().GetString("memory"); raw != "" {
			memory, err := objectCacheMemory(raw)
			if err != nil {
				output.Error("%s", err)
				return err
			}
			body["memory"] = memory
		}
		client, err := mustClient()
		if err != nil {
			return err
		}
		var result objectCacheResponse
		if err := client.Put(objectCachePath(args[0], ""), body, &result); err != nil {
			return objectCacheFail("Failed to turn the object cache on", err, "services-manage")
		}
		if jsonFlag {
			output.PrintJSON(result)
			return nil
		}
		output.Success("Object cache on for %s — a Valkey of its own, %s at most", args[0], result.Data.Memory)
		if result.Data.Dropin == "none" {
			output.Info("One step in WordPress: Plugins → Add New → Redis Object Cache → Install, Activate; then Settings → Redis → Enable Object Cache")
		}
		fmt.Println()
		return nil
	},
}

var cacheObjectOffCmd = &cobra.Command{
	Use:     "off <app>",
	Aliases: []string{"disable"},
	Short:   "Turn the object cache off: its lines and its Valkey go",
	Args:    cobra.ExactArgs(1),
	RunE: func(cmd *cobra.Command, args []string) error {
		client, err := mustClient()
		if err != nil {
			return err
		}
		var result objectCacheResponse
		if err := client.Put(objectCachePath(args[0], ""), map[string]interface{}{"enabled": false}, &result); err != nil {
			return objectCacheFail("Failed to turn the object cache off", err, "services-manage")
		}
		if jsonFlag {
			output.PrintJSON(result)
			return nil
		}
		output.Success("Object cache off for %s — its Valkey and its memory are gone", args[0])
		if result.Data.Config.State == "disabled" {
			output.Info("The drop-in of Redis Object Cache is still there: wp-config.php says WP_REDIS_DISABLED. In WordPress: Settings → Redis → Disable Object Cache, then: cipi-cli cache object off %s", args[0])
		}
		fmt.Println()
		return nil
	},
}

var cacheObjectFlushCmd = &cobra.Command{
	Use:     "flush <app>",
	Aliases: []string{"clear"},
	Short:   "Empty the object cache of the app",
	Args:    cobra.ExactArgs(1),
	RunE: func(cmd *cobra.Command, args []string) error {
		client, err := mustClient()
		if err != nil {
			return err
		}
		var result objectCacheResponse
		if err := client.Post(objectCachePath(args[0], "/flush"), nil, &result); err != nil {
			return objectCacheFail("Failed to empty the object cache", err, "services-manage")
		}
		if jsonFlag {
			output.PrintJSON(result)
			return nil
		}
		if !result.Data.Enabled {
			output.Info("The object cache of %s is off — nothing to empty", args[0])
			fmt.Println()
			return nil
		}
		flushed := 0
		if result.Data.Flushed != nil {
			flushed = *result.Data.Flushed
		}
		output.Success("Object cache of %s emptied — %d key(s)", args[0], flushed)
		fmt.Println()
		return nil
	},
}

func init() {
	cacheObjectOnCmd.Flags().String("memory", "", "The memory of its Valkey: 16mb to 8gb (default 64mb)")
	cacheObjectCmd.AddCommand(cacheObjectShowCmd, cacheObjectOnCmd, cacheObjectOffCmd, cacheObjectFlushCmd)
	cacheCmd.AddCommand(cacheObjectCmd)
}
