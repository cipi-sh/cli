package cmd

import (
	"fmt"
	"strings"

	"github.com/cipi-sh/cli/internal/output"
	"github.com/spf13/cobra"
)

// The report of names held under another app's wildcard came with Cipi
// 5.23.0 and cipi/api 1.52 (abilities nginx-view, nginx-manage).
const wildcardsMinAPI = "1.52.0"

// heldName is a name under another app's wildcard that Cipi holds until it
// has HTTPS (or HTTP/3) of its own.
type heldName struct {
	Name        string   `json:"name"`
	Wildcard    string   `json:"wildcard"`
	App         *string  `json:"app"`
	WildcardApp *string  `json:"wildcard_app"`
	HTTPS       bool     `json:"https"`
	HTTP3       bool     `json:"http3"`
	Sockets     []string `json:"sockets"`
}

type wildcardsReport struct {
	Active bool       `json:"active"`
	File   *string    `json:"file"`
	Names  []heldName `json:"names"`
}

type wildcardsResponse struct {
	Data wildcardsReport `json:"data"`
}

// heldWhere says where a name is held: HTTPS, HTTP/3, or the sockets of one
// address family when its vhost was edited by hand.
func heldWhere(h heldName) string {
	families := map[string]bool{}
	for _, s := range h.Sockets {
		families[s] = true
	}
	oneFamily := (families["tcp4"] != families["tcp6"]) || (families["quic4"] != families["quic6"])
	if oneFamily {
		return strings.Join(h.Sockets, ", ")
	}
	switch {
	case h.HTTPS && h.HTTP3:
		return "HTTPS and HTTP/3"
	case h.HTTPS:
		return "HTTPS"
	case h.HTTP3:
		return "HTTP/3"
	}
	return strings.Join(h.Sockets, ", ")
}

// heldFix is the command that takes a name off the list, when there is one.
func heldFix(h heldName) string {
	if h.HTTPS && h.App != nil && *h.App != "" {
		return "cipi-cli ssl install " + *h.App
	}
	return ""
}

func printWildcards(r wildcardsReport) {
	output.Header("Names under another app's wildcard")
	if len(r.Names) == 0 {
		output.Success("None held: every name under a wildcard answers where the wildcard does")
		fmt.Println()
		return
	}
	t := output.NewTable("NAME", "UNDER", "APP", "WILDCARD'S APP", "REFUSED ON", "HTTPS FOR IT")
	for _, h := range r.Names {
		app, wapp := "-", "-"
		if h.App != nil && *h.App != "" {
			app = *h.App
		}
		if h.WildcardApp != nil && *h.WildcardApp != "" {
			wapp = *h.WildcardApp
		}
		fix := heldFix(h)
		if fix == "" {
			fix = "-"
		}
		t.Row(h.Name, h.Wildcard, app, wapp, heldWhere(h), fix)
	}
	t.Flush()
	fmt.Println()
	output.Dim.Println("  Without the guard those requests would be answered by the wildcard's app.")
	output.Dim.Println("  Plain HTTP always reaches the right one.")
	fmt.Println()
}

var nginxWildcardsCmd = &cobra.Command{
	Use:   "wildcards",
	Short: "Names under another app's wildcard, held until they have HTTPS of their own",
	Long: `With *.example.com on one app and crm.example.com on another, nginx answers
https://crm.example.com with the wildcard's app for as long as crm has no
certificate of its own. Cipi refuses those requests instead: this lists the
names it holds, the wildcard above each and the command that ends it
("cipi nginx wildcards" on the host). An empty list is the normal state.

  cipi-cli nginx wildcards          the report
  cipi-cli nginx wildcards --sync   write the guard again from what nginx loads (a vhost changed by hand)

Requires Cipi 5.23.0+, cipi/api 1.52+ and the nginx-view ability
(nginx-manage for --sync).`,
	Example: `  cipi-cli nginx wildcards
  cipi-cli prod nginx wildcards --json
  cipi-cli nginx wildcards --sync`,
	Args: cobra.NoArgs,
	RunE: func(cmd *cobra.Command, args []string) error {
		sync, _ := cmd.Flags().GetBool("sync")
		client, err := mustClient()
		if err != nil {
			return err
		}
		var result wildcardsResponse
		if sync {
			if err := client.Post("/api/nginx/wildcards/sync", nil, &result); err != nil {
				output.Error("Failed to write the guard again: %s", featureErrorHint(err, wildcardsMinAPI, "nginx-manage"))
				return err
			}
		} else if err := client.Get("/api/nginx/wildcards", &result); err != nil {
			output.Error("Failed to read the names under a wildcard: %s", featureErrorHint(err, wildcardsMinAPI, "nginx-view"))
			return err
		}
		if jsonFlag {
			output.PrintJSON(result.Data)
			return nil
		}
		if sync {
			output.Success("Guard written again from what nginx loads")
		}
		printWildcards(result.Data)
		return nil
	},
}

func init() {
	nginxWildcardsCmd.Flags().Bool("sync", false, "Write the guard again from what nginx loads, then report")
	nginxCmd.AddCommand(nginxWildcardsCmd)
}
