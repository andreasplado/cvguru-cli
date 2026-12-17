// cvguru — command-line client for the CVGuru agent (https://cvguru.ee).
//
// The agent itself runs on the server (agent_cron.php). This tool signs in,
// configures it, starts/stops it, runs it on demand and shows what it did.
package main

import (
	"bufio"
	"bytes"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"runtime"
	"sort"
	"strconv"
	"strings"
	"text/tabwriter"
	"time"
)

var version = "1.3.0"

const defaultURL = "https://cvguru.ee"

/* ── config ─────────────────────────────────────────────────────────── */

type config struct {
	URL       string `json:"url,omitempty"`
	Token     string `json:"token,omitempty"`
	Lang      string `json:"lang,omitempty"`
	CVSync    string `json:"cv_sync,omitempty"`
	ExportDir string `json:"export_dir,omitempty"`
}

func configPath() string {
	if p := os.Getenv("CVGURU_CONFIG"); p != "" {
		return p
	}
	d, err := os.UserConfigDir()
	if err != nil {
		d = "."
	}
	return filepath.Join(d, "cvguru", "config.json")
}

func loadConfig() config {
	var c config
	if b, err := os.ReadFile(configPath()); err == nil {
		_ = json.Unmarshal(b, &c)
	}
	if v := os.Getenv("CVGURU_URL"); v != "" {
		c.URL = v
	}
	if v := os.Getenv("CVGURU_TOKEN"); v != "" {
		c.Token = v
	}
	if c.URL == "" {
		c.URL = defaultURL
	}
	c.URL = strings.TrimRight(c.URL, "/")
	if c.Lang == "" {
		c.Lang = "et"
	}
	return c
}

func saveConfig(c config) error {
	p := configPath()
	if err := os.MkdirAll(filepath.Dir(p), 0o700); err != nil {
		return err
	}
	out := c
	if out.URL == defaultURL {
		out.URL = ""
	}
	b, _ := json.MarshalIndent(out, "", "  ")
	return os.WriteFile(p, b, 0o600)
}

/* ── HTTP ───────────────────────────────────────────────────────────── */

type client struct {
	cfg  config
	http *http.Client
	csrf string
}

type resp map[string]any

var errNotLoggedIn = errors.New("not signed in — run: cvguru login")

func (c *client) do(method, path, tok, csrf string, body any) (resp, string, error) {
	var rd io.Reader
	if body != nil {
		b, _ := json.Marshal(body)
		rd = bytes.NewReader(b)
	}
	req, err := http.NewRequest(method, c.cfg.URL+path, rd)
	if err != nil {
		return nil, "", err
	}
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	if tok == "" {
		tok = "x" // asks api.php for a new app session
	}
	req.Header.Set("X-Session-Token", tok)
	if csrf != "" {
		req.Header.Set("X-CSRF-Token", csrf)
	}
	req.Header.Set("Accept", "application/json")
	req.Header.Set("User-Agent", "cvguru-cli/"+version)
	r, err := c.http.Do(req)
	if err != nil {
		return nil, "", fmt.Errorf("could not reach %s: %w", c.cfg.URL, err)
	}
	defer r.Body.Close()
	raw, _ := io.ReadAll(io.LimitReader(r.Body, 8<<20))
	var j resp
	if err := json.Unmarshal(raw, &j); err != nil {
		return nil, "", fmt.Errorf("server answered HTTP %d with no JSON", r.StatusCode)
	}
	return j, r.Header.Get("X-Session-Token"), nil
}

func (c *client) agent(action string, body any, extra string) (resp, error) {
	if c.cfg.Token == "" {
		return nil, errNotLoggedIn
	}
	method := "GET"
	if body != nil {
		method = "POST"
	}
	j, _, err := c.do(method, "/agent_api.php?action="+action+"&lang="+c.cfg.Lang+extra, c.cfg.Token, "", body)
	if err != nil {
		return nil, err
	}
	if ok, _ := j["ok"].(bool); !ok {
		return j, apiErr(str(j["error"]))
	}
	return j, nil
}

func apiErr(code string) error {
	msg := map[string]string{
		"not_logged_in":        "session expired or not signed in — run: cvguru login",
		"consent_required":     "auto-apply/auto-invite needs your consent — add --yes",
		"need_category":        "choose at least one category (--cat) or keywords (--kw)",
		"too_soon":             "the agent ran less than 5 minutes ago — try again later",
		"no_agent":             "the agent is not set up yet — run: cvguru setup",
		"db_connect_failed":    "server: database connection failed (check db_config.php)",
		"agent_tables_missing": "server: agent tables missing (run agent_migration.sql)",
		"db_column_missing":    "server: database column missing (run agent_migration.sql)",
		"bad_request":          "server rejected the request",
		"unknown_action":       "server does not know this action (update agent_api.php)",
	}[code]
	if msg == "" {
		msg = "server error: " + code
	}
	if code == "not_logged_in" {
		return fmt.Errorf("%w (%s)", errNotLoggedIn, msg)
	}
	return errors.New(msg)
}

/* ── helpers ────────────────────────────────────────────────────────── */

func str(v any) string {
	switch x := v.(type) {
	case nil:
		return ""
	case string:
		return x
	case float64:
		return strconv.FormatFloat(x, 'f', -1, 64)
	case bool:
		return strconv.FormatBool(x)
	}
	return fmt.Sprint(v)
}
func num(v any) int    { n, _ := strconv.Atoi(str(v)); return n }
func boolv(v any) bool { b, _ := v.(bool); return b }
func obj(v any) resp   { m, _ := v.(map[string]any); return m }
func list(v any) []any { l, _ := v.([]any); return l }
func strs(v any) []string {
	if l, ok := v.([]string); ok {
		return append([]string(nil), l...)
	}
	var o []string
	for _, x := range list(v) {
		o = append(o, str(x))
	}
	return o
}
func yesno(b bool) string {
	if b {
		return "yes"
	}
	return "no"
}
func orDash(s string) string {
	if strings.TrimSpace(s) == "" {
		return "-"
	}
	return s
}
func splitList(s string) []string {
	var o []string
	for _, p := range strings.Split(s, ",") {
		if p = strings.TrimSpace(p); p != "" {
			o = append(o, p)
		}
	}
	return o
}
func trunc(s string, n int) string {
	r := []rune(s)
	if len(r) <= n {
		return s
	}
	return string(r[:n-1]) + "…"
}

var stdin = bufio.NewReader(os.Stdin)

func prompt(label string) string {
	fmt.Fprint(os.Stderr, label)
	s, _ := stdin.ReadString('\n')
	return strings.TrimSpace(s)
}

func printJSON(v any) {
	b, _ := json.MarshalIndent(v, "", "  ")
	fmt.Println(string(b))
}

func table() *tabwriter.Writer { return tabwriter.NewWriter(os.Stdout, 0, 0, 2, ' ', 0) }

/* common flags for every command */
type common struct {
	json bool
	lang string
}

func newFlags(name string, c *common) *flag.FlagSet {
	fs := flag.NewFlagSet(name, flag.ContinueOnError)
	fs.BoolVar(&c.json, "json", false, "print raw JSON")
	fs.StringVar(&c.lang, "lang", "", "language for names: et, en, ru, fi")
	return fs
}

/* ── commands ───────────────────────────────────────────────────────── */

func cmdLogin(c *client, args []string) error {
	var co common
	fs := newFlags("login", &co)
	email := fs.String("email", "", "sign in here in the console with this email (no browser)")
	usePw := fs.Bool("password", false, "sign in here in the console with email and password (no browser)")
	noBrowser := fs.Bool("no-browser", false, "do not open a browser, just print the sign-in link")
	token := fs.Bool("token", false, "paste a session id (PHPSESSID) instead")
	pwStdin := fs.Bool("password-stdin", false, "read the password from stdin (implies --password)")
	if err := fs.Parse(args); err != nil {
		return err
	}
	if !*token && !*usePw && !*pwStdin && *email == "" && os.Getenv("CVGURU_PASSWORD") == "" {
		return browserLogin(c, !*noBrowser)
	}
	if *token {
		t := prompt("Session id (PHPSESSID): ")
		if !regexp.MustCompile(`^[A-Za-z0-9,\-]{22,128}$`).MatchString(t) {
			return errors.New("that does not look like a session id")
		}
		c.cfg.Token = t
		return finishLogin(c)
	}
	if *email == "" {
		*email = prompt("Email: ")
	}
	var pw string
	switch {
	case *pwStdin:
		pw, _ = stdin.ReadString('\n')
		pw = strings.TrimRight(pw, "\r\n")
	case os.Getenv("CVGURU_PASSWORD") != "":
		pw = os.Getenv("CVGURU_PASSWORD")
	default:
		pw = readPassword("Password: ")
	}
	j, tok, err := c.do("POST", "/api.php?action=login", "", "", map[string]string{"email": *email, "password": pw})
	if err != nil {
		return err
	}
	if boolv(j["success"]) {
		c.cfg.Token = firstNonEmpty(str(j["session_token"]), tok)
		return finishLogin(c)
	}
	switch str(j["error"]) {
	case "totp_required":
		for tries := 0; tries < 3; tries++ {
			code := prompt("2FA code: ")
			cs, _, err := c.do("GET", "/api.php?action=get_csrf_token", tok, "", nil)
			if err != nil {
				return err
			}
			csrf := str(cs["csrf_token"])
			v, t2, err := c.do("POST", "/api.php?action=login_verify_totp", tok, csrf, map[string]string{"code": code, "csrf_token": csrf})
			if err != nil {
				return err
			}
			if boolv(v["success"]) {
				c.cfg.Token = firstNonEmpty(str(v["session_token"]), t2, tok)
				return finishLogin(c)
			}
			if e := str(v["error"]); e == "totp_expired" || e == "totp_locked" {
				return errors.New("2FA code expired — sign in again")
			}
			fmt.Fprintln(os.Stderr, "Wrong code.")
		}
		return errors.New("too many wrong codes")
	case "email_not_confirmed", "not_confirmed":
		return errors.New("confirm your email first (check your inbox)")
	case "banned", "account_banned":
		return errors.New("this account is blocked")
	}
	if m := str(j["message"]); m != "" {
		return errors.New(m)
	}
	return errors.New("wrong email or password")
}

func firstNonEmpty(s ...string) string {
	for _, x := range s {
		if x != "" && x != "x" {
			return x
		}
	}
	return ""
}

func finishLogin(c *client) error {
	if c.cfg.Token == "" {
		return errors.New("server did not return a session (is api.php the app-mode version?)")
	}
	j, err := c.agent("agent_get", nil, "")
	if err != nil {
		return err
	}
	if err := saveConfig(c.cfg); err != nil {
		return err
	}
	role := str(j["mode"])
	fmt.Printf("Signed in as %s (%s).\n", str(j["name"]), map[string]string{"seeker": "job seeker", "employer": "employer"}[role])
	if obj(j["settings"]) == nil {
		fmt.Println("The agent is not set up yet. Next: cvguru setup")
	}
	return nil
}

func cmdLogout(c *client, args []string) error {
	if c.cfg.Token != "" {
		if cs, _, err := c.do("GET", "/api.php?action=get_csrf_token", c.cfg.Token, "", nil); err == nil {
			csrf := str(cs["csrf_token"])
			c.do("POST", "/api.php?action=logout", c.cfg.Token, csrf, map[string]string{"csrf_token": csrf})
		}
	}
	c.cfg.Token = ""
	if err := saveConfig(c.cfg); err != nil {
		return err
	}
	fmt.Println("Signed out.")
	return nil
}

func cmdStatus(c *client, args []string) error {
	var co common
	fs := newFlags("status", &co)
	if err := fs.Parse(args); err != nil {
		return err
	}
	c.applyLang(co)
	j, err := c.agent("agent_get", nil, "")
	if err != nil {
		return err
	}
	if co.json {
		printJSON(j)
		return nil
	}
	mode := str(j["mode"])
	s := obj(j["settings"])
	st := obj(j["stats"])
	w := table()
	fmt.Fprintf(w, "Account\t%s (%s)\n", str(j["name"]), mode)
	if s == nil {
		fmt.Fprintf(w, "Agent\tnot set up — run: cvguru setup\n")
		w.Flush()
		return nil
	}
	state := "STOPPED"
	if boolv(s["active"]) {
		state = "RUNNING (on the server, also when you are offline)"
	}
	fmt.Fprintf(w, "Agent\t%s\n", state)
	fmt.Fprintf(w, "Last run\t%s\n", orDash(str(s["last_run_at"])))
	if mode == "employer" {
		fmt.Fprintf(w, "Jobs\t%s\n", orDash(joinInts(s["job_ids"], "all open jobs")))
		fmt.Fprintf(w, "Auto shortlist\t%s\n", yesno(boolv(s["auto_shortlist"])))
		fmt.Fprintf(w, "Auto invite\t%s\n", yesno(boolv(s["auto_invite"])))
	} else {
		fmt.Fprintf(w, "Categories\t%s\n", orDash(strings.Join(strs(s["categories"]), ", ")))
		fmt.Fprintf(w, "Keywords\t%s\n", orDash(str(s["keywords"])))
		fmt.Fprintf(w, "Locations\t%s\n", orDash(strings.Join(strs(s["locations"]), ", ")))
		sal := "-"
		if s["salary_min"] != nil {
			sal = str(s["salary_min"]) + " EUR/month"
		}
		fmt.Fprintf(w, "Min salary\t%s\n", sal)
		fmt.Fprintf(w, "Remote\t%s\n", yesno(boolv(s["remote"])))
		fmt.Fprintf(w, "Auto apply\t%s\n", yesno(boolv(s["auto_apply"])))
		fmt.Fprintf(w, "CV\t%s\n", orDash(str(s["cv_doc_id"])))
	}
	fmt.Fprintf(w, "Min match score\t%s%%\n", str(s["min_score"]))
	fmt.Fprintf(w, "Daily limit\t%s\n", str(s["daily_limit"]))
	var parts []string
	keys := make([]string, 0, len(st))
	for k := range st {
		if !strings.HasSuffix(k, "_today") && k != "unseen" {
			keys = append(keys, k)
		}
	}
	sort.Strings(keys)
	for _, k := range keys {
		parts = append(parts, fmt.Sprintf("%s %d (today %d)", k, num(st[k]), num(st[k+"_today"])))
	}
	fmt.Fprintf(w, "Activity\t%s\n", orDash(strings.Join(parts, ", ")))
	fmt.Fprintf(w, "New since last look\t%d\n", num(st["unseen"]))
	helper := "not running (cvguru helper --install)"
	if helperRunning() {
		helper = "running"
	}
	fmt.Fprintf(w, "Background helper\t%s\n", helper)
	if c.cfg.CVSync != "" {
		fmt.Fprintf(w, "CV sync\t%s\n", c.cfg.CVSync)
	}
	w.Flush()
	return nil
}

func joinInts(v any, empty string) string {
	l := strs(v)
	if len(l) == 0 {
		return empty
	}
	return strings.Join(l, ", ")
}

func (c *client) applyLang(co common) {
	if co.lang != "" {
		c.cfg.Lang = co.lang
	}
}

func cmdCategories(c *client, args []string) error {
	var co common
	fs := newFlags("categories", &co)
	if err := fs.Parse(args); err != nil {
		return err
	}
	c.applyLang(co)
	j, err := c.agent("agent_get", nil, "")
	if err != nil {
		return err
	}
	if co.json {
		printJSON(j["categories"])
		return nil
	}
	mine := map[string]bool{}
	if s := obj(j["settings"]); s != nil {
		for _, x := range strs(s["categories"]) {
			mine[x] = true
		}
	}
	w := table()
	fmt.Fprintln(w, "SLUG\tNAME\tOPEN JOBS\t")
	for _, x := range list(j["categories"]) {
		m := obj(x)
		mark := ""
		if mine[str(m["slug"])] {
			mark = "*"
		}
		fmt.Fprintf(w, "%s\t%s\t%d\t%s\n", str(m["slug"]), str(m["name"]), num(m["jobs"]), mark)
	}
	w.Flush()
	fmt.Println("\n* = the agent watches this category.  Use slugs with: cvguru set --cat slug1,slug2")
	return nil
}

func cmdLocations(c *client, args []string) error {
	var co common
	fs := newFlags("locations", &co)
	if err := fs.Parse(args); err != nil {
		return err
	}
	j, err := c.agent("agent_get", nil, "")
	if err != nil {
		return err
	}
	if co.json {
		printJSON(j["locations"])
		return nil
	}
	for _, l := range strs(j["locations"]) {
		fmt.Println(l)
	}
	return nil
}

func cmdCVs(c *client, args []string) error {
	var co common
	fs := newFlags("cvs", &co)
	if err := fs.Parse(args); err != nil {
		return err
	}
	j, err := c.agent("agent_get", nil, "")
	if err != nil {
		return err
	}
	if str(j["mode"]) == "employer" {
		return cmdJobsOut(j, co)
	}
	if co.json {
		printJSON(j["cvs"])
		return nil
	}
	if len(list(j["cvs"])) == 0 {
		fmt.Println("No CV uploaded. Upload one on cvguru.ee (Profile → Documents) — the agent needs it to apply.")
		return nil
	}
	w := table()
	fmt.Fprintln(w, "ID\tFILE\tUPLOADED")
	for _, x := range list(j["cvs"]) {
		m := obj(x)
		fmt.Fprintf(w, "%s\t%s\t%s\n", str(m["id"]), str(m["file_name"]), str(m["created_at"]))
	}
	w.Flush()
	return nil
}

func cmdJobs(c *client, args []string) error {
	var co common
	fs := newFlags("jobs", &co)
	if err := fs.Parse(args); err != nil {
		return err
	}
	j, err := c.agent("agent_get", nil, "")
	if err != nil {
		return err
	}
	if str(j["mode"]) != "employer" {
		return errors.New("only employer accounts have job ads (for CVs use: cvguru cvs)")
	}
	return cmdJobsOut(j, co)
}

func cmdJobsOut(j resp, co common) error {
	if co.json {
		printJSON(j["jobs"])
		return nil
	}
	w := table()
	fmt.Fprintln(w, "ID\tTITLE\tCATEGORY\tLOCATION\tAPPLICANTS")
	for _, x := range list(j["jobs"]) {
		m := obj(x)
		fmt.Fprintf(w, "%s\t%s\t%s\t%s\t%d\n", str(m["id"]), trunc(str(m["title"]), 40), str(m["category"]), str(m["location"]), num(m["applicants"]))
	}
	w.Flush()
	return nil
}

/* set / setup: build the agent_save body from current settings (or profile prefill) plus flags */
func cmdSet(c *client, args []string, interactive bool) error {
	var co common
	name := "set"
	if interactive {
		name = "setup"
	}
	fs := newFlags(name, &co)
	cat := fs.String("cat", "", "categories (slugs, comma separated; +slug adds, -slug removes)")
	kw := fs.String("kw", "\x00", "keywords, e.g. \"java developer, backend\"")
	loc := fs.String("loc", "\x00", "locations, comma separated (\"\" = anywhere)")
	sal := fs.Int("salary", -1, "minimum monthly salary in EUR (0 = any)")
	remote := fs.String("remote", "", "include remote jobs: yes/no")
	auto := fs.String("auto", "", "seeker: auto-apply / employer: auto-invite — yes/no")
	short := fs.String("shortlist", "", "employer: auto-shortlist applicants — yes/no")
	cv := fs.Int("cv", -1, "seeker: CV id to apply with (see: cvguru cvs)")
	jobs := fs.String("jobs", "\x00", "employer: job ids to work on (\"\" = all open jobs)")
	score := fs.Int("score", -1, "minimum match score 40–95")
	daily := fs.Int("daily", -1, "max applications/invites per day")
	yes := fs.Bool("yes", false, "consent: let the agent apply/invite in your name")
	if err := fs.Parse(args); err != nil {
		return err
	}
	c.applyLang(co)
	j, err := c.agent("agent_get", nil, "")
	if err != nil {
		return err
	}
	mode := str(j["mode"])
	s := obj(j["settings"])
	b := map[string]any{}
	if s != nil {
		for _, k := range []string{"categories", "keywords", "locations", "salary_min", "remote", "auto_apply", "cv_doc_id", "job_ids", "auto_shortlist", "auto_invite", "min_score", "daily_limit"} {
			b[k] = s[k]
		}
		if boolv(s["consent"]) {
			b["consent"] = true
		}
	} else {
		p := obj(j["prefill"])
		cats := strs(p["categories"])
		if len(cats) == 0 {
			cats = strs(j["history_categories"])
		}
		b["categories"], b["keywords"], b["locations"], b["salary_min"], b["remote"] = cats, p["keywords"], strs(p["locations"]), p["salary_min"], p["remote"]
		b["auto_shortlist"], b["min_score"], b["daily_limit"] = true, 70, 3
		if cvs := list(j["cvs"]); len(cvs) > 0 {
			b["cv_doc_id"] = obj(cvs[0])["id"]
		}
	}

	if interactive {
		if err := setupWizard(j, mode, b); err != nil {
			return err
		}
	}

	/* flags win */
	if *cat != "" {
		cur := strs(b["categories"])
		if strings.HasPrefix(*cat, "+") || strings.HasPrefix(*cat, "-") {
			for _, t := range splitList(*cat) {
				slug := strings.TrimLeft(t, "+-")
				cur = removeStr(cur, slug)
				if !strings.HasPrefix(t, "-") {
					cur = append(cur, slug)
				}
			}
			b["categories"] = cur
		} else {
			b["categories"] = splitList(*cat)
		}
		valid := map[string]bool{}
		for _, x := range list(j["categories"]) {
			valid[str(obj(x)["slug"])] = true
		}
		for _, x := range strs(b["categories"]) {
			if !valid[x] {
				return fmt.Errorf("unknown category %q — see: cvguru categories", x)
			}
		}
	}
	if *kw != "\x00" {
		b["keywords"] = *kw
	}
	if *loc != "\x00" {
		b["locations"] = splitList(*loc)
	}
	if *sal >= 0 {
		b["salary_min"] = *sal
	}
	if *remote != "" {
		b["remote"] = isYes(*remote)
	}
	if *auto != "" {
		if mode == "employer" {
			b["auto_invite"] = isYes(*auto)
		} else {
			b["auto_apply"] = isYes(*auto)
		}
	}
	if *short != "" {
		b["auto_shortlist"] = isYes(*short)
	}
	if *cv >= 0 {
		b["cv_doc_id"] = *cv
	}
	if *jobs != "\x00" {
		var ids []int
		for _, x := range splitList(*jobs) {
			n, err := strconv.Atoi(x)
			if err != nil {
				return fmt.Errorf("bad job id %q", x)
			}
			ids = append(ids, n)
		}
		b["job_ids"] = ids
	}
	if *score >= 0 {
		b["min_score"] = *score
	}
	if *daily >= 0 {
		b["daily_limit"] = *daily
	}
	if *yes {
		b["consent"] = true
	}
	acting := boolv(b["auto_apply"]) || boolv(b["auto_invite"])
	if acting && !boolv(b["consent"]) {
		what := "apply to jobs"
		if mode == "employer" {
			what = "invite candidates"
		}
		if isYes(prompt("The agent will " + what + " in your name, also while you are offline. Allow? [y/N] ")) {
			b["consent"] = true
		} else {
			return errors.New("not saved — consent is needed for automatic actions (or use --auto no)")
		}
	}
	b["lang"] = c.cfg.Lang
	r, err := c.agent("agent_save", b, "")
	if err != nil {
		return err
	}
	if co.json {
		printJSON(r)
		return nil
	}
	fmt.Println("Saved. The agent is running on the server (checks every few minutes, also when you are offline).")
	return cmdStatus(c, nil)
}

func removeStr(l []string, s string) []string {
	o := l[:0:0]
	for _, x := range l {
		if x != s {
			o = append(o, x)
		}
	}
	return o
}

func isYes(s string) bool {
	switch strings.ToLower(strings.TrimSpace(s)) {
	case "y", "yes", "jah", "j", "1", "true", "on", "da", "kyllä", "k":
		return true
	}
	return false
}

/* interactive setup — every question shows the current value, Enter keeps it */
func setupWizard(j resp, mode string, b map[string]any) error {
	ask := func(q, cur string) string {
		v := prompt(fmt.Sprintf("%s [%s]: ", q, orDash(cur)))
		if v == "" {
			return cur
		}
		if v == "-" {
			return ""
		}
		return v
	}
	fmt.Println("Press Enter to keep the value in [brackets], type - to clear it.")
	fmt.Println()
	if mode == "employer" {
		fmt.Println("Your open job ads:")
		cmdJobsOut(j, common{})
		fmt.Println()
		b["job_ids"] = intsOf(ask("Job ids to work on (empty = all)", joinInts(b["job_ids"], "")))
		b["auto_shortlist"] = isYes(ask("Shortlist good applicants automatically? (yes/no)", yesno(boolv(b["auto_shortlist"]))))
		b["auto_invite"] = isYes(ask("Invite matching candidates automatically? (yes/no)", yesno(boolv(b["auto_invite"]))))
	} else {
		w := table()
		fmt.Fprintln(w, "  #\tCATEGORY\tOPEN JOBS")
		cats := list(j["categories"])
		for i, x := range cats {
			m := obj(x)
			fmt.Fprintf(w, "  %d\t%s (%s)\t%d\n", i+1, str(m["name"]), str(m["slug"]), num(m["jobs"]))
		}
		w.Flush()
		fmt.Println()
		v := ask("Categories (numbers or slugs, comma separated)", strings.Join(strs(b["categories"]), ","))
		var sel []string
		for _, t := range splitList(v) {
			if n, err := strconv.Atoi(t); err == nil && n >= 1 && n <= len(cats) {
				sel = append(sel, str(obj(cats[n-1])["slug"]))
			} else {
				sel = append(sel, t)
			}
		}
		b["categories"] = sel
		b["keywords"] = ask("Keywords (job titles, skills)", str(b["keywords"]))
		b["locations"] = splitList(ask("Locations (empty = anywhere)", strings.Join(strs(b["locations"]), ", ")))
		if s := ask("Minimum salary EUR/month (0 = any)", str(b["salary_min"])); s != "" {
			b["salary_min"], _ = strconv.Atoi(s)
		} else {
			b["salary_min"] = 0
		}
		b["remote"] = isYes(ask("Include remote jobs? (yes/no)", yesno(boolv(b["remote"]))))
		if cvs := list(j["cvs"]); len(cvs) > 0 {
			fmt.Println("Your CVs:")
			for _, x := range cvs {
				m := obj(x)
				fmt.Printf("  %s  %s\n", str(m["id"]), str(m["file_name"]))
			}
			if v := ask("CV id to apply with", str(b["cv_doc_id"])); v != "" {
				b["cv_doc_id"], _ = strconv.Atoi(v)
			}
		} else {
			fmt.Println("(No CV uploaded — the agent can only suggest jobs until you upload one on cvguru.ee.)")
		}
		b["auto_apply"] = isYes(ask("Apply automatically to good matches? (yes/no)", yesno(boolv(b["auto_apply"]))))
	}
	if v := ask("Minimum match score 40–95", str(b["min_score"])); v != "" {
		b["min_score"], _ = strconv.Atoi(v)
	}
	if v := ask("Max per day", str(b["daily_limit"])); v != "" {
		b["daily_limit"], _ = strconv.Atoi(v)
	}
	return nil
}

func intsOf(s string) []int {
	var o []int
	for _, x := range splitList(s) {
		if n, err := strconv.Atoi(x); err == nil {
			o = append(o, n)
		}
	}
	return o
}

func cmdToggle(c *client, on bool) error {
	if _, err := c.agent("agent_toggle", map[string]any{"active": on}, ""); err != nil {
		return err
	}
	if on {
		fmt.Println("Agent started. It keeps working on the server when you are offline.")
	} else {
		fmt.Println("Agent paused. Settings are kept — resume with: cvguru start")
	}
	return nil
}

func cmdReset(c *client, args []string) error {
	fs := flag.NewFlagSet("reset", flag.ContinueOnError)
	yes := fs.Bool("yes", false, "do not ask")
	if err := fs.Parse(args); err != nil {
		return err
	}
	if !*yes && !isYes(prompt("Delete the agent and all its settings? [y/N] ")) {
		return errors.New("cancelled")
	}
	if _, err := c.agent("agent_stop", map[string]any{}, ""); err != nil {
		return err
	}
	fmt.Println("Agent deleted.")
	return nil
}

func cmdRun(c *client, args []string) error {
	var co common
	fs := newFlags("run", &co)
	if err := fs.Parse(args); err != nil {
		return err
	}
	fmt.Fprintln(os.Stderr, "Running the agent now…")
	j, err := c.agent("agent_run_now", map[string]any{}, "")
	if err != nil {
		return err
	}
	if co.json {
		printJSON(j)
		return nil
	}
	s := obj(j["summary"])
	if _, ok := s["shortlisted"]; ok {
		fmt.Printf("Reviewed %d applicants, shortlisted %d, invited %d candidates.\n", num(s["reviewed"]), num(s["shortlisted"]), num(s["invited"]))
	} else {
		fmt.Printf("Found %d matching jobs, applied to %d.\n", num(s["matched"]), num(s["applied"]))
		if e := str(s["error"]); e != "" {
			fmt.Println("Note:", map[string]string{"no_cv": "no CV — upload one on cvguru.ee so the agent can apply"}[e]+orIf(e))
		}
	}
	fmt.Println("Details: cvguru log")
	return nil
}

func orIf(e string) string {
	if e == "no_cv" {
		return ""
	}
	return e
}

var actionLabel = map[string]string{
	"applied": "APPLIED", "matched": "MATCH", "shortlisted": "SHORTLIST", "invited": "INVITED", "error": "ERROR", "skipped": "SKIPPED",
}

func printItems(items []any, mode string) {
	w := table()
	if mode == "employer" {
		fmt.Fprintln(w, "WHEN\tACTION\tSCORE\tCANDIDATE\tJOB\tSTATUS")
	} else {
		fmt.Fprintln(w, "WHEN\tACTION\tSCORE\tJOB\tCOMPANY\tLOCATION\tSALARY\tSTATUS")
	}
	for _, x := range items {
		m := obj(x)
		when := str(m["created_at"])
		if len(when) >= 16 {
			when = when[5:16]
		}
		a := actionLabel[str(m["action"])]
		if a == "" {
			a = strings.ToUpper(str(m["action"]))
		}
		if !boolv(m["seen"]) {
			a += " •"
		}
		score := "-"
		if m["score"] != nil {
			score = str(m["score"]) + "%"
		}
		if mode == "employer" {
			fmt.Fprintf(w, "%s\t%s\t%s\t%s\t%s\t%s\n", when, a, score, trunc(orDash(str(m["candidate"])), 28), trunc(orDash(str(m["job_title"])), 32), orDash(str(m["application_status"])))
		} else {
			sal := str(m["monthly_salary"])
			if sal != "" && sal != "0" {
				sal += " €"
			}
			fmt.Fprintf(w, "%s\t%s\t%s\t%s\t%s\t%s\t%s\t%s\n", when, a, score, trunc(orDash(str(m["job_title"])), 34), trunc(orDash(str(m["company"])), 22), trunc(orDash(str(m["location"])), 16), orDash(sal), orDash(str(m["application_status"])))
		}
	}
	w.Flush()
}

func cmdLog(c *client, args []string) error {
	var co common
	fs := newFlags("log", &co)
	limit := fs.Int("n", 20, "how many entries (max 50)")
	unseen := fs.Bool("new", false, "only entries you have not seen")
	keep := fs.Bool("keep", false, "do not mark entries as seen")
	why := fs.Bool("why", false, "show the reason and link for each entry")
	if err := fs.Parse(args); err != nil {
		return err
	}
	c.applyLang(co)
	extra := "&limit=" + strconv.Itoa(*limit)
	if *unseen {
		extra += "&unseen=1"
	}
	if !*keep {
		extra += "&mark=1"
	}
	j, err := c.agent("agent_log", nil, extra)
	if err != nil {
		return err
	}
	if co.json {
		printJSON(j)
		return nil
	}
	items := list(j["items"])
	if len(items) == 0 {
		fmt.Println("Nothing yet.")
		return nil
	}
	mode := guessMode(items)
	if *why {
		for _, x := range items {
			m := obj(x)
			fmt.Printf("%s  %s  %s  %s\n", str(m["created_at"]), actionLabel[str(m["action"])], orDash(str(m["job_title"])), orDash(str(m["company"])))
			if r := explain(str(m["reason"])); r != "" {
				fmt.Printf("    %s\n", r)
			}
			if u := str(m["job_url"]); u != "" {
				fmt.Printf("    %s\n", u)
			}
		}
		return nil
	}
	printItems(items, mode)
	fmt.Println("\n• = new.  More detail: cvguru log --why")
	return nil
}

var whyNot = map[string]string{
	"needs_answers": "not applied: the ad asks extra questions — answer them on cvguru.ee",
	"low_salary":    "not applied: salary below your minimum",
	"below_auto":    "not applied: score below your auto-apply minimum",
	"daily_limit":   "not applied: daily limit reached",
	"manual":        "suggested only: auto-apply is off",
	"no_cv":         "no CV on your account — upload one on cvguru.ee",
}
var whyMatch = map[string]string{
	"keyword": "keywords", "category": "category", "location": "location", "salary": "salary", "experience": "experience",
	"remote": "remote", "ai": "AI review", "profile": "profile match", "discoverable": "open to offers",
}

/* reason codes from agent_lib.php: "low_salary:keyword,category" or "ai+profile" */
func explain(r string) string {
	if r == "" {
		return ""
	}
	var out []string
	if i := strings.Index(r, ":"); i >= 0 || whyNot[r] != "" {
		head := r
		if i >= 0 {
			head, r = r[:i], r[i+1:]
		} else {
			r = ""
		}
		out = append(out, orStr(whyNot[head], head))
	}
	var m []string
	for _, p := range strings.FieldsFunc(r, func(c rune) bool { return c == ',' || c == '+' }) {
		m = append(m, orStr(whyMatch[p], p))
	}
	if len(m) > 0 {
		out = append(out, "matches: "+strings.Join(m, ", "))
	}
	return strings.Join(out, "; ")
}

func orStr(a, b string) string {
	if a != "" {
		return a
	}
	return b
}

func guessMode(items []any) string {
	for _, x := range items {
		switch str(obj(x)["action"]) {
		case "shortlisted", "invited":
			return "employer"
		case "applied":
			return "seeker"
		}
		if str(obj(x)["candidate"]) != "" {
			return "employer"
		}
	}
	return "seeker"
}

/* watch: poll for new agent actions; optional desktop notification or hook command */
func cmdWatch(c *client, args []string) error {
	var co common
	fs := newFlags("watch", &co)
	every := fs.Duration("every", 2*time.Minute, "poll interval")
	notify := fs.Bool("notify", false, "desktop notification for new entries")
	hook := fs.String("exec", "", "run this command for each new entry (entry JSON on stdin)")
	once := fs.Bool("once", false, "check once and exit (for cron / Task Scheduler)")
	if err := fs.Parse(args); err != nil {
		return err
	}
	if *every < 30*time.Second {
		*every = 30 * time.Second
	}
	c.applyLang(co)
	if !*once {
		fmt.Fprintf(os.Stderr, "Watching for new agent actions every %s. Ctrl+C to stop.\n", *every)
	}
	for {
		j, err := c.agent("agent_log", nil, "&unseen=1&mark=1&limit=50")
		if err != nil {
			if errors.Is(err, errNotLoggedIn) || *once {
				return err
			}
			fmt.Fprintln(os.Stderr, time.Now().Format("15:04"), "error:", err)
		} else if items := list(j["items"]); len(items) > 0 {
			if co.json {
				for _, x := range items {
					b, _ := json.Marshal(x)
					fmt.Println(string(b))
				}
			} else {
				printItems(items, guessMode(items))
			}
			for _, x := range items {
				if *hook != "" {
					runHook(*hook, x)
				}
			}
			if *notify {
				m := obj(items[0])
				title := fmt.Sprintf("CVGuru agent: %d new", len(items))
				desktopNotify(title, actionLabel[str(m["action"])]+" "+str(m["job_title"]))
			}
		}
		if *once {
			return nil
		}
		select {
		case <-stopWatch:
			return nil
		case <-time.After(*every):
		}
	}
}

func runHook(cmdline string, item any) {
	var cmd *exec.Cmd
	if runtime.GOOS == "windows" {
		cmd = exec.Command("cmd", "/C", cmdline)
	} else {
		cmd = exec.Command("sh", "-c", cmdline)
	}
	b, _ := json.Marshal(item)
	cmd.Stdin = bytes.NewReader(b)
	cmd.Stdout, cmd.Stderr = os.Stderr, os.Stderr
	if err := cmd.Run(); err != nil {
		fmt.Fprintln(os.Stderr, "hook failed:", err)
	}
}

func desktopNotify(title, body string) {
	q := func(s string) string { return strings.NewReplacer(`'`, `''`, "\n", " ").Replace(s) }
	switch runtime.GOOS {
	case "windows":
		ps := `[Windows.UI.Notifications.ToastNotificationManager,Windows.UI.Notifications,ContentType=WindowsRuntime]>$null;` +
			`$t=[Windows.UI.Notifications.ToastNotificationManager]::GetTemplateContent([Windows.UI.Notifications.ToastTemplateType]::ToastText02);` +
			`$x=$t.GetElementsByTagName('text');$x.Item(0).AppendChild($t.CreateTextNode('` + q(title) + `'))>$null;$x.Item(1).AppendChild($t.CreateTextNode('` + q(body) + `'))>$null;` +
			`[Windows.UI.Notifications.ToastNotificationManager]::CreateToastNotifier('{1AC14E77-02E7-4E5D-B744-2EB1AE5198B7}\WindowsPowerShell\v1.0\powershell.exe').Show([Windows.UI.Notifications.ToastNotification]::new($t))`
		pc := exec.Command("powershell", "-NoProfile", "-NonInteractive", "-WindowStyle", "Hidden", "-Command", ps)
		hideWindow(pc)
		pc.Run()
	case "darwin":
		exec.Command("osascript", "-e", fmt.Sprintf("display notification %q with title %q", body, title)).Run()
	default:
		exec.Command("notify-send", title, body).Run()
	}
	fmt.Fprint(os.Stderr, "\a")
}

func cmdConfig(c *client, args []string) error {
	if len(args) == 0 {
		fmt.Printf("file   %s\nurl    %s\nlang   %s\nsigned in  %s\n", configPath(), c.cfg.URL, c.cfg.Lang, yesno(c.cfg.Token != ""))
		return nil
	}
	if len(args) != 2 {
		return errors.New("usage: cvguru config [url|lang] <value>")
	}
	switch args[0] {
	case "url":
		c.cfg.URL = strings.TrimRight(args[1], "/")
	case "lang":
		if !map[string]bool{"et": true, "en": true, "ru": true, "fi": true}[args[1]] {
			return errors.New("lang must be et, en, ru or fi")
		}
		c.cfg.Lang = args[1]
	default:
		return errors.New("unknown setting " + args[0])
	}
	return saveConfig(c.cfg)
}

/* ── main ───────────────────────────────────────────────────────────── */

const usage = `cvguru — control your CVGuru job agent from the command line

The agent runs on the cvguru.ee server, so it keeps searching, applying
(job seekers) or shortlisting and inviting (employers) when you are offline.

Usage:  cvguru <command> [flags]

Run without a command (or: cvguru menu) for a simple numbered menu.

Account
  login                      opens your browser to sign in (password, Google, 2FA),
                             then the console says when you are logged in
  login --no-browser         prints the sign-in link (e.g. over SSH)
  login --password           sign in here in the console instead
  logout                                           sign out on the server and here
  config [url|lang <value>]                        show or change settings

Agent
  status                     what the agent does now, its settings and counts
  setup                      step-by-step setup (Enter keeps the current value)
  set [flags]                change settings in one line, e.g.
                               cvguru set --cat it,+sales --kw "java, backend" --loc Tallinn,Tartu
                               cvguru set --salary 2500 --remote yes --auto yes --yes
                               cvguru set --jobs 12,15 --shortlist yes --score 75   (employer)
  start | stop               resume / pause the agent (settings are kept)
  run                        run the agent right now
  reset                      delete the agent and its settings

Only in this app (a browser tab cannot do these)
  cv sync <file.pdf|.docx>   keep a CV file on this computer in sync: every time you save it,
                             the new version is uploaded and the agent applies with it
  cv upload <file>           upload a CV from this computer and let the agent use it
  helper --install           background helper that starts when you log in: desktop
                             notifications for agent results, new messages and application
                             status changes (offer, interview, viewed …), CV sync, auto export
  helper --status | --uninstall | --once
  export [--dir D] [--auto]  applications + agent results to Excel (.csv) and application
                             deadlines to your calendar (.ics), optionally kept up to date

Results
  log [-n 20] [--new] [--why] [--keep]   what the agent did (marks entries as seen)
  watch [--every 2m] [--notify] [--exec CMD] [--once]
                             print new actions as they happen; --once for cron/Task Scheduler

Lists
  categories                 category slugs with open job counts
  locations                  most common job locations
  cvs                        your CVs (job seekers) / your open jobs (employers)
  jobs                       your open job ads (employers)

Every command takes --json (machine-readable output) and --lang et|en|ru|fi.
Environment: CVGURU_TOKEN, CVGURU_URL, CVGURU_PASSWORD, CVGURU_CONFIG.
Exit codes: 0 ok, 1 error, 2 usage, 3 not signed in.
`

func main() {
	if v := os.Getenv("CVGURU_HELPER_WAIT"); v != "" { /* tests */
		if d, err := time.ParseDuration(v); err == nil {
			helperWait = d
		}
	}
	c := &client{cfg: loadConfig(), http: &http.Client{Timeout: 120 * time.Second}}
	if len(os.Args) < 2 {
		/* double-clicked or run without a command: friendly menu */
		runMenu(c)
		return
	}
	cmd, args := os.Args[1], os.Args[2:]
	var err error
	switch cmd {
	case "login":
		err = cmdLogin(c, args)
	case "logout":
		err = cmdLogout(c, args)
	case "status", "st":
		err = cmdStatus(c, args)
	case "setup":
		err = cmdSet(c, args, true)
	case "set":
		err = cmdSet(c, args, false)
	case "start", "on":
		err = cmdToggle(c, true)
	case "stop", "off", "pause":
		err = cmdToggle(c, false)
	case "reset":
		err = cmdReset(c, args)
	case "run":
		err = cmdRun(c, args)
	case "log":
		err = cmdLog(c, args)
	case "watch":
		err = cmdWatch(c, args)
	case "categories", "cats":
		err = cmdCategories(c, args)
	case "locations", "locs":
		err = cmdLocations(c, args)
	case "cvs":
		err = cmdCVs(c, args)
	case "cv":
		err = cmdCV(c, args)
	case "export":
		err = cmdExport(c, args)
	case "helper", "daemon":
		err = cmdHelper(c, args)
	case "jobs":
		err = cmdJobs(c, args)
	case "config":
		err = cmdConfig(c, args)
	case "version", "--version", "-v":
		fmt.Println("cvguru", version)
	case "menu":
		runMenu(c)
	case "help", "--help", "-h":
		fmt.Print(usage)
	default:
		fmt.Fprintf(os.Stderr, "unknown command %q\n\n%s", cmd, usage)
		os.Exit(2)
	}
	if err != nil {
		if errors.Is(err, flag.ErrHelp) {
			os.Exit(2)
		}
		fmt.Fprintln(os.Stderr, "cvguru:", err)
		if errors.Is(err, errNotLoggedIn) {
			os.Exit(3)
		}
		os.Exit(1)
	}
}
