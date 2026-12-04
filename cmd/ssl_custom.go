package cmd

import (
	"errors"
	"fmt"
	"os"
	"regexp"
	"strings"

	"github.com/cipi-sh/cli/internal/output"
	"github.com/spf13/cobra"
)

// A certificate of your own for an app came with Cipi 5.25.0 and cipi/api 1.54.
const sslCustomMinAPI = "1.54.0"

// What the server reads for a certificate, its chain and its key together.
const sslCustomMaxBytes = 262144

type sslCustomCertificate struct {
	App         string   `json:"app"`
	Installed   bool     `json:"installed"`
	Active      bool     `json:"active"`
	Names       []string `json:"names"`
	Subject     *string  `json:"subject"`
	Issuer      *string  `json:"issuer"`
	SelfSigned  bool     `json:"self_signed"`
	NotBefore   *string  `json:"not_before"`
	NotAfter    *string  `json:"not_after"`
	ExpiresAt   *string  `json:"expires_at"`
	DaysLeft    *int     `json:"days_left"`
	ChainLength int      `json:"chain_length"`
	Fingerprint *string  `json:"fingerprint_sha256"`
}

type sslCustomResponse struct {
	Data    sslCustomCertificate `json:"data"`
	Notes   []string             `json:"notes"`
	Message string               `json:"message"`
}

var pemBlockRe = regexp.MustCompile(`(?m)^-----BEGIN ([A-Z0-9 ]+)-----\s*$`)

// pemLabels lists the PEM blocks of a text, in order: "CERTIFICATE",
// "PRIVATE KEY", "RSA PRIVATE KEY"…
func pemLabels(text string) []string {
	text = strings.ReplaceAll(text, "\r\n", "\n")
	var labels []string
	for _, m := range pemBlockRe.FindAllStringSubmatch(text, -1) {
		labels = append(labels, m[1])
	}
	return labels
}

// sslCustomCheck says what is wrong with the files before anything leaves
// for the server: the server checks the rest — that the key is the
// certificate's, the dates, the names. An error never quotes the key.
func sslCustomCheck(certificate, privateKey, chain string) error {
	hasCert, keyInCert := false, false
	for _, l := range pemLabels(certificate) {
		switch {
		case l == "CERTIFICATE" || l == "TRUSTED CERTIFICATE":
			hasCert = true
		case strings.HasSuffix(l, "PRIVATE KEY"):
			keyInCert = true
		}
	}
	if !hasCert {
		return errors.New("--cert is not a PEM certificate (\"-----BEGIN CERTIFICATE-----\"): a .der, .p12 or .pfx is converted with openssl first")
	}
	if keyInCert {
		return errors.New("--cert holds a private key: give the certificate (or the full chain) with --cert and the key with --key")
	}
	var keys []string
	for _, l := range pemLabels(privateKey) {
		if strings.HasSuffix(l, "PRIVATE KEY") {
			keys = append(keys, l)
		}
	}
	switch {
	case len(keys) == 0:
		return errors.New("--key is not a PEM private key (\"-----BEGIN PRIVATE KEY-----\")")
	case len(keys) > 1:
		return errors.New("--key holds more than one key")
	case keys[0] == "ENCRYPTED PRIVATE KEY" || strings.Contains(privateKey, "Proc-Type: 4,ENCRYPTED"):
		return errors.New("--key is protected by a passphrase: the web server could not read it. Remove it first: openssl pkey -in key.pem -out key-plain.pem")
	}
	if strings.TrimSpace(chain) != "" {
		chainCert := false
		for _, l := range pemLabels(chain) {
			if strings.HasSuffix(l, "PRIVATE KEY") {
				return errors.New("--chain holds a private key: it takes the CA's certificates only")
			}
			if l == "CERTIFICATE" {
				chainCert = true
			}
		}
		if !chainCert {
			return errors.New("--chain is not a PEM certificate")
		}
	}
	if len(certificate)+len(privateKey)+len(chain) > sslCustomMaxBytes {
		return fmt.Errorf("more than %d KB: a certificate, its chain and a key are a few", sslCustomMaxBytes/1024)
	}
	return nil
}

// sslCustomBody reads the files and makes the request: certificate,
// private_key and, when it is a file of its own, chain.
func sslCustomBody(certPath, keyPath, chainPath string) (map[string]interface{}, error) {
	read := func(flag, path string) (string, error) {
		if path == "" {
			return "", fmt.Errorf("%s is required", flag)
		}
		info, err := os.Stat(path)
		if err != nil || info.IsDir() {
			return "", fmt.Errorf("%s: %s is not a readable file", flag, path)
		}
		if info.Size() > sslCustomMaxBytes {
			return "", fmt.Errorf("%s: %s is more than %d KB: not a certificate or a key", flag, path, sslCustomMaxBytes/1024)
		}
		data, err := os.ReadFile(path)
		if err != nil {
			return "", fmt.Errorf("%s: %s is not a readable file", flag, path)
		}
		return string(data), nil
	}
	certificate, err := read("--cert", certPath)
	if err != nil {
		return nil, err
	}
	privateKey, err := read("--key", keyPath)
	if err != nil {
		return nil, err
	}
	chain := ""
	if chainPath != "" {
		if chain, err = read("--chain", chainPath); err != nil {
			return nil, err
		}
	}
	if err := sslCustomCheck(certificate, privateKey, chain); err != nil {
		return nil, err
	}
	body := map[string]interface{}{"certificate": certificate, "private_key": privateKey}
	if strings.TrimSpace(chain) != "" {
		body["chain"] = chain
	}
	return body, nil
}

// sslCustomSummary is what "ssl custom show" prints, row by row.
func sslCustomSummary(c sslCustomCertificate) [][2]string {
	if !c.Installed {
		return [][2]string{{"Certificate", "none of your own"}}
	}
	text := func(s *string) string {
		if s == nil || *s == "" {
			return "—"
		}
		return *s
	}
	served := "yes"
	if !c.Active {
		served = "no — it is on the server and the app is not served with it"
	}
	rows := [][2]string{
		{"Certificate", "your own"},
		{"Served", served},
		{"Names", strings.Join(c.Names, ", ")},
		{"Issuer", text(c.Issuer)},
	}
	if c.SelfSigned {
		rows = append(rows, [2]string{"", "self-signed: browsers do not trust it"})
	}
	expires := text(c.NotAfter)
	if c.DaysLeft != nil {
		switch {
		case *c.DaysLeft < 0:
			expires += fmt.Sprintf(" — expired %d day(s) ago", -*c.DaysLeft)
		default:
			expires += fmt.Sprintf(" — %d day(s) left", *c.DaysLeft)
		}
	}
	rows = append(rows, [2]string{"Expires", expires})
	chain := fmt.Sprintf("%d certificate(s)", c.ChainLength)
	if c.ChainLength <= 1 && !c.SelfSigned {
		chain += " — without its chain: some clients will not trust it"
	}
	rows = append(rows, [2]string{"Chain", chain}, [2]string{"SHA-256", text(c.Fingerprint)})
	return rows
}

func printSSLCustom(c sslCustomCertificate) {
	output.Header(fmt.Sprintf("Certificate of your own — %s", c.App))
	for _, row := range sslCustomSummary(c) {
		output.KeyValue(nil, row[0], row[1])
	}
	if c.Installed {
		fmt.Println()
		output.Dim.Println("  Nothing renews it: install the next one the same way before it expires.")
	} else {
		fmt.Println()
		output.Dim.Printf("  cipi-cli ssl custom install %s --cert fullchain.pem --key privkey.pem\n", c.App)
	}
	fmt.Println()
}

var sslCustomCmd = &cobra.Command{
	Use:   "custom",
	Short: "A certificate of your own for an app, instead of Let's Encrypt's",
	Long: `A certificate of your own — bought from a CA, issued by a company's CA, made
by hand — served instead of the Let's Encrypt one Cipi issues and renews.

  cipi-cli ssl custom show myapp
  cipi-cli ssl custom install myapp --cert fullchain.pem --key privkey.pem
  cipi-cli ssl custom remove myapp          back to Let's Encrypt

Nothing renews such a certificate: "show" says when it expires, and the next
one is installed the same way. The Let's Encrypt certificate the app had
stays on the server and keeps renewing: it is what "remove" goes back to.

Requires Cipi 5.25.0+, cipi/api 1.54+ and the ssl-manage ability.`,
}

var sslCustomShowCmd = &cobra.Command{
	Use:   "show <app>",
	Short: "The certificate of its own an app has: names, issuer, expiry",
	Example: `  cipi-cli ssl custom show myapp
  cipi-cli prod ssl custom show myapp --json`,
	Args: cobra.ExactArgs(1),
	RunE: func(cmd *cobra.Command, args []string) error {
		client, err := mustClient()
		if err != nil {
			return err
		}
		var result sslCustomResponse
		if err := client.Get(appAPIPath(args[0], "/ssl/custom"), &result); err != nil {
			output.Error("Failed to read the certificate: %s", featureErrorHint(err, sslCustomMinAPI, "ssl-manage"))
			return err
		}
		if jsonFlag {
			output.PrintJSON(result.Data)
			return nil
		}
		if result.Data.App == "" {
			result.Data.App = args[0]
		}
		printSSLCustom(result.Data)
		return nil
	},
}

var sslCustomInstallCmd = &cobra.Command{
	Use:   "install <app>",
	Short: "Install a certificate of your own, or the next one over it",
	Long: `Install a certificate of your own for the app, or the next one over the one
installed. The app is served with it instead of the Let's Encrypt one.

  --cert    the certificate in PEM — with its chain after it (a fullchain.pem)
  --key     its private key in PEM, without a passphrase
  --chain   the CA's certificates, when they are a file of their own

The files are read here and sent in one request, over HTTPS; the server hands
the key to Cipi on standard input and keeps it nowhere else. The server checks
that the key is the certificate's, the dates and that the certificate is valid
for the app's domain: what it refuses is the error, in its words.

  cipi-cli ssl custom install myapp --cert fullchain.pem --key privkey.pem
  cipi-cli ssl custom install myapp --cert cert.pem --key key.pem --chain ca-bundle.pem`,
	Example: `  cipi-cli ssl custom install myapp --cert fullchain.pem --key privkey.pem
  cipi-cli prod ssl custom install myapp --cert cert.pem --key key.pem --chain ca-bundle.pem`,
	Args: cobra.ExactArgs(1),
	RunE: func(cmd *cobra.Command, args []string) error {
		certPath, _ := cmd.Flags().GetString("cert")
		keyPath, _ := cmd.Flags().GetString("key")
		chainPath, _ := cmd.Flags().GetString("chain")

		body, err := sslCustomBody(certPath, keyPath, chainPath)
		if err != nil {
			output.Error("%s", err)
			return err
		}
		client, err := mustClient()
		if err != nil {
			return err
		}

		output.Info("Installing the certificate for '%s'...", args[0])
		var result sslCustomResponse
		if err := client.Put(appAPIPath(args[0], "/ssl/custom"), body, &result); err != nil {
			output.Error("The certificate was not installed: %s", featureErrorHint(err, sslCustomMinAPI, "ssl-manage"))
			return err
		}
		if jsonFlag {
			output.PrintJSON(result)
			return nil
		}
		output.Success("Certificate of your own installed for '%s'", args[0])
		if result.Data.App == "" {
			result.Data.App = args[0]
		}
		for _, row := range sslCustomSummary(result.Data) {
			output.KeyValue(nil, row[0], row[1])
		}
		for _, note := range result.Notes {
			output.Warn("%s", note)
		}
		fmt.Println()
		output.Dim.Println("  Nothing renews it: install the next one the same way before it expires.")
		fmt.Println()
		return nil
	},
}

var sslCustomRemoveCmd = &cobra.Command{
	Use:   "remove <app>",
	Short: "Remove the certificate of your own: back to Let's Encrypt",
	Long: `Remove the certificate of your own. The app is served with its Let's Encrypt
(or Cloudflare Origin CA) certificate again — or over http:// when it has
none, and the command says so.

  cipi-cli ssl custom remove myapp
  cipi-cli ssl custom remove myapp --yes`,
	Args: cobra.ExactArgs(1),
	RunE: func(cmd *cobra.Command, args []string) error {
		yes, _ := cmd.Flags().GetBool("yes")
		if !yes && !jsonFlag {
			if !output.Confirm(fmt.Sprintf("Remove the certificate of your own from '%s'?", args[0])) {
				output.Info("Nothing removed")
				return nil
			}
		}
		client, err := mustClient()
		if err != nil {
			return err
		}
		var result sslCustomResponse
		if err := client.Delete(appAPIPath(args[0], "/ssl/custom"), nil, &result); err != nil {
			output.Error("The certificate was not removed: %s", featureErrorHint(err, sslCustomMinAPI, "ssl-manage"))
			return err
		}
		if jsonFlag {
			output.PrintJSON(result)
			return nil
		}
		output.Success("Certificate of your own removed from '%s'", args[0])
		for _, note := range result.Notes {
			output.Warn("%s", note)
		}
		fmt.Println()
		return nil
	},
}

func init() {
	sslCustomInstallCmd.Flags().String("cert", "", "The certificate in PEM, with its chain after it (fullchain.pem)")
	sslCustomInstallCmd.Flags().String("key", "", "Its private key in PEM, without a passphrase")
	sslCustomInstallCmd.Flags().String("chain", "", "The CA's certificates, when they are a file of their own")
	sslCustomRemoveCmd.Flags().BoolP("yes", "y", false, "Skip confirmation")

	sslCustomCmd.AddCommand(sslCustomShowCmd, sslCustomInstallCmd, sslCustomRemoveCmd)
	sslCmd.AddCommand(sslCustomCmd)
}
