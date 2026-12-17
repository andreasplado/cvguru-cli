package main

/* Things a browser tab cannot do:
   - cv sync:  watch a CV file on this computer and upload every saved version automatically
   - daemon:   one background helper that starts at login and shows desktop notifications for
               agent results, new chat messages and application status changes
   - export:   write applications to an Excel-friendly CSV and deadlines/interviews to an .ics calendar */

import (
	"bytes"
	"crypto/sha256"
	"encoding/csv"
	"encoding/hex"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"mime/multipart"
	"net"
	"net/http"
	"net/textproto"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"sort"
	"strconv"
	"strings"
	"time"
)

/* ── api.php helper (GET needs nothing, POST needs the session's CSRF token) ── */

func (c *client) csrfToken() (string, error) {
	if c.csrf != "" {
		return c.csrf, nil
	}
	j, _, err := c.do("GET", "/api.php?action=get_csrf_token", c.cfg.Token, "", nil)
	if err != nil {
		return "", err
	}
	c.csrf = str(j["csrf_token"])
	if c.csrf == "" {
		return "", errors.New("server gave no CSRF token")
	}
	return c.csrf, nil
}

func (c *client) apiGet(action, extra string) (resp, error) {
	if c.cfg.Token == "" {
		return nil, errNotLoggedIn
	}
	j, _, err := c.do("GET", "/api.php?action="+action+extra, c.cfg.Token, "", nil)
	if err != nil {
		return nil, err
	}
	if e := str(j["error"]); e == "not_logged_in" || e == "Auth required" {
		return j, errNotLoggedIn
	}
	return j, nil
}

func (c *client) apiPost(action string, body map[string]any) (resp, error) {
	if c.cfg.Token == "" {
		return nil, errNotLoggedIn
	}
	tok, err := c.csrfToken()
	if err != nil {
		return nil, err
	}
	if body == nil {
		body = map[string]any{}
	}
	body["csrf_token"] = tok
	j, _, err := c.do("POST", "/api.php?action="+action, c.cfg.Token, tok, body)
	if err != nil {
		return nil, err
	}
	if str(j["error"]) == "not_logged_in" {
		return j, errNotLoggedIn
	}
	return j, nil
}

/* multipart upload to upload_document (pdf, doc, docx, max 5 MB) */
func (c *client) uploadCV(path, name string) error {
	if c.cfg.Token == "" {
		return errNotLoggedIn
	}
	data, err := os.ReadFile(path)
	if err != nil {
		return err
	}
	if len(data) > 5<<20 {
		return fmt.Errorf("%s is %s — the site accepts CVs up to 5 MB", filepath.Base(path), humanSize(int64(len(data))))
	}
	mimeType := map[string]string{".pdf": "application/pdf", ".doc": "application/msword",
		".docx": "application/vnd.openxmlformats-officedocument.wordprocessingml.document"}[strings.ToLower(filepath.Ext(path))]
	if mimeType == "" {
		return errors.New("only PDF, DOC and DOCX can be uploaded as a CV")
	}
	tok, err := c.csrfToken()
	if err != nil {
		return err
	}
	var buf bytes.Buffer
	w := multipart.NewWriter(&buf)
	w.WriteField("doc_type", "cv")
	w.WriteField("doc_name", name)
	w.WriteField("csrf_token", tok)
	h := make(textproto.MIMEHeader)
	h.Set("Content-Disposition", fmt.Sprintf(`form-data; name="file"; filename=%q`, filepath.Base(path)))
	h.Set("Content-Type", mimeType)
	part, _ := w.CreatePart(h)
	part.Write(data)
	w.Close()

	req, _ := http.NewRequest("POST", c.cfg.URL+"/api.php?action=upload_document", &buf)
	req.Header.Set("Content-Type", w.FormDataContentType())
	req.Header.Set("X-Session-Token", c.cfg.Token)
	req.Header.Set("X-CSRF-Token", tok)
	req.Header.Set("User-Agent", "cvguru-cli/"+version)
	r, err := c.http.Do(req)
	if err != nil {
		return fmt.Errorf("upload failed: %w", err)
	}
	defer r.Body.Close()
	raw, _ := io.ReadAll(io.LimitReader(r.Body, 1<<20))
	var j resp
	json.Unmarshal(raw, &j)
	if boolv(j["success"]) {
		if t := str(j["csrf_token"]); t != "" {
			c.csrf = t
		}
		return nil
	}
	switch e := str(j["error"]); e {
	case "file_too_large":
		return errors.New("the file is too large (max 5 MB)")
	case "invalid_csrf_token":
		c.csrf = ""
		return errors.New("session check failed — try again")
	case "not_logged_in":
		return errNotLoggedIn
	case "":
		return fmt.Errorf("upload failed (HTTP %d)", r.StatusCode)
	default:
		return errors.New("upload failed: " + e)
	}
}

func humanSize(b int64) string {
	switch {
	case b >= 1<<20:
		return fmt.Sprintf("%.1f MB", float64(b)/(1<<20))
	case b >= 1<<10:
		return fmt.Sprintf("%d KB", b/(1<<10))
	}
	return fmt.Sprintf("%d B", b)
}

func fileHash(path string) (string, error) {
	f, err := os.Open(path)
	if err != nil {
		return "", err
	}
	defer f.Close()
	h := sha256.New()
	if _, err := io.Copy(h, f); err != nil {
		return "", err
	}
	return hex.EncodeToString(h.Sum(nil)), nil
}

/* ── local state for the helper (what was already notified) ── */

type helperState struct {
	CVHash      string            `json:"cv_hash,omitempty"`
	CVPath      string            `json:"cv_path,omitempty"`
	CVVersion   int               `json:"cv_version,omitempty"`
	Unread      int               `json:"unread"`
	AppStatus   map[string]string `json:"app_status,omitempty"`
	LastAppScan time.Time         `json:"last_app_scan"`
	LastExport  time.Time         `json:"last_export"`
}

func statePath() string { return filepath.Join(filepath.Dir(configPath()), "helper-state.json") }

func loadState() helperState {
	var s helperState
	if b, err := os.ReadFile(statePath()); err == nil {
		json.Unmarshal(b, &s)
	}
	if s.AppStatus == nil {
		s.AppStatus = map[string]string{}
	}
	return s
}

func saveState(s helperState) {
	os.MkdirAll(filepath.Dir(statePath()), 0o700)
	b, _ := json.MarshalIndent(s, "", "  ")
	os.WriteFile(statePath(), b, 0o600)
}

/* ── cvguru cv ... ── */

func cmdCV(c *client, args []string) error {
	if len(args) == 0 {
		args = []string{"list"}
	}
	switch args[0] {
	case "list", "ls":
		return cmdCVs(c, args[1:])
	case "upload":
		fs := flag.NewFlagSet("cv upload", flag.ContinueOnError)
		name := fs.String("name", "", "name shown on CVGuru (default: file name)")
		use := fs.Bool("use", true, "make the agent apply with this CV")
		if err := fs.Parse(args[1:]); err != nil {
			return err
		}
		if fs.NArg() != 1 {
			return errors.New("usage: cvguru cv upload <file.pdf|.docx> [--name \"My CV\"]")
		}
		return uploadAndUse(c, fs.Arg(0), *name, *use, true)
	case "sync":
		fs := flag.NewFlagSet("cv sync", flag.ContinueOnError)
		every := fs.Duration("every", 20*time.Second, "how often to check the file")
		stop := fs.Bool("off", false, "stop syncing (forget the file)")
		if err := fs.Parse(args[1:]); err != nil {
			return err
		}
		if *stop {
			c.cfg.CVSync = ""
			saveConfig(c.cfg)
			fmt.Println("CV sync is off.")
			return nil
		}
		if fs.NArg() != 1 {
			return errors.New("usage: cvguru cv sync <file.pdf|.docx>   (or: cvguru cv sync --off)")
		}
		abs, err := filepath.Abs(fs.Arg(0))
		if err != nil {
			return err
		}
		if _, err := os.Stat(abs); err != nil {
			return err
		}
		c.cfg.CVSync = abs
		if err := saveConfig(c.cfg); err != nil {
			return err
		}
		fmt.Printf("Syncing %s\n", abs)
		fmt.Println("Every time you save this file, the new version goes to CVGuru and the agent applies with it.")
		if helperRunning() {
			fmt.Println("The background helper is running, so this keeps working after you close this window.")
			return nil
		}
		fmt.Printf("Watching (every %s). Ctrl+C to stop — or run  cvguru helper --install  to keep it working in the background.\n", *every)
		for {
			st := loadState()
			if msg, err := syncCV(c, &st); err != nil {
				fmt.Fprintln(os.Stderr, time.Now().Format("15:04"), "error:", err)
			} else if msg != "" {
				fmt.Println(time.Now().Format("15:04"), msg)
			}
			saveState(st)
			time.Sleep(*every)
		}
	}
	return errors.New("usage: cvguru cv [list | upload <file> | sync <file> | sync --off]")
}

func uploadAndUse(c *client, path, name string, use, verbose bool) error {
	abs, _ := filepath.Abs(path)
	st := loadState()
	h, _ := fileHash(abs)
	if st.CVPath != abs {
		st.CVVersion = 0
	}
	if name == "" {
		name = strings.TrimSuffix(filepath.Base(path), filepath.Ext(path))
		name += fmt.Sprintf(" · v%d · %s", st.CVVersion+1, time.Now().Format("02.01.2006 15:04"))
	}
	if err := c.uploadCV(path, name); err != nil {
		return err
	}
	/* remember what was uploaded, so CV sync does not upload the same file again */
	st.CVPath, st.CVHash = abs, h
	st.CVVersion++
	saveState(st)
	if verbose {
		fmt.Printf("Uploaded %s as \"%s\".\n", filepath.Base(path), name)
	}
	if !use {
		return nil
	}
	j, err := c.agent("agent_get", nil, "")
	if err != nil || str(j["mode"]) != "seeker" || obj(j["settings"]) == nil {
		return nil
	}
	cvs := list(j["cvs"])
	if len(cvs) == 0 {
		return nil
	}
	newest := obj(cvs[0])["id"]
	s := obj(j["settings"])
	if str(s["cv_doc_id"]) == str(newest) {
		return nil
	}
	b := map[string]any{"lang": c.cfg.Lang}
	for _, k := range []string{"categories", "keywords", "locations", "salary_min", "remote", "auto_apply", "job_ids", "auto_shortlist", "auto_invite", "min_score", "daily_limit"} {
		b[k] = s[k]
	}
	b["cv_doc_id"] = newest
	if boolv(s["consent"]) {
		b["consent"] = true
	}
	if _, err := c.agent("agent_save", b, ""); err == nil && verbose {
		fmt.Println("The agent now applies with this CV.")
	}
	return nil
}

/* one sync step: upload if the file changed since the last upload */
func syncCV(c *client, st *helperState) (string, error) {
	path := c.cfg.CVSync
	if path == "" {
		return "", nil
	}
	info, err := os.Stat(path)
	if err != nil {
		return "", fmt.Errorf("CV file not found: %s", path)
	}
	if time.Since(info.ModTime()) < 5*time.Second {
		return "", nil // still being saved
	}
	h, err := fileHash(path)
	if err != nil {
		return "", err
	}
	if st.CVPath == path && st.CVHash == h {
		return "", nil
	}
	first := st.CVPath != path
	if err := uploadAndUse(c, path, "", true, false); err != nil {
		return "", err
	}
	*st = loadState() // uploadAndUse saved the new hash and version
	if first {
		return "CV uploaded: " + filepath.Base(path), nil
	}
	return "New CV version uploaded: " + filepath.Base(path), nil
}

/* ── export ── */

func cmdExport(c *client, args []string) error {
	fs := flag.NewFlagSet("export", flag.ContinueOnError)
	dir := fs.String("dir", "", "folder for the files (default: Documents/CVGuru)")
	auto := fs.Bool("auto", false, "let the background helper refresh these files every hour")
	if err := fs.Parse(args); err != nil {
		return err
	}
	if *dir == "" {
		*dir = c.cfg.ExportDir
	}
	if *dir == "" {
		*dir = defaultExportDir()
	}
	abs, _ := filepath.Abs(*dir)
	files, err := exportFiles(c, abs)
	if err != nil {
		return err
	}
	for _, f := range files {
		fmt.Println("Wrote", f)
	}
	if *auto {
		c.cfg.ExportDir = abs
		saveConfig(c.cfg)
		fmt.Println("The background helper keeps these files up to date (every hour).")
	}
	fmt.Println("Open the .csv in Excel, import the .ics into Outlook / Google Calendar / Apple Calendar.")
	return nil
}

func defaultExportDir() string {
	home, _ := os.UserHomeDir()
	docs := filepath.Join(home, "Documents")
	if _, err := os.Stat(docs); err != nil {
		docs = home
	}
	return filepath.Join(docs, "CVGuru")
}

func exportFiles(c *client, dir string) ([]string, error) {
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return nil, err
	}
	ag, err := c.agent("agent_get", nil, "")
	if err != nil {
		return nil, err
	}
	var out []string
	jobURL := func(id string) string { return c.cfg.URL + "/?jobId=" + id }

	/* agent log → csv (both roles) */
	lg, err := c.agent("agent_log", nil, "&limit=50")
	if err == nil {
		p := filepath.Join(dir, "agent-results.csv")
		rows := [][]string{{"Time", "Action", "Score", "Job", "Company", "Location", "Salary", "Candidate", "Status", "Reason", "Link"}}
		for _, x := range list(lg["items"]) {
			m := obj(x)
			rows = append(rows, []string{str(m["created_at"]), actionLabel[str(m["action"])], str(m["score"]), str(m["job_title"]), str(m["company"]),
				str(m["location"]), str(m["monthly_salary"]), str(m["candidate"]), str(m["application_status"]), explain(str(m["reason"])), str(m["job_url"])})
		}
		if err := writeCSV(p, rows); err != nil {
			return out, err
		}
		out = append(out, p)
	}

	if str(ag["mode"]) == "employer" {
		return out, nil
	}

	/* applications → csv + calendar */
	ap, err := c.apiGet("get_my_applications", "")
	if err != nil {
		return out, err
	}
	apps := list(ap["applications"])
	p := filepath.Join(dir, "applications.csv")
	rows := [][]string{{"Applied", "Status", "Job", "Company", "Location", "Salary", "Deadline", "Viewed", "Responded", "Link"}}
	for _, x := range apps {
		m := obj(x)
		rows = append(rows, []string{str(m["applied_at"]), str(m["status"]), str(m["job_title"]), str(m["company_name"]), str(m["location"]),
			str(m["salary_min"]), str(m["application_deadline"]), str(m["viewed_at"]), str(m["responded_at"]), jobURL(str(m["job_id"]))})
	}
	if err := writeCSV(p, rows); err != nil {
		return out, err
	}
	out = append(out, p)

	/* calendar: deadlines of jobs the agent suggested but did not apply to, plus your applications */
	var ev []icsEvent
	seen := map[string]bool{}
	for _, x := range apps {
		m := obj(x)
		id := str(m["job_id"])
		seen[id] = true
		if d := str(m["application_deadline"]); d != "" {
			ev = append(ev, icsEvent{uid: "app-" + str(m["application_id"]), date: d, title: "Deadline: " + str(m["job_title"]) + " (" + str(m["company_name"]) + ")",
				desc: "Status: " + str(m["status"]), url: jobURL(id)})
		}
	}
	if lg != nil {
		n := 0
		for _, x := range list(lg["items"]) {
			m := obj(x)
			id := str(m["job_id"])
			if str(m["action"]) != "matched" || id == "" || id == "0" || seen[id] || n >= 25 {
				continue
			}
			seen[id] = true
			n++
			j, err := c.apiGet("get_job", "&id="+id)
			if err != nil {
				continue
			}
			job := obj(j["job"])
			if job == nil {
				job = j
			}
			if d := str(job["application_deadline"]); d != "" {
				ev = append(ev, icsEvent{uid: "match-" + id, date: d, title: "Apply by: " + str(m["job_title"]) + " (" + str(m["company"]) + ")",
					desc: "Suggested by your CVGuru agent. " + explain(str(m["reason"])), url: jobURL(id)})
			}
		}
	}
	p = filepath.Join(dir, "cvguru-deadlines.ics")
	if err := writeICS(p, ev); err != nil {
		return out, err
	}
	out = append(out, p)
	return out, nil
}

/* Excel (Estonian locale) opens UTF-8 CSV with a BOM and ; as separator correctly */
func writeCSV(path string, rows [][]string) error {
	var buf bytes.Buffer
	buf.WriteString("\ufeff")
	w := csv.NewWriter(&buf)
	w.Comma = ';'
	w.UseCRLF = true
	w.WriteAll(rows)
	return writeAtomic(path, buf.Bytes())
}

type icsEvent struct{ uid, date, title, desc, url string }

func icsEscape(s string) string {
	return strings.NewReplacer(`\`, `\\`, ";", `\;`, ",", `\,`, "\n", `\n`).Replace(s)
}

func writeICS(path string, ev []icsEvent) error {
	sort.Slice(ev, func(i, j int) bool { return ev[i].date < ev[j].date })
	var b strings.Builder
	b.WriteString("BEGIN:VCALENDAR\r\nVERSION:2.0\r\nPRODID:-//CVGuru//Agent//EN\r\nCALSCALE:GREGORIAN\r\nX-WR-CALNAME:CVGuru\r\n")
	stamp := time.Now().UTC().Format("20060102T150405Z")
	for _, e := range ev {
		d, err := time.Parse("2006-01-02", strings.Fields(e.date)[0])
		if err != nil {
			continue
		}
		b.WriteString("BEGIN:VEVENT\r\n")
		b.WriteString("UID:" + e.uid + "@cvguru.ee\r\nDTSTAMP:" + stamp + "\r\n")
		b.WriteString("DTSTART;VALUE=DATE:" + d.Format("20060102") + "\r\nDTEND;VALUE=DATE:" + d.AddDate(0, 0, 1).Format("20060102") + "\r\n")
		b.WriteString("SUMMARY:" + icsEscape(e.title) + "\r\n")
		b.WriteString("DESCRIPTION:" + icsEscape(e.desc+"\n"+e.url) + "\r\nURL:" + e.url + "\r\n")
		b.WriteString("BEGIN:VALARM\r\nTRIGGER:-P1D\r\nACTION:DISPLAY\r\nDESCRIPTION:" + icsEscape(e.title) + "\r\nEND:VALARM\r\n")
		b.WriteString("END:VEVENT\r\n")
	}
	b.WriteString("END:VCALENDAR\r\n")
	return writeAtomic(path, []byte(b.String()))
}

func writeAtomic(path string, data []byte) error {
	tmp := path + ".tmp"
	if err := os.WriteFile(tmp, data, 0o644); err != nil {
		return err
	}
	return os.Rename(tmp, path)
}

/* ── background helper ── */

const helperAddr = "127.0.0.1:47830" // also the single-instance lock

var helperWait = 30 * time.Second // re-check for a sign-in while signed out

func helperRunning() bool {
	conn, err := net.DialTimeout("tcp", helperAddr, 300*time.Millisecond)
	if err != nil {
		return false
	}
	conn.Close()
	return true
}

func helperLog(format string, a ...any) {
	line := time.Now().Format("2006-01-02 15:04:05 ") + fmt.Sprintf(format, a...) + "\n"
	p := filepath.Join(filepath.Dir(configPath()), "helper.log")
	if fi, err := os.Stat(p); err == nil && fi.Size() > 1<<20 {
		os.Rename(p, p+".old")
	}
	if f, err := os.OpenFile(p, os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0o600); err == nil {
		f.WriteString(line)
		f.Close()
	}
	if !isGUI() {
		fmt.Print(line)
	}
}

var statusText = map[string]string{
	"applied": "sent", "viewed": "viewed by the employer", "responded": "answered", "rejected": "not selected", "offered": "you got an offer!",
	"shortlisted": "shortlisted", "interview": "interview",
}

/* one round of all checks; returns how many notifications were shown */
func helperRound(c *client, st *helperState, full bool) (int, error) {
	shown := 0
	notify := func(title, body, url string) {
		shown++
		helperLog("notify: %s — %s", title, body)
		desktopNotifyURL(title, body, url)
	}

	/* 1. agent results */
	j, err := c.agent("agent_log", nil, "&unseen=1&mark=1&limit=50")
	if err != nil {
		return shown, err
	}
	if items := list(j["items"]); len(items) > 0 {
		m := obj(items[0])
		title := "CVGuru agent: 1 new result"
		if len(items) > 1 {
			title = fmt.Sprintf("CVGuru agent: %d new results", len(items))
		}
		body := actionLabel[str(m["action"])] + " — " + orDash(str(m["job_title"]))
		if s := str(m["company"]); s != "" {
			body += ", " + s
		}
		notify(title, body, str(m["job_url"]))
	}

	/* 2. unread chat messages */
	if mj, err := c.apiGet("check_new_messages", ""); err == nil {
		n := num(mj["unread_messages"])
		if n > st.Unread {
			notify("CVGuru: new message", fmt.Sprintf("You have %d unread message(s).", n), c.cfg.URL+"/")
		}
		st.Unread = n
	}

	/* 3. application status changes (not every round: each request is logged as a page visit) */
	if full || time.Since(st.LastAppScan) > 15*time.Minute {
		st.LastAppScan = time.Now()
		if aj, err := c.apiGet("get_my_applications", ""); err == nil && boolv(aj["success"]) {
			first := len(st.AppStatus) == 0
			for _, x := range list(aj["applications"]) {
				m := obj(x)
				id, s := str(m["application_id"]), str(m["status"])
				if old, ok := st.AppStatus[id]; ok && old != s && !first {
					t := statusText[s]
					if t == "" {
						t = s
					}
					notify("Application: "+str(m["job_title"]), str(m["company_name"])+" — "+t, c.cfg.URL+"/?jobId="+str(m["job_id"]))
				}
				st.AppStatus[id] = s
			}
		}
	}

	/* 4. CV file */
	if msg, err := syncCV(c, st); err != nil {
		helperLog("cv sync: %v", err)
	} else if msg != "" {
		notify("CVGuru", msg, "")
	}

	/* 5. exported files */
	if c.cfg.ExportDir != "" && (full || time.Since(st.LastExport) > time.Hour) {
		st.LastExport = time.Now()
		if _, err := exportFiles(c, c.cfg.ExportDir); err != nil {
			helperLog("export: %v", err)
		}
	}
	return shown, nil
}

func cmdHelper(c *client, args []string) error {
	fs := flag.NewFlagSet("helper", flag.ContinueOnError)
	every := fs.Duration("every", 2*time.Minute, "how often to check")
	once := fs.Bool("once", false, "run all checks once and exit")
	install := fs.Bool("install", false, "start the helper now and every time you log in")
	uninstall := fs.Bool("uninstall", false, "stop the helper and remove it from login")
	status := fs.Bool("status", false, "show whether the helper is running")
	if err := fs.Parse(args); err != nil {
		return err
	}
	switch {
	case *install:
		return helperInstall(c)
	case *uninstall:
		return helperUninstall()
	case *status:
		printHelperStatus(c)
		return nil
	}
	st := loadState()
	if *once {
		if c.cfg.Token == "" {
			return errNotLoggedIn
		}
		n, err := helperRound(c, &st, true)
		saveState(st)
		if err == nil && !isGUI() {
			fmt.Printf("Checked. %d notification(s).\n", n)
		}
		return err
	}
	ln, err := net.Listen("tcp", helperAddr)
	if err != nil {
		if !isGUI() {
			fmt.Println("The background helper is already running.")
		}
		return nil
	}
	defer ln.Close()
	go func() { // answers "is it running?" checks
		for {
			conn, err := ln.Accept()
			if err != nil {
				return
			}
			conn.Close()
		}
	}()
	if *every < 30*time.Second {
		*every = 30 * time.Second
	}
	helperLog("helper started (every %s)", *every)
	fails := 0
	warnedSignedOut := false
	for {
		if c.cfg.Token == "" { /* not signed in yet: wait quietly until the console or menu signs in */
			time.Sleep(helperWait)
			c.cfg = loadConfig()
			continue
		}
		_, err := helperRound(c, &st, false)
		saveState(st)
		if err != nil {
			fails++
			helperLog("error: %v", err)
			if errors.Is(err, errNotLoggedIn) {
				if !warnedSignedOut {
					desktopNotifyURL("CVGuru Agent", "You are signed out. Open CVGuru Agent and sign in again.", "")
					warnedSignedOut = true
				}
				oldTok := c.cfg.Token
				for { /* wait for a new sign-in from the console or menu */
					time.Sleep(helperWait)
					if nc := loadConfig(); nc.Token != "" && nc.Token != oldTok {
						break
					}
				}
				c.csrf = ""
				c.cfg = loadConfig()
				continue
			}
		} else {
			fails = 0
			warnedSignedOut = false
		}
		wait := *every
		if fails > 3 {
			wait = 10 * time.Minute // offline: back off
		}
		time.Sleep(wait)
		c.cfg = loadConfig() // pick up sign-in / sync changes made from the console
	}
}

func printHelperStatus(c *client) {
	if helperRunning() {
		fmt.Println("Background helper: RUNNING")
	} else {
		fmt.Println("Background helper: not running   (start: cvguru helper --install)")
	}
	if c.cfg.CVSync != "" {
		fmt.Println("CV sync:          ", c.cfg.CVSync)
	} else {
		fmt.Println("CV sync:           off   (cvguru cv sync <file>)")
	}
	if c.cfg.ExportDir != "" {
		fmt.Println("Auto export:      ", c.cfg.ExportDir)
	} else {
		fmt.Println("Auto export:       off   (cvguru export --auto)")
	}
	fmt.Println("Log:              ", filepath.Join(filepath.Dir(configPath()), "helper.log"))
}

/* the helper runs without a console window: cvguruw.exe on Windows (next to cvguru.exe) */
func helperExe() (string, error) {
	exe, err := os.Executable()
	if err != nil {
		return "", err
	}
	if runtime.GOOS == "windows" {
		w := filepath.Join(filepath.Dir(exe), "cvguruw.exe")
		if _, err := os.Stat(w); err == nil {
			return w, nil
		}
	}
	return exe, nil
}

func helperInstall(c *client) error {
	exe, err := helperExe()
	if err != nil {
		return err
	}
	switch runtime.GOOS {
	case "windows":
		tr := fmt.Sprintf(`"%s" helper`, exe)
		if out, err := exec.Command("schtasks", "/create", "/f", "/sc", "onlogon", "/tn", "CVGuru Agent helper", "/tr", tr, "/rl", "limited").CombinedOutput(); err != nil {
			return fmt.Errorf("could not add to login: %s", strings.TrimSpace(string(out)))
		}
		exec.Command("schtasks", "/delete", "/f", "/tn", "CVGuru Agent").Run() // the older 15-minute check is no longer needed
	case "darwin":
		home, _ := os.UserHomeDir()
		p := filepath.Join(home, "Library", "LaunchAgents", "ee.cvguru.agent.plist")
		os.MkdirAll(filepath.Dir(p), 0o755)
		plist := `<?xml version="1.0" encoding="UTF-8"?>
<!DOCTYPE plist PUBLIC "-//Apple//DTD PLIST 1.0//EN" "http://www.apple.com/DTDs/PropertyList-1.0.dtd">
<plist version="1.0"><dict>
<key>Label</key><string>ee.cvguru.agent</string>
<key>ProgramArguments</key><array><string>` + exe + `</string><string>helper</string></array>
<key>RunAtLoad</key><true/><key>KeepAlive</key><dict><key>SuccessfulExit</key><false/></dict>
</dict></plist>
`
		if err := os.WriteFile(p, []byte(plist), 0o644); err != nil {
			return err
		}
		exec.Command("launchctl", "unload", p).Run()
		if out, err := exec.Command("launchctl", "load", p).CombinedOutput(); err != nil {
			return fmt.Errorf("launchctl: %s", strings.TrimSpace(string(out)))
		}
		fmt.Println("Background helper installed and started.")
		printHelperStatus(c)
		return nil
	default:
		dir := os.Getenv("XDG_CONFIG_HOME")
		if dir == "" {
			home, _ := os.UserHomeDir()
			dir = filepath.Join(home, ".config")
		}
		p := filepath.Join(dir, "autostart", "cvguru-agent.desktop")
		os.MkdirAll(filepath.Dir(p), 0o755)
		desktop := "[Desktop Entry]\nType=Application\nName=CVGuru Agent helper\nExec=\"" + exe + "\" helper\nX-GNOME-Autostart-enabled=true\nNoDisplay=true\n"
		if err := os.WriteFile(p, []byte(desktop), 0o644); err != nil {
			return err
		}
	}
	/* start it now (detached) */
	if !helperRunning() {
		cmd := exec.Command(exe, "helper")
		hideWindow(cmd)
		detach(cmd)
		if err := cmd.Start(); err != nil {
			return err
		}
		cmd.Process.Release()
		for i := 0; i < 20 && !helperRunning(); i++ {
			time.Sleep(150 * time.Millisecond)
		}
	}
	fmt.Println("Background helper installed: it starts every time you log in.")
	printHelperStatus(c)
	return nil
}

func helperUninstall() error {
	switch runtime.GOOS {
	case "windows":
		exec.Command("schtasks", "/delete", "/f", "/tn", "CVGuru Agent helper").Run()
		exec.Command("taskkill", "/f", "/im", "cvguruw.exe").Run()
	case "darwin":
		home, _ := os.UserHomeDir()
		p := filepath.Join(home, "Library", "LaunchAgents", "ee.cvguru.agent.plist")
		exec.Command("launchctl", "unload", p).Run()
		os.Remove(p)
	default:
		dir := os.Getenv("XDG_CONFIG_HOME")
		if dir == "" {
			home, _ := os.UserHomeDir()
			dir = filepath.Join(home, ".config")
		}
		os.Remove(filepath.Join(dir, "autostart", "cvguru-agent.desktop"))
		exec.Command("pkill", "-f", "cvguru.* helper$").Run()
	}
	fmt.Println("Background helper removed.")
	return nil
}

/* notification that opens a link when clicked (Windows); elsewhere a normal notification */
func desktopNotifyURL(title, body, url string) {
	if runtime.GOOS != "windows" || url == "" {
		desktopNotify(title, body)
		return
	}
	x := func(s string) string {
		return strings.NewReplacer("&", "&amp;", "<", "&lt;", ">", "&gt;", `"`, "&quot;", "'", "&apos;").Replace(s)
	}
	xml := `<toast activationType="protocol" launch="` + x(url) + `"><visual><binding template="ToastGeneric"><text>` + x(title) + `</text><text>` + x(body) +
		`</text></binding></visual><actions><action content="Open" activationType="protocol" arguments="` + x(url) + `"/></actions></toast>`
	ps := `[Windows.UI.Notifications.ToastNotificationManager,Windows.UI.Notifications,ContentType=WindowsRuntime]>$null;` +
		`[Windows.Data.Xml.Dom.XmlDocument,Windows.Data.Xml.Dom.XmlDocument,ContentType=WindowsRuntime]>$null;` +
		`$d=New-Object Windows.Data.Xml.Dom.XmlDocument;$d.LoadXml('` + strings.ReplaceAll(xml, "'", "''") + `');` +
		`[Windows.UI.Notifications.ToastNotificationManager]::CreateToastNotifier('{1AC14E77-02E7-4E5D-B744-2EB1AE5198B7}\WindowsPowerShell\v1.0\powershell.exe').Show([Windows.UI.Notifications.ToastNotification]::new($d))`
	pc := exec.Command("powershell", "-NoProfile", "-NonInteractive", "-WindowStyle", "Hidden", "-Command", ps)
	hideWindow(pc)
	pc.Run()
}

var _ = strconv.Itoa
