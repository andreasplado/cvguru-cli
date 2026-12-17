# cvguru — CVGuru agent on the command line

One file, nothing to install. The agent runs on the cvguru.ee server; this tool
signs in, sets it up, starts/stops it and shows what it did.

## Install
Windows:  run CVGuru-Agent-Setup.exe (no admin rights needed). It adds Start menu and
          desktop shortcuts, the `cvguru` command, optional notifications every 15 min,
          and an uninstaller (Settings → Apps → CVGuru Agent).
Linux / macOS:  sh install.sh   (installs to ~/.local/bin, optional cron notifications)

Double-click (or run `cvguru` with no command) for a simple numbered menu.

## Quick start
    cvguru login                 # opens the browser: sign in there (password, Google, 2FA)
                                 # the console then says "You are now logged in"
    cvguru setup                 # step-by-step, prefilled from your profile
    cvguru run                   # run once now
    cvguru log --why             # what it did and why
    cvguru watch --notify        # live, with desktop notifications

## Only in the app (a browser tab cannot do this)
    cvguru cv sync "C:\Users\me\Documents\My CV.docx"
        # every time you save the file, the new version is uploaded and the agent uses it
    cvguru cv upload cv.pdf          # upload from this computer, agent switches to it
    cvguru helper --install          # background helper, starts at login:
        # desktop notifications (agent results, new messages, application viewed /
        # offer / rejected), CV sync, auto export. Windows: click a notification to open the job.
    cvguru export --auto             # Documents/CVGuru: applications.csv, agent-results.csv
        # (Excel) and cvguru-deadlines.ics (Outlook/Google/Apple calendar, 1-day reminder)
    cvguru helper --status | --uninstall

## One-liners
    cvguru set --cat it,+logistika --kw "java, backend" --loc Tallinn,Tartu --salary 2500
    cvguru set --remote yes --auto yes --yes          # auto-apply (needs consent once)
    cvguru set --jobs 100,105 --shortlist yes --auto yes --yes --score 75   # employer
    cvguru stop / cvguru start / cvguru reset
    cvguru status --json | jq .stats

## Signing in
`cvguru login` opens cvguru.ee/agent/cli-login.html with a code (e.g. 3FQX-E33A).
Check that the browser shows the same code, sign in (or click "Allow" if you are
already signed in on cvguru.ee), and the console confirms. Close the browser.
Over SSH / no browser: `cvguru login --no-browser` prints the link.
Without a browser at all: `cvguru login --password`.

Server files: upload server/agent/cli-login.html and server/agent/icon.svg to the
/agent/ folder on cvguru.ee, and server/agent_api.php next to api.php.

## Hooks
Hook any script on new results (entry JSON on stdin):
    cvguru watch --exec "python notify_telegram.py"

## Scripts
`--json` on every command. Exit codes: 0 ok, 1 error, 2 usage, 3 not signed in.
Env: CVGURU_TOKEN, CVGURU_URL, CVGURU_PASSWORD, CVGURU_CONFIG.
Session is stored in the user config folder (file mode 600).

## Build
    go build -trimpath -ldflags "-s -w" -o cvguru .      # Go 1.22+, standard library only
