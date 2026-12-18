package cmd

import (
	"reflect"
	"sort"
	"strings"
	"testing"
)

// Cipi 5.35.0 / cipi/api 1.63: the PHP settings of the server and of each
// app, and the cookies of its own that keep a request out of an app's page
// cache.

func TestPhpIniPairsAreSettingsAndWords(t *testing.T) {
	settings, order, err := phpIniPairs([]string{"upload_max_filesize=64M", " max_input_vars = 5000 ", "opcache.enable=On", "date.timezone=Europe/Rome", "memory_limit=-1"})
	if err != nil {
		t.Fatalf("pairs: %v", err)
	}
	want := map[string]string{"upload_max_filesize": "64M", "max_input_vars": "5000", "opcache.enable": "On", "date.timezone": "Europe/Rome", "memory_limit": "-1"}
	if !reflect.DeepEqual(settings, want) {
		t.Errorf("settings: %v", settings)
	}
	if !reflect.DeepEqual(order, []string{"upload_max_filesize", "max_input_vars", "opcache.enable", "date.timezone", "memory_limit"}) {
		t.Errorf("order: %v", order)
	}
	for _, tc := range []struct{ in, says string }{
		{"memory_limit", "is not <key>=<value>"},
		{"=512M", "is not <key>=<value>"},
		{"memory_limit=", "to take a value back: unset memory_limit"},
		{"Memory_Limit=1G", "is not the name of a PHP setting"},
		{"memory limit=1G", "is not the name of a PHP setting"},
		{"--app=x", "is not the name of a PHP setting"},
		{"a..b=1", "is not the name of a PHP setting"},
		{strings.Repeat("a", 65) + "=1", "is not the name of a PHP setting"},
		{"memory_limit=1 G", "one word"},
		{"memory_limit=512M;id", "one word"},
		{"memory_limit=$(id)", "one word"},
		{"memory_limit='1G'", "one word"},
		{"memory_limit=" + strings.Repeat("1", 65), "one word"},
	} {
		if _, _, err := phpIniPairs([]string{tc.in}); err == nil || !strings.Contains(err.Error(), tc.says) {
			t.Errorf("%q: %v", tc.in, err)
		}
	}
	if _, _, err := phpIniPairs([]string{"memory_limit=1G", "memory_limit=2G"}); err == nil || !strings.Contains(err.Error(), "given twice") {
		t.Errorf("a key twice: %v", err)
	}
	if _, _, err := phpIniPairs(nil); err == nil {
		t.Error("no pair was accepted")
	}
}

func TestPhpIniNamesAreSettingNames(t *testing.T) {
	got, err := phpIniNames([]string{"memory_limit,opcache.enable", "upload_max_filesize memory_limit"})
	if err != nil || !reflect.DeepEqual(got, []string{"memory_limit", "opcache.enable", "upload_max_filesize"}) {
		t.Errorf("names: %v %v", got, err)
	}
	for _, bad := range []string{"x;y", "a=b", "A", "../x", "$(id)", strings.Repeat("a", 65)} {
		if _, err := phpIniNames([]string{bad}); err == nil {
			t.Errorf("%q was accepted", bad)
		}
	}
	if _, err := phpIniNames([]string{" , "}); err == nil {
		t.Error("no name was accepted")
	}
}

func TestPhpIniPathsAndAbilities(t *testing.T) {
	if phpIniPath("") != "/api/php/ini" || phpIniPath("shop") != "/api/apps/shop/ini" {
		t.Errorf("paths: %s %s", phpIniPath(""), phpIniPath("shop"))
	}
	for _, tc := range []struct {
		app   string
		write bool
		want  string
	}{{"", false, "php-view"}, {"", true, "php-manage"}, {"shop", false, "apps-view"}, {"shop", true, "apps-edit"}} {
		if got := phpIniAbility(tc.app, tc.write); got != tc.want {
			t.Errorf("ability(%q, %v) = %s, want %s", tc.app, tc.write, got, tc.want)
		}
	}
	for source, want := range map[string]string{"app": "this app", "limit": "the app's limits", "server": "the server", "cipi": "Cipi (the server's RAM)", "default": "PHP default", "unset": "—"} {
		if got := phpIniSourceLabel(source); got != want {
			t.Errorf("source %s: %s", source, got)
		}
	}
}

func TestPhpIniHasNoReset(t *testing.T) {
	var server, app []string
	for _, c := range phpIniCmd.Commands() {
		server = append(server, c.Name())
	}
	for _, c := range appsIniCmd.Commands() {
		app = append(app, c.Name())
	}
	sort.Strings(server)
	sort.Strings(app)
	if !reflect.DeepEqual(server, []string{"keys", "list", "set", "unset"}) {
		t.Errorf("php ini: %v (reset is the server's shell only)", server)
	}
	if !reflect.DeepEqual(app, []string{"list", "set", "unset"}) {
		t.Errorf("apps ini: %v (reset is the server's shell only)", app)
	}
	underPhp, underApps := false, false
	for _, c := range phpCmd.Commands() {
		underPhp = underPhp || c == phpIniCmd
	}
	for _, c := range appsCmd.Commands() {
		underApps = underApps || c == appsIniCmd
	}
	if !underPhp || !underApps {
		t.Errorf("php ini under php: %v, apps ini under apps: %v", underPhp, underApps)
	}
	if !strings.Contains(phpIniCmd.Long, "sudo cipi ini reset") {
		t.Error("the help does not say where everything is reset at once")
	}
}

func TestCacheCookieNames(t *testing.T) {
	got, err := cacheCookieNames([]string{"wmc_current_currency,pll_*", "A-b_1 wmc_current_currency"})
	if err != nil || !reflect.DeepEqual(got, []string{"wmc_current_currency", "pll_*", "A-b_1"}) {
		t.Errorf("names: %v %v", got, err)
	}
	if _, err := cacheCookieNames([]string{"*"}); err == nil || !strings.Contains(err.Error(), "every cookie") {
		t.Errorf("* alone: %v", err)
	}
	for _, bad := range []string{"a;b", "na.me", "x=1", "$(id)", "*a", "a*b", "a'b", strings.Repeat("x", 65)} {
		if _, err := cacheCookieNames([]string{bad}); err == nil || !strings.Contains(err.Error(), "is not the name of a cookie") {
			t.Errorf("%q: %v", bad, err)
		}
	}
	many := make([]string, 21)
	for i := range many {
		many[i] = "c" + strings.Repeat("x", i)
	}
	if _, err := cacheCookieNames(many); err == nil || !strings.Contains(err.Error(), "20 at most") {
		t.Errorf("21 cookies: %v", err)
	}
	if got, err := cacheCookieNames(nil); err != nil || got == nil || len(got) != 0 {
		t.Errorf("none: %v %v (an empty list, not nil: it is sent as [])", got, err)
	}
	found := false
	for _, c := range cacheCmd.Commands() {
		found = found || c == cacheCookiesCmd
	}
	if !found {
		t.Error("cache cookies is not under cache")
	}
}
