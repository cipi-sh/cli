package api

import (
	"encoding/json"
	"errors"
	"fmt"
	"net/url"
	"regexp"
	"strings"
)

// AWS for an app (cipi/api 1.58.0, Cipi 5.30.0 on an EC2 instance): its mail
// through Amazon SES and its files on an S3 bucket of its own. Paths, request
// bodies checked as the API checks them, and what comes back — kept here so
// that a program embedding the package asks the same way.
//
// Nothing here deletes: an SES identity, a bucket and AWS itself are removed
// at the server's shell only (sudo cipi aws mail|storage <app> destroy,
// sudo cipi aws uninstall). The API has no route for them either.

// AwsMinAPI is the cipi/api release with the AWS routes.
const AwsMinAPI = "1.58.0"

var (
	awsDomain = regexp.MustCompile(`^([a-z0-9]([a-z0-9-]{0,61}[a-z0-9])?\.)+[a-z]{2,63}$`)
	awsPrefix = regexp.MustCompile(`^[a-z0-9][a-z0-9._/-]{0,126}/$`)
	awsFrom   = regexp.MustCompile(`^[A-Za-z0-9._-][A-Za-z0-9._/-]{0,254}$`)
)

// AwsMaxPublic is how many public prefixes a bucket may have.
const AwsMaxPublic = 10

// AwsAppPath is /api/apps/{name}/aws followed by suffix ("", "/doctor",
// "/mail", "/storage", "/storage/sync", "/keys/rotate").
func AwsAppPath(app, suffix string) string {
	return "/api/apps/" + url.PathEscape(app) + "/aws" + suffix
}

// AwsMailBody is the body of POST /api/apps/{name}/aws/mail, or an error for
// a domain the API would refuse.
func AwsMailBody(domain string, force bool) (map[string]interface{}, error) {
	d := strings.ToLower(strings.TrimSpace(domain))
	if !awsDomain.MatchString(d) {
		return nil, fmt.Errorf("not a domain: %q (the domain the app sends from, example.com)", domain)
	}
	body := map[string]interface{}{"domain": d}
	if force {
		body["force"] = true
	}
	return body, nil
}

// AwsPrefixOK says whether p is a prefix of a bucket: relative, lower case,
// ending with "/", without ".." or "//".
func AwsPrefixOK(p string) bool {
	return awsPrefix.MatchString(p) && !strings.Contains(p, "..") && !strings.Contains(p, "//")
}

// AwsPublicPrefixes splits "avatars/,media/ docs/" into prefixes, once each,
// in the order given. "none" (or nothing) is no public prefix: the bucket is
// private.
func AwsPublicPrefixes(args ...string) ([]string, error) {
	seen := map[string]bool{}
	out := []string{}
	for _, a := range args {
		for _, p := range strings.FieldsFunc(a, func(r rune) bool { return r == ',' || r == ' ' }) {
			if p == "none" {
				continue
			}
			if !AwsPrefixOK(p) {
				return nil, fmt.Errorf("not a prefix of the bucket: %q (relative, lower case, ending with /: avatars/, media/public/)", p)
			}
			if !seen[p] {
				seen[p] = true
				out = append(out, p)
			}
		}
	}
	if len(out) > AwsMaxPublic {
		return nil, fmt.Errorf("at most %d public prefixes", AwsMaxPublic)
	}
	return out, nil
}

// AwsStorageBody is the body of POST /api/apps/{name}/aws/storage: the public
// prefixes given replace the bucket's; none given makes it all private.
func AwsStorageBody(public []string, force bool) map[string]interface{} {
	if public == nil {
		public = []string{}
	}
	body := map[string]interface{}{"public": public}
	if force {
		body["force"] = true
	}
	return body
}

// AwsSyncBody is the body of POST /api/apps/{name}/aws/storage/sync — nil
// when neither is given (a classic WordPress copies wp-content/uploads) — or
// an error for a folder outside the app's ~/shared or a prefix that is not one.
func AwsSyncBody(from, to string) (map[string]interface{}, error) {
	body := map[string]interface{}{}
	if from != "" {
		if !awsFrom.MatchString(from) || strings.Contains(from, "..") {
			return nil, fmt.Errorf("--from: a folder inside the app's ~/shared, without .. (storage/app/public)")
		}
		body["from"] = from
	}
	if to != "" {
		if !AwsPrefixOK(to) {
			return nil, fmt.Errorf("--to: a prefix of the bucket, relative, ending with / (media/)")
		}
		body["to"] = to
	}
	if len(body) == 0 {
		return nil, nil
	}
	return body, nil
}

// AwsNotSetUp says whether the API answered 409: AWS is not set up on the
// server, or the server is not an EC2 instance.
func AwsNotSetUp(err error) bool {
	var apiErr *APIError
	return errors.As(err, &apiErr) && apiErr.Status == 409
}

// AwsServerApp is an app with SES or S3 on, in GET /api/aws.
type AwsServerApp struct {
	App             string `json:"app"`
	Mail            string `json:"mail"`
	MailAttached    bool   `json:"mail_attached"`
	Bucket          string `json:"bucket"`
	StorageAttached bool   `json:"storage_attached"`
	// Cipi 5.32.0: the database, cache and queues of the app.
	Database         string   `json:"database"`
	DatabaseAttached bool     `json:"database_attached"`
	Cache            string   `json:"cache"`
	CacheAttached    bool     `json:"cache_attached"`
	Queues           []string `json:"queues"`
	QueuesAttached   bool     `json:"queues_attached"`
}

// AwsServer is data of GET /api/aws.
type AwsServer struct {
	Installed      bool           `json:"installed"`
	EC2            bool           `json:"ec2"`
	Account        string         `json:"account"`
	Region         string         `json:"region"`
	Role           string         `json:"role"`
	InstalledAt    string         `json:"installed_at"`
	Guard          bool           `json:"guard"`
	BoundaryPolicy string         `json:"boundary_policy"`
	SuggestedRole  string         `json:"suggested_role"`
	Apps           []AwsServerApp `json:"apps"`
	Instances      []AwsInstance  `json:"instances"`
}

// AwsPolicy is data of GET /api/aws/policy: the IAM policies to create, with
// the server's account filled in — and, from a server that knows Lambda, a
// third one for the same role (`cipi serverless`), empty otherwise.
type AwsPolicy struct {
	Account                string          `json:"account"`
	Region                 string          `json:"region"`
	BoundaryName           string          `json:"boundary_name"`
	RoleName               string          `json:"role_name"`
	BoundaryPolicy         json.RawMessage `json:"boundary_policy"`
	ServerPolicy           json.RawMessage `json:"server_policy"`
	ServerLambdaPolicyName string          `json:"server_lambda_policy_name,omitempty"`
	ServerLambdaPolicy     json.RawMessage `json:"server_lambda_policy,omitempty"`
	ServerDataPolicyName   string          `json:"server_data_policy_name,omitempty"`
	ServerDataPolicy       json.RawMessage `json:"server_data_policy,omitempty"`
}

// AwsRecord is a DNS record to add for the SES identity (DKIM: CNAME).
type AwsRecord struct {
	Type  string `json:"type"`
	Name  string `json:"name"`
	Value string `json:"value"`
}

// AwsMail is an app's SES identity.
type AwsMail struct {
	Domain     string      `json:"domain"`
	Attached   bool        `json:"attached"`
	Created    bool        `json:"created"`
	Found      bool        `json:"found"`
	Verified   bool        `json:"verified"`
	DkimStatus string      `json:"dkim_status"`
	Records    []AwsRecord `json:"records"`
	// Sandbox: the account sends only to verified addresses (nil: unknown).
	Sandbox *bool  `json:"sandbox"`
	Max24h  *int64 `json:"max_24h"`
}

// AwsStorage is an app's bucket.
type AwsStorage struct {
	Bucket   string   `json:"bucket"`
	Public   []string `json:"public"`
	Attached bool     `json:"attached"`
	Created  bool     `json:"created"`
}

// AwsApp is data of GET /api/apps/{name}/aws. KeyID is the access key id;
// the secret is never in an answer.
type AwsApp struct {
	App     string      `json:"app"`
	Target  string      `json:"target"`
	Region  string      `json:"region"`
	User    string      `json:"user"`
	KeyID   string      `json:"key_id"`
	Mail    *AwsMail    `json:"mail"`
	Storage *AwsStorage `json:"storage"`
	// Cipi 5.32.0, cipi/api 1.60.0.
	Database *AwsDatabase `json:"database"`
	Cache    *AwsCache    `json:"cache"`
	Queues   *AwsQueues   `json:"queues"`
}

// TargetLabel is how the app is wired, in words.
func (a AwsApp) TargetLabel() string {
	switch a.Target {
	case "laravel":
		return "Laravel (.env)"
	case "symfony":
		return "Symfony (.env)"
	case "wp-dotenv":
		return "WordPress, Bedrock (.env)"
	case "wp-config":
		return "WordPress (wp-config.php)"
	case "":
		return "—"
	}
	return a.Target
}

// AwsCheck is one line of the doctor: status ok, fail, warn or info.
type AwsCheck struct {
	Status string `json:"status"`
	Item   string `json:"item"`
	Hint   string `json:"hint"`
}

// AwsDoctor is data of GET /api/apps/{name}/aws/doctor.
type AwsDoctor struct {
	App    string     `json:"app"`
	Target string     `json:"target"`
	OK     bool       `json:"ok"`
	Checks []AwsCheck `json:"checks"`
}
