package cmd

import (
	"errors"
	"fmt"
	"net/url"
	"os"
	"regexp"
	"strings"

	"github.com/cipi-sh/cli/internal/output"
	"github.com/spf13/cobra"
)

// The certificate authorities of a private network came with Cipi 5.33.0 and
// cipi/api 1.61: the CAs of your own the server trusts, and the ACME server
// new certificates are asked of.
const sslCAMinAPI = "1.61.0"

// What the server reads for a CA certificate.
const sslTrustMaxBytes = 65536

var (
	sslTrustNameRe  = regexp.MustCompile(`^[a-z0-9][a-z0-9-]{0,47}$`)
	sslAcmeServerRe = regexp.MustCompile(`^https://[A-Za-z0-9.-]+(:[0-9]{1,5})?(/[A-Za-z0-9._~%/-]*)?$`)
)

type sslTrustedCA struct {
	Name       string  `json:"name"`
	Subject    *string `json:"subject"`
	Issuer     *string `json:"issuer"`
	Expires    *string `json:"expires"`
	SHA256     *string `json:"sha256"`
	CA         bool    `json:"ca"`
	SelfSigned bool    `json:"self_signed"`
	Added      *bool   `json:"added,omitempty"`
}

type sslTrustListResponse struct {
	Data    []sslTrustedCA `json:"data"`
	Message string         `json:"message"`
}

type sslTrustAddResponse struct {
	Data    sslTrustedCA `json:"data"`
	Message string       `json:"message"`
}

type sslAcme struct {
	CA           string   `json:"ca"`
	Server       *string  `json:"server"`
	EAB          bool     `json:"eab"`
	EABKid       *string  `json:"eab_kid"`
	SetAt        *string  `json:"set_at"`
	Reachable    *bool    `json:"reachable"`
	Error        *string  `json:"error"`
	Certificates []string `json:"certificates"`
}

type sslAcmeResponse struct {
	Data    sslAcme `json:"data"`
	Message string  `json:"message"`
}

func strOr(s *string, empty string) string {
	if s == nil || *s == "" {
		return empty
	}
	return *s
}

// sslTrustCheck says what is wrong with a CA file before it leaves for the
// server: one certificate, no key. The server checks the rest — that it is a
// CA's, its dates.
func sslTrustCheck(text string) error {
	certs := 0
	for _, l := range pemLabels(text) {
		switch {
		case strings.HasSuffix(l, "PRIVATE KEY"):
			return errors.New("the file holds a private key: a CA is trusted by its certificate alone")
		case l == "CERTIFICATE":
			certs++
		}
	}
	switch {
	case certs == 0:
		return errors.New("not a PEM certificate (\"-----BEGIN CERTIFICATE-----\"): a .der or .cer is converted first: openssl x509 -inform der -in ca.cer -out ca.pem")
	case certs > 1:
		return fmt.Errorf("%d certificates: one CA per name — the root, and an intermediate under a name of its own only if a client needs it", certs)
	case len(text) > sslTrustMaxBytes:
		return fmt.Errorf("more than %d KB: a CA certificate is one or two", sslTrustMaxBytes/1024)
	}
	return nil
}

// sslAcmeCheck says what is wrong with the values of "ssl acme set".
func sslAcmeCheck(server, kid, hmac string) error {
	if !sslAcmeServerRe.MatchString(server) {
		return errors.New("--server is the https:// URL of the ACME directory, e.g. https://ca.internal:9000/acme/acme/directory")
	}
	if (kid == "") != (hmac == "") {
		return errors.New("an external account binding takes both --eab-kid and --eab-hmac")
	}
	return nil
}

func sslAcmeBody(server, kid, hmac string) map[string]interface{} {
	body := map[string]interface{}{"server": server}
	if kid != "" {
		body["eab_kid"] = kid
		body["eab_hmac"] = hmac
	}
	return body
}

func printTrusted(list []sslTrustedCA) {
	output.Header("Certificate authorities trusted by the server")
	if len(list) == 0 {
		output.Dim.Println("  none besides the public ones — cipi-cli ssl trust add root-ca.pem")
		fmt.Println()
		return
	}
	for _, ca := range list {
		output.KeyValue(nil, ca.Name, fmt.Sprintf("%s — until %s", strOr(ca.Subject, "?"), strOr(ca.Expires, "?")))
	}
	fmt.Println()
}

func printAcme(a sslAcme) {
	output.Header("Where certificates are asked for")
	if a.Server == nil || *a.Server == "" {
		output.KeyValue(nil, "CA", "Let's Encrypt")
		fmt.Println()
		output.Dim.Println("  A CA of your own: cipi-cli ssl acme set --server https://ca.internal/acme/acme/directory")
		fmt.Println()
		return
	}
	output.KeyValue(nil, "ACME server", *a.Server)
	if a.EAB {
		output.KeyValue(nil, "Account key", "EAB, key id "+strOr(a.EABKid, "?"))
	}
	switch {
	case a.Reachable != nil && *a.Reachable:
		output.KeyValue(nil, "Reachable", output.Green.Sprint("yes"))
	case a.Reachable != nil:
		output.KeyValue(nil, "Reachable", output.Red.Sprint("no")+" — "+strOr(a.Error, "?"))
	}
	certs := "none yet"
	if len(a.Certificates) > 0 {
		certs = strings.Join(a.Certificates, ", ")
	}
	output.KeyValue(nil, "Certificates", certs)
	fmt.Println()
	output.Dim.Println("  Each certificate renews where it was issued. Back to Let's Encrypt: cipi-cli ssl acme remove")
	fmt.Println()
}

var sslTrustCmd = &cobra.Command{
	Use:   "trust",
	Short: "The CAs of your own the server trusts, besides the public ones",
	Long: `The certificate authorities of your own the server trusts: the root of your
company's CA, say. curl and the post-deploy health check, PHP, Git, Composer
and certbot on the server then trust what it signs — an app served with such a
certificate, a Git server, the ACME server of that CA.

  cipi-cli ssl trust list
  cipi-cli ssl trust add root-ca.pem [--name acme-root]
  cipi-cli ssl trust remove acme-root

Requires Cipi 5.33.0+, cipi/api 1.61+ and the ssl-manage ability.`,
}

var sslTrustListCmd = &cobra.Command{
	Use:   "list",
	Short: "List the CAs of your own the server trusts",
	Args:  cobra.NoArgs,
	RunE: func(cmd *cobra.Command, args []string) error {
		client, err := mustClient()
		if err != nil {
			return err
		}
		var result sslTrustListResponse
		if err := client.Get("/api/ssl/trust", &result); err != nil {
			output.Error("Failed to read the trusted CAs: %s", featureErrorHint(err, sslCAMinAPI, "ssl-manage"))
			return err
		}
		if jsonFlag {
			output.PrintJSON(result.Data)
			return nil
		}
		printTrusted(result.Data)
		return nil
	},
}

var sslTrustAddCmd = &cobra.Command{
	Use:   "add <ca.pem>",
	Short: "Trust a CA of your own on the server",
	Long: `Trust a CA of your own on the server: its certificate, in PEM, one per name.
The file is read here and sent over HTTPS; the server refuses a server's
certificate (trust the CA that issued it) and an expired one, in its words.

  cipi-cli ssl trust add root-ca.pem
  cipi-cli prod ssl trust add root-ca.pem --name acme-root`,
	Args: cobra.ExactArgs(1),
	RunE: func(cmd *cobra.Command, args []string) error {
		name, _ := cmd.Flags().GetString("name")
		if name != "" && !sslTrustNameRe.MatchString(name) {
			err := fmt.Errorf("--name: lowercase letters, digits and - (48 at most)")
			output.Error("%s", err)
			return err
		}
		info, err := os.Stat(args[0])
		if err != nil || info.IsDir() || info.Size() > sslTrustMaxBytes {
			err = fmt.Errorf("%s is not a readable CA certificate", args[0])
			output.Error("%s", err)
			return err
		}
		data, err := os.ReadFile(args[0])
		if err != nil {
			output.Error("%s", err)
			return err
		}
		if err := sslTrustCheck(string(data)); err != nil {
			output.Error("%s", err)
			return err
		}
		client, err := mustClient()
		if err != nil {
			return err
		}
		body := map[string]interface{}{"certificate": string(data)}
		if name != "" {
			body["name"] = name
		}
		var result sslTrustAddResponse
		if err := client.Post("/api/ssl/trust", body, &result); err != nil {
			output.Error("The CA was not trusted: %s", featureErrorHint(err, sslCAMinAPI, "ssl-manage"))
			return err
		}
		if jsonFlag {
			output.PrintJSON(result.Data)
			return nil
		}
		if result.Data.Added != nil && !*result.Data.Added {
			output.Info("Already trusted, as '%s'", result.Data.Name)
		} else {
			output.Success("Trusted: %s — %s", result.Data.Name, strOr(result.Data.Subject, "?"))
			output.KeyValue(nil, "SHA-256", strOr(result.Data.SHA256, "?"))
			output.KeyValue(nil, "Expires", strOr(result.Data.Expires, "?"))
		}
		fmt.Println()
		return nil
	},
}

var sslTrustRemoveCmd = &cobra.Command{
	Use:   "remove <name>",
	Short: "Stop trusting a CA of your own",
	Args:  cobra.ExactArgs(1),
	RunE: func(cmd *cobra.Command, args []string) error {
		yes, _ := cmd.Flags().GetBool("yes")
		if !yes && !jsonFlag {
			if !output.Confirm(fmt.Sprintf("Stop trusting '%s' on the server?", args[0])) {
				output.Info("Nothing removed")
				return nil
			}
		}
		client, err := mustClient()
		if err != nil {
			return err
		}
		var result sslTrustListResponse
		if err := client.Delete("/api/ssl/trust/"+url.PathEscape(args[0]), nil, &result); err != nil {
			output.Error("The CA was not removed: %s", featureErrorHint(err, sslCAMinAPI, "ssl-manage"))
			return err
		}
		if jsonFlag {
			output.PrintJSON(result.Data)
			return nil
		}
		output.Success("No longer trusted: %s", args[0])
		fmt.Println()
		return nil
	},
}

var sslAcmeCmd = &cobra.Command{
	Use:   "acme",
	Short: "Where new certificates are asked for: Let's Encrypt or an ACME CA of your own",
	Long: `Where every new certificate — apps, previews, the panels — is asked for: Let's
Encrypt, or the ACME server of a CA of your own (step-ca, Vault PKI, EJBCA…)
for a server the internet cannot reach. Each certificate renews where it was
issued.

  cipi-cli ssl acme show
  cipi-cli ssl acme set --server https://ca.internal:9000/acme/acme/directory
  cipi-cli ssl acme set --server https://ca.internal/directory --eab-kid ID --eab-hmac KEY
  cipi-cli ssl acme remove          back to Let's Encrypt

The server is asked for its directory first: trust its root before
(cipi-cli ssl trust add) when its certificate is one of your CA.

Requires Cipi 5.33.0+, cipi/api 1.61+ and the ssl-manage ability.`,
}

var sslAcmeShowCmd = &cobra.Command{
	Use:   "show",
	Short: "Where new certificates are asked for",
	Args:  cobra.NoArgs,
	RunE: func(cmd *cobra.Command, args []string) error {
		client, err := mustClient()
		if err != nil {
			return err
		}
		var result sslAcmeResponse
		if err := client.Get("/api/ssl/acme", &result); err != nil {
			output.Error("Failed to read the ACME CA: %s", featureErrorHint(err, sslCAMinAPI, "ssl-manage"))
			return err
		}
		if jsonFlag {
			output.PrintJSON(result.Data)
			return nil
		}
		printAcme(result.Data)
		return nil
	},
}

var sslAcmeSetCmd = &cobra.Command{
	Use:   "set",
	Short: "Ask new certificates of an ACME server of your own",
	Example: `  cipi-cli ssl acme set --server https://ca.internal:9000/acme/acme/directory
  cipi-cli prod ssl acme set --server https://ca.internal/directory --eab-kid kid-1 --eab-hmac KEY`,
	Args: cobra.NoArgs,
	RunE: func(cmd *cobra.Command, args []string) error {
		server, _ := cmd.Flags().GetString("server")
		kid, _ := cmd.Flags().GetString("eab-kid")
		hmac, _ := cmd.Flags().GetString("eab-hmac")
		if err := sslAcmeCheck(server, kid, hmac); err != nil {
			output.Error("%s", err)
			return err
		}
		client, err := mustClient()
		if err != nil {
			return err
		}
		var result sslAcmeResponse
		if err := client.Put("/api/ssl/acme", sslAcmeBody(server, kid, hmac), &result); err != nil {
			output.Error("The ACME server was not set: %s", featureErrorHint(err, sslCAMinAPI, "ssl-manage"))
			return err
		}
		if jsonFlag {
			output.PrintJSON(result.Data)
			return nil
		}
		output.Success("New certificates are asked of %s", server)
		output.Dim.Println("  Certificates issued before keep renewing where they came from, until they are asked for again.")
		fmt.Println()
		return nil
	},
}

var sslAcmeRemoveCmd = &cobra.Command{
	Use:   "remove",
	Short: "Back to Let's Encrypt for new certificates",
	Args:  cobra.NoArgs,
	RunE: func(cmd *cobra.Command, args []string) error {
		client, err := mustClient()
		if err != nil {
			return err
		}
		var result sslAcmeResponse
		if err := client.Delete("/api/ssl/acme", nil, &result); err != nil {
			output.Error("Failed: %s", featureErrorHint(err, sslCAMinAPI, "ssl-manage"))
			return err
		}
		if jsonFlag {
			output.PrintJSON(result.Data)
			return nil
		}
		output.Success("New certificates are asked of Let's Encrypt")
		fmt.Println()
		return nil
	},
}

func init() {
	sslTrustAddCmd.Flags().String("name", "", "A name for it (lowercase letters, digits, -); from its CN when left out")
	sslTrustRemoveCmd.Flags().BoolP("yes", "y", false, "Skip confirmation")
	sslAcmeSetCmd.Flags().String("server", "", "The https:// URL of the ACME directory")
	sslAcmeSetCmd.Flags().String("eab-kid", "", "External account binding: the key id the CA gave")
	sslAcmeSetCmd.Flags().String("eab-hmac", "", "External account binding: the HMAC key the CA gave")

	sslTrustCmd.AddCommand(sslTrustListCmd, sslTrustAddCmd, sslTrustRemoveCmd)
	sslAcmeCmd.AddCommand(sslAcmeShowCmd, sslAcmeSetCmd, sslAcmeRemoveCmd)
	sslCmd.AddCommand(sslTrustCmd, sslAcmeCmd)
}
