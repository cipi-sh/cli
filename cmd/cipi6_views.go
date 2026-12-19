package cmd

import (
	"encoding/json"
	"fmt"
	"strconv"
	"strings"

	"github.com/cipi-sh/cli/internal/output"
)

// How some answers of Cipi 6 are shown: the ones a table of fields would not
// say well — a DNS record to publish, a password shown once, a bucket and
// who reaches it. Everything else goes through c6Print.

func c6Map(v interface{}) map[string]interface{} {
	m, _ := v.(map[string]interface{})
	return m
}

func c6Text(v interface{}) string {
	s, _ := c6Scalar(v)
	if s == "—" {
		return ""
	}
	return s
}

func c6Num(v interface{}) int64 {
	switch t := v.(type) {
	case json.Number:
		if n, err := t.Int64(); err == nil {
			return n
		}
		if f, err := t.Float64(); err == nil {
			return int64(f)
		}
	case float64:
		return int64(t)
	case int:
		return int64(t)
	}
	return 0
}

func c6True(v interface{}) bool {
	b, _ := v.(bool)
	return b
}

// c6Bytes says a size as people read it: 1.2 GB.
func c6Bytes(n int64) string {
	const unit = 1000
	if n < unit {
		return fmt.Sprintf("%d B", n)
	}
	div, exp := int64(unit), 0
	for m := n / unit; m >= unit; m /= unit {
		div *= unit
		exp++
	}
	return fmt.Sprintf("%.1f %cB", float64(n)/float64(div), "kMGTPE"[exp])
}

// c6Mark is a check's state as one sign.
func c6Mark(status string) string {
	switch status {
	case "ok":
		return output.Green.Sprint("✓")
	case "fail":
		return output.Red.Sprint("✗")
	case "warn":
		return output.Yellow.Sprint("!")
	}
	return output.Dim.Sprint("·")
}

// c6ViewJSON prints an answer as the JSON it is: rules are edited as JSON.
func c6ViewJSON(data interface{}, _ map[string]interface{}) {
	output.PrintJSON(data)
}

// ── Cipi Mailer ──

// c6Record prints a DNS record to publish, ready to be copied.
func c6Record(rec map[string]interface{}) {
	if rec == nil {
		return
	}
	fmt.Printf("      %s  %s  %s\n", output.Cyan.Sprint(c6Text(rec["name"])+"."), c6Text(rec["type"]), c6Text(rec["value"]))
}

func c6Checks(rows []map[string]interface{}) {
	for _, r := range rows {
		fmt.Printf("  %s %s\n", c6Mark(c6Text(r["status"])), c6Text(r["title"]))
		if d := c6Text(r["detail"]); d != "" {
			fmt.Printf("      %s\n", output.Dim.Sprint(d))
		}
		if fix := c6Text(r["fix"]); fix != "" && c6Text(r["status"]) != "ok" {
			fmt.Printf("      %s\n", fix)
		}
		if c6Text(r["status"]) != "ok" {
			c6Record(c6Map(r["record"]))
		}
	}
}

// c6ViewMailerCheck: can this server deliver, and is each domain's DNS right.
func c6ViewMailerCheck(data interface{}, _ map[string]interface{}) {
	d := c6Map(data)
	output.Header(fmt.Sprintf("Cipi Mailer — %s (%s)", c6Text(d["hostname"]), c6Text(d["ip"])))
	if rows := c6Rows(d["server"]); rows != nil {
		fmt.Println(output.Bold.Sprint("  The server"))
		c6Checks(rows)
	}
	domains := c6Map(d["domains"])
	for _, name := range c6Keys(domains) {
		fmt.Printf("\n  %s\n", output.Bold.Sprint(name))
		c6Checks(c6Rows(domains[name]))
	}
	fmt.Println()
	if c6True(d["ready"]) {
		output.Success("Everything a recipient looks at is in place")
	} else {
		output.Warn("Not ready yet: what is marked above has to be put right first")
		output.Info("What Cipi cannot give is the address's reputation: a new one starts from nothing — grow the volume by steps")
	}
	fmt.Println()
}

// c6Creds prints a user's credentials: the one time its password is shown.
func c6Creds(u map[string]interface{}) {
	if u == nil {
		return
	}
	fmt.Println()
	fmt.Printf("  %-10s %s\n", "Host", c6Text(u["host"]))
	port := c6Text(u["port"])
	if imp := c6Text(u["implicit"]); imp != "" && imp != "off" {
		port += " (STARTTLS) · " + imp + " (TLS from the first byte)"
	} else {
		port += " (STARTTLS)"
	}
	fmt.Printf("  %-10s %s\n", "Port", port)
	fmt.Printf("  %-10s %s\n", "User", output.Cyan.Sprint(c6Text(u["user"])))
	fmt.Printf("  %-10s %s\n", "Password", output.Cyan.Sprint(c6Text(u["password"])))
	fmt.Println()
	output.Warn("The password is shown this once: keep it now. A new one: cipi-cli mailer user password %s", c6Text(u["user"]))
	fmt.Println()
	fmt.Println(output.Dim.Sprint("  For a Laravel app's .env:"))
	fmt.Printf("    MAIL_MAILER=smtp\n    MAIL_HOST=%s\n    MAIL_PORT=%s\n    MAIL_USERNAME=%s\n    MAIL_PASSWORD=%s\n    MAIL_ENCRYPTION=tls\n\n", c6Text(u["host"]), c6Text(u["port"]), c6Text(u["user"]), c6Text(u["password"]))
}

func c6ViewMailerCreds(data interface{}, _ map[string]interface{}) {
	c6Creds(c6Map(data))
}

func c6Records(v interface{}, onlyMissing bool) {
	for _, r := range c6Rows(v) {
		rec := c6Map(r["record"])
		if rec == nil {
			continue
		}
		status := c6Text(r["status"])
		if onlyMissing && status == "ok" {
			continue
		}
		fmt.Printf("  %s %s\n", c6Mark(status), c6Text(r["title"]))
		c6Record(rec)
	}
}

func c6ViewMailerDomainAdded(data interface{}, _ map[string]interface{}) {
	d := c6Map(data)
	output.Success("'%s' can send through this server — once these records are in its DNS:", c6Text(d["domain"]))
	fmt.Println()
	for _, r := range c6Rows(d["records"]) {
		c6Record(c6Map(r["record"]))
	}
	c6Creds(c6Map(d["user"]))
	output.Info("cipi-cli mailer domain show %s   says when the records are there", c6Text(d["domain"]))
	fmt.Println()
}

func c6ViewMailerDomain(data interface{}, _ map[string]interface{}) {
	d := c6Map(data)
	output.Header(c6Text(d["domain"]))
	limit := "no limit"
	if n := c6Num(d["limit"]); n > 0 {
		limit = fmt.Sprintf("%d messages a day", n)
	}
	fmt.Printf("  %-10s %s\n", "Selector", c6Text(d["selector"]))
	fmt.Printf("  %-10s %s\n", "Limit", limit)
	fmt.Printf("  %-10s %s\n\n", "Users", c6Compact(d["users"]))
	c6Records(d["records"], false)
	fmt.Println()
	if c6True(d["ready"]) {
		output.Success("Its DNS is right: mail from it is signed and accepted")
	} else {
		output.Warn("Publish the records marked above, then run this again")
	}
	fmt.Println()
}

func c6ViewMailerRotated(data interface{}, _ map[string]interface{}) {
	d := c6Map(data)
	output.Success("'%s' is signed with a new key (%s). Publish its record now; the old one (%s._domainkey) can go in a few days:", c6Text(d["domain"]), c6Text(d["selector"]), c6Text(d["previous_selector"]))
	fmt.Println()
	for _, r := range c6Rows(d["records"]) {
		if c6Text(r["id"]) == "dkim" {
			c6Record(c6Map(r["record"]))
		}
	}
	fmt.Println()
}

func c6ViewMailerTest(data interface{}, _ map[string]interface{}) {
	d := c6Map(data)
	row := c6Map(d["delivery"])
	switch c6Text(row["status"]) {
	case "sent":
		output.Success("Delivered to %s's server: %s", c6Text(d["to"]), c6Text(row["detail"]))
		output.Info("Open it and look at its headers: dkim=pass, spf=pass, dmarc=pass is what a good setup shows")
	case "deferred", "bounced":
		output.Warn("Not delivered (%s): %s", c6Text(row["status"]), c6Text(row["detail"]))
		output.Info("cipi-cli mailer check")
	default:
		output.Info("Taken, and still on its way: cipi-cli mailer log")
	}
}

func c6ViewMailerLog(data interface{}, _ map[string]interface{}) {
	d := c6Map(data)
	t := c6Map(d["totals"])
	output.Header(fmt.Sprintf("Deliveries of the last %s hours", c6Text(d["hours"])))
	fmt.Printf("  %s sent · %s deferred · %s bounced\n\n", output.Green.Sprint(c6Text(t["sent"])), output.Yellow.Sprint(c6Text(t["deferred"])), output.Red.Sprint(c6Text(t["bounced"])))
	rows := c6Rows(d["deliveries"])
	if rows == nil {
		output.Info("Nothing was sent in this time")
		return
	}
	table := output.NewTable("WHEN", "FROM", "TO", "STATUS", "ANSWER")
	for _, r := range rows {
		detail := c6Text(r["detail"])
		if len([]rune(detail)) > 60 {
			detail = string([]rune(detail)[:59]) + "…"
		}
		status := c6Text(r["status"])
		switch status {
		case "sent":
			status = output.Green.Sprint(status)
		case "bounced":
			status = output.Red.Sprint(status)
		default:
			status = output.Yellow.Sprint(status)
		}
		table.Row(c6Text(r["at"]), c6Text(r["from"]), c6Text(r["to"]), status, detail)
	}
	table.Flush()
	fmt.Println()
}

// ── Cipi Storage ──

func c6Quota(q map[string]interface{}) string {
	var parts []string
	if n := c6Num(q["bytes"]); n > 0 {
		parts = append(parts, c6Bytes(n))
	}
	if n := c6Num(q["objects"]); n > 0 {
		parts = append(parts, strconv.FormatInt(n, 10)+" objects")
	}
	if len(parts) == 0 {
		return "—"
	}
	return strings.Join(parts, ", ")
}

func c6Reach(b map[string]interface{}) string {
	var parts []string
	for _, a := range c6Strings(b["apps"]) {
		parts = append(parts, a)
	}
	for _, k := range c6Rows(b["keys"]) {
		name := c6Text(k["name"])
		if strings.HasPrefix(name, "app-") {
			continue
		}
		parts = append(parts, name+":"+c6Text(k["scope"]))
	}
	if len(parts) == 0 {
		return "—"
	}
	return strings.Join(parts, " ")
}

func c6Strings(v interface{}) []string {
	list, _ := v.([]interface{})
	out := make([]string, 0, len(list))
	for _, item := range list {
		if s, ok := item.(string); ok {
			out = append(out, s)
		}
	}
	return out
}

// c6ViewStorage: the storage and its buckets.
func c6ViewStorage(data interface{}, _ map[string]interface{}) {
	d := c6Map(data)
	if _, has := d["installed"]; has {
		if !c6True(d["installed"]) {
			output.Info("Cipi Storage is not installed: S3 object storage beside the apps — cipi-cli storage install")
			return
		}
		state := output.Green.Sprint("running")
		if !c6True(d["running"]) {
			state = output.Red.Sprint("not answering")
		}
		where := "this server only"
		if e := c6Text(d["endpoint"]); e != "" {
			where = "https://" + e
		}
		output.Header(fmt.Sprintf("Cipi Storage — %s", state))
		fmt.Printf("  %-10s %s %s\n", "Engine", c6Text(d["engine"]), c6Text(d["version"]))
		fmt.Printf("  %-10s %s (region %s)\n", "S3 API", c6Text(d["s3_endpoint"]), c6Text(d["region"]))
		fmt.Printf("  %-10s %s\n\n", "Reached", where)
	}
	rows := c6Rows(d["buckets"])
	if rows == nil {
		output.Info("No bucket yet: cipi-cli storage bucket create media")
		return
	}
	t := output.NewTable("BUCKET", "OBJECTS", "SIZE", "QUOTA", "PUBLIC", "APPS / KEYS")
	for _, b := range rows {
		public := "—"
		if c6True(b["public"]) {
			public = c6Text(b["domain"])
			if public == "" {
				public = "yes"
			}
		}
		t.Row(c6Text(b["name"]), c6Text(b["objects"]), c6Bytes(c6Num(b["bytes"])), c6Quota(c6Map(b["quota"])), public, c6Reach(b))
	}
	t.Flush()
	if tot := c6Map(d["totals"]); tot != nil {
		fmt.Printf("\n  %s objects, %s in %s bucket(s)\n", c6Text(tot["objects"]), c6Bytes(c6Num(tot["bytes"])), c6Text(tot["buckets"]))
	}
	fmt.Println()
}

// c6ViewBucket: a bucket, and who reaches it.
func c6ViewBucket(data interface{}, _ map[string]interface{}) {
	b := c6Map(data)
	output.Header(c6Text(b["name"]))
	fmt.Printf("  %-10s %s object(s), %s\n", "Holds", c6Text(b["objects"]), c6Bytes(c6Num(b["bytes"])))
	fmt.Printf("  %-10s %s\n", "Quota", c6Quota(c6Map(b["quota"])))
	public := "no — only its keys read it"
	if c6True(b["public"]) {
		public = "read by anyone"
		if dom := c6Text(b["domain"]); dom != "" {
			public += ", at https://" + dom
		}
	}
	fmt.Printf("  %-10s %s\n", "Public", public)
	life := c6Map(b["lifecycle"])
	var rules []string
	if n := c6Num(life["expire_days"]); n > 0 {
		what := "objects"
		if p := c6Text(life["expire_prefix"]); p != "" {
			what += " under " + p
		}
		rules = append(rules, fmt.Sprintf("%s deleted after %d days", what, n))
	}
	if n := c6Num(life["abort_days"]); n > 0 {
		rules = append(rules, fmt.Sprintf("unfinished uploads cleaned after %d days", n))
	}
	if len(rules) == 0 {
		rules = []string{"—"}
	}
	fmt.Printf("  %-10s %s\n", "Lifecycle", strings.Join(rules, "; "))
	cors := "—"
	if o := c6Strings(b["cors"]); len(o) > 0 {
		cors = strings.Join(o, " ")
	}
	fmt.Printf("  %-10s %s\n", "CORS", cors)
	fmt.Println()
	if keys := c6Rows(b["keys"]); keys != nil {
		t := output.NewTable("KEY", "NAME", "SCOPE")
		for _, k := range keys {
			name := c6Text(k["name"])
			if strings.HasPrefix(name, "app-") {
				name = strings.TrimPrefix(name, "app-") + " (app)"
			}
			t.Row(c6Text(k["id"]), name, c6Text(k["scope"]))
		}
		t.Flush()
	} else {
		output.Info("No key reaches it yet: cipi-cli storage link %s <app>", c6Text(b["name"]))
	}
	fmt.Println()
}

// c6ViewKeyCreated: a new key, the one time its secret is shown.
func c6ViewKeyCreated(data interface{}, _ map[string]interface{}) {
	k := c6Map(data)
	output.Success("Key '%s' is made — it reaches no bucket until allowed: cipi-cli storage allow <bucket> %s", c6Text(k["name"]), c6Text(k["name"]))
	fmt.Println()
	fmt.Printf("  %-12s %s\n", "Access key", output.Cyan.Sprint(c6Text(k["id"])))
	fmt.Printf("  %-12s %s\n", "Secret", output.Cyan.Sprint(c6Text(k["secret"])))
	fmt.Println()
	output.Warn("The secret is shown this once: keep it now")
	fmt.Println()
}

// ── the Security Scanner, the balancer ──

func c6Severity(s string) string {
	switch s {
	case "critical", "high":
		return output.Red.Sprint(s)
	case "medium":
		return output.Yellow.Sprint(s)
	}
	return s
}

func c6ViewIssues(data interface{}, in map[string]interface{}) {
	d := c6Map(data)
	rows := c6Rows(d["issues"])
	if rows == nil {
		output.Success("No issue in this state")
		return
	}
	fmt.Println()
	t := output.NewTable("CODE", "SEVERITY", "STATUS", "CATEGORY", "WHAT")
	for _, r := range rows {
		title := c6Text(r["title"])
		if len([]rune(title)) > 72 {
			title = string([]rune(title)[:71]) + "…"
		}
		t.Row(c6Text(r["code"]), c6Severity(c6Text(r["severity"])), c6Text(r["status"]), c6Text(r["category"]), title)
	}
	t.Flush()
	fmt.Println()
	if app, _ := in["name"].(string); app != "" {
		output.Info("cipi-cli secscan issue %s <code> ack|fixed|false-positive|reopen --note='…'", app)
	}
	fmt.Println()
}

func c6ViewReport(data interface{}, in map[string]interface{}) {
	d := c6Map(data)
	findings := c6Rows(d["findings"])
	rest := map[string]interface{}{}
	for k, v := range d {
		if k != "findings" {
			rest[k] = v
		}
	}
	fmt.Println()
	c6PrintMap(rest, "  ")
	if findings != nil {
		fmt.Printf("\n  %s\n", output.Bold.Sprint("Findings"))
		t := output.NewTable("CODE", "SEVERITY", "CATEGORY", "WHAT")
		for _, r := range findings {
			title := c6Text(r["title"])
			if len([]rune(title)) > 72 {
				title = string([]rune(title)[:71]) + "…"
			}
			code := c6Text(r["code"])
			if code == "" {
				code = c6Text(r["id"])
			}
			t.Row(code, c6Severity(c6Text(r["severity"])), c6Text(r["category"]), title)
		}
		t.Flush()
	}
	fmt.Println()
	if app, _ := in["name"].(string); app != "" && c6Text(d["id"]) != "" {
		output.Info("As a page: cipi-cli secscan page %s %s --format=html --out=report.html", app, c6Text(d["id"]))
		fmt.Println()
	}
}

func c6ViewBalancer(data interface{}, _ map[string]interface{}) {
	b := c6Map(data)
	output.Header("Balancer " + c6Text(b["name"]))
	if c6Text(b["mode"]) == "http" {
		answers := c6Text(b["url"])
		if al := c6Strings(b["aliases"]); len(al) > 0 {
			answers += "  (+ " + strings.Join(al, ", ") + ")"
		}
		fmt.Printf("  %-13s %s\n", "Answers", answers)
		fmt.Printf("  %-13s %s\n", "Backends over", c6Text(b["scheme"]))
	} else {
		fmt.Printf("  %-13s port %s (TCP)\n", "Listens on", c6Text(b["port"]))
	}
	fmt.Printf("  %-13s %s\n", "Method", c6Text(b["method"]))
	if h := c6Map(b["health"]); h != nil {
		what := c6Text(h["path"])
		if what == "" {
			what = "a connection"
		}
		fmt.Printf("  %-13s %s every %ss\n", "Health", what, c6Text(h["interval"]))
	} else {
		fmt.Printf("  %-13s off\n", "Health")
	}
	if c := c6Map(b["canary"]); c != nil {
		fmt.Printf("  %-13s %s%% to #%s\n", "Canary", c6Text(c["percent"]), c6Text(c["backend"]))
	}
	if c6True(b["maintenance"]) {
		fmt.Printf("  %-13s %s\n", "Maintenance", output.Yellow.Sprint("on — every request gets a 503 page"))
	}
	fmt.Println()
	t := output.NewTable("#", "LABEL", "ADDRESS", "WEIGHT", "STATE", "LAST CHECK")
	for _, r := range c6Rows(b["backends"]) {
		weight := c6Text(r["weight"])
		if c6True(r["backup"]) {
			weight += " backup"
		}
		last := "—"
		if c6Text(r["checked_at"]) != "" {
			last = fmt.Sprintf("%s in %sms", c6Text(r["code"]), c6Text(r["ms"]))
		}
		label := c6Text(r["label"])
		if label == "" {
			label = "—"
		}
		t.Row(c6Text(r["id"]), label, c6Text(r["address"])+":"+c6Text(r["port"]), weight, colorStatus(c6Text(r["state"])), last)
	}
	t.Flush()
	fmt.Println()
}
