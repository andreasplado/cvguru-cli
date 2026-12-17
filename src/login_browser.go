package main

import (
	"context"
	"crypto/rand"
	"encoding/json"
	"errors"
	"fmt"
	"net"
	"net/http"
	"net/url"
	"os"
	"os/signal"
	"regexp"
	"strconv"
	"strings"
	"time"
)

/* Browser sign-in:
   1. listen on 127.0.0.1:<random port>
   2. open https://cvguru.ee/agent/cli-login.html?port=<port>&code=ABCD-1234
   3. the page signs the user in and sends the browser to http://127.0.0.1:<port>/callback#token=…
   4. that local page posts the token here; we check the code, verify the token, save it */

func newCode() string {
	const abc = "ABCDEFGHJKLMNPQRSTUVWXYZ23456789"
	b := make([]byte, 8)
	rand.Read(b)
	for i := range b {
		b[i] = abc[int(b[i])%len(abc)]
	}
	return string(b[:4]) + "-" + string(b[4:])
}

const callbackPage = `<!doctype html><html><head><meta charset="utf-8"><meta name="viewport" content="width=device-width,initial-scale=1">
<meta name="color-scheme" content="light dark"><title>CVGuru Agent</title>
<style>body{margin:0;min-height:100vh;display:flex;align-items:center;justify-content:center;background:#F6F7F9;color:#0F172A;font:15px/1.5 Inter,system-ui,"Segoe UI",sans-serif;padding:20px}
@media(prefers-color-scheme:dark){body{background:#0B1020;color:#E7EAF3}.c{background:#121829!important;border-color:#242B42!important}}
.c{max-width:400px;width:100%;background:#fff;border:1px solid #E5E7EB;border-radius:18px;padding:30px;text-align:center}
.i{width:56px;height:56px;border-radius:16px;background:#4F46E5;color:#fff;display:inline-flex;align-items:center;justify-content:center;font-size:30px;box-shadow:0 12px 28px -10px rgba(79,70,229,.7)}
h1{font-size:20px;margin:16px 0 6px}p{color:#64748B;margin:0}.e .i{background:#DC2626}</style></head>
<body><div class="c" id="c"><div class="i" id="i">…</div><h1 id="h">CVGuru Agent</h1><p id="p"></p></div>
<script>
var q=new URLSearchParams(location.hash.slice(1));history.replaceState(null,'',location.pathname);
var et=(navigator.language||'').slice(0,2)==='et';
function show(ok,h,p){document.getElementById('i').textContent=ok?'✓':'!';if(!ok)document.getElementById('c').className='c e';document.getElementById('h').textContent=h;document.getElementById('p').textContent=p;}
fetch('/done',{method:'POST',headers:{'Content-Type':'application/json'},body:JSON.stringify({token:q.get('token')||'',code:q.get('code')||''})})
.then(function(r){return r.json()}).then(function(j){
 if(j.ok){show(true,et?'Oled nüüd sisse logitud':'You are now logged in',(et?'Konsool on valmis (':'The console is ready (')+j.name+(et?'). Selle brauseriakna võid sulgeda.':'). You can close this browser window.'));setTimeout(function(){try{window.close()}catch(e){}},1500);}
 else show(false,et?'Sisselogimine ebaõnnestus':'Sign-in failed',(et?'Proovi konsoolis uuesti: cvguru login':'Try again in the console: cvguru login')+' ('+j.error+')');
}).catch(function(){show(false,et?'Konsool ei vasta':'The console is not answering',et?'Käivita uuesti: cvguru login':'Run again: cvguru login');});
</script></body></html>`

var tokRe = regexp.MustCompile(`^[A-Za-z0-9,\-]{22,128}$`)

func browserLogin(c *client, openBrowser bool) error {
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		return fmt.Errorf("could not start the local sign-in receiver: %w", err)
	}
	port := ln.Addr().(*net.TCPAddr).Port
	host := "127.0.0.1:" + strconv.Itoa(port)
	code := newCode()

	type result struct {
		token, name string
	}
	done := make(chan result, 1)

	mux := http.NewServeMux()
	mux.HandleFunc("/callback", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		w.Header().Set("Cache-Control", "no-store")
		w.Header().Set("Referrer-Policy", "no-referrer")
		fmt.Fprint(w, callbackPage)
	})
	mux.HandleFunc("/done", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		reply := func(m map[string]any) { json.NewEncoder(w).Encode(m) }
		/* only our own callback page may post here */
		if r.Method != http.MethodPost || !strings.HasPrefix(r.Header.Get("Content-Type"), "application/json") ||
			(r.Header.Get("Origin") != "" && r.Header.Get("Origin") != "http://"+host) {
			w.WriteHeader(http.StatusForbidden)
			reply(map[string]any{"ok": false, "error": "forbidden"})
			return
		}
		var in struct{ Token, Code string }
		if json.NewDecoder(http.MaxBytesReader(w, r.Body, 4096)).Decode(&in) != nil || in.Code != code || !tokRe.MatchString(in.Token) {
			reply(map[string]any{"ok": false, "error": "code_mismatch"})
			return
		}
		test := &client{cfg: c.cfg, http: c.http}
		test.cfg.Token = in.Token
		j, err := test.agent("agent_get", nil, "")
		if err != nil {
			reply(map[string]any{"ok": false, "error": "session_not_valid"})
			return
		}
		name := str(j["name"])
		reply(map[string]any{"ok": true, "name": name})
		select {
		case done <- result{in.Token, name}:
		default:
		}
	})
	srv := &http.Server{
		Handler: http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if r.Host != host { /* no DNS-rebinding tricks */
				http.Error(w, "forbidden", http.StatusForbidden)
				return
			}
			mux.ServeHTTP(w, r)
		}),
		ReadHeaderTimeout: 10 * time.Second,
	}
	go srv.Serve(ln)
	defer func() {
		ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
		srv.Shutdown(ctx)
		cancel()
	}()

	u := c.cfg.URL + "/agent/cli-login.html?" + url.Values{"port": {strconv.Itoa(port)}, "code": {code}}.Encode()
	fmt.Println()
	fmt.Println("  Sign in in your browser.")
	fmt.Println()
	fmt.Printf("  Your code:  %s   (the browser shows the same code)\n\n", code)
	if openBrowser {
		openURL(u)
		fmt.Println("  The browser should open now. If it does not, open this link:")
	} else {
		fmt.Println("  Open this link in a browser:")
	}
	fmt.Println("  " + u)
	fmt.Println()
	fmt.Print("  Waiting for you to sign in… (Ctrl+C to cancel)")

	sig := make(chan os.Signal, 1)
	signal.Notify(sig, os.Interrupt)
	defer signal.Stop(sig)

	select {
	case r := <-done:
		fmt.Println()
		c.cfg.Token = r.token
		if err := saveConfig(c.cfg); err != nil {
			return err
		}
		fmt.Printf("\n  ✓ You are now logged in as %s.\n", r.name)
		fmt.Println("    You can close the browser.")
		fmt.Println()
		if j, err := c.agent("agent_get", nil, ""); err == nil && obj(j["settings"]) == nil {
			fmt.Println("  The agent is not set up yet. Next: cvguru setup")
			fmt.Println()
		}
		return nil
	case <-sig:
		fmt.Println()
		return errors.New("sign-in cancelled")
	case <-time.After(10 * time.Minute):
		fmt.Println()
		return errors.New("sign-in timed out (10 minutes) — run: cvguru login")
	}
}
