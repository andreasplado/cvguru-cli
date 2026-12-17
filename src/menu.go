package main

import (
	"errors"
	"fmt"
	"os"
	"os/exec"
	"os/signal"
	"path/filepath"
	"runtime"
	"strings"
)

var stopWatch = make(chan struct{}, 1)

func clearScreen() {
	if os.Getenv("CVGURU_NOCLEAR") != "" {
		return
	}
	if runtime.GOOS == "windows" {
		c := exec.Command("cmd", "/c", "cls")
		c.Stdout = os.Stdout
		c.Run()
		return
	}
	fmt.Print("\033[H\033[2J")
}

func banner() {
	fmt.Println()
	fmt.Println("   ██████  CVGuru Agent")
	fmt.Println("   ██  ██  finds work and candidates for you,")
	fmt.Println("   ██████  also while your computer is off")
	fmt.Println()
}

func pause() { prompt("\nPress Enter to continue…") }

func show(err error) {
	if err != nil {
		fmt.Println("\n  ! " + err.Error())
	}
}

func runMenu(c *client) {
	for {
		clearScreen()
		banner()
		if c.cfg.Token == "" {
			fmt.Println("  You are not signed in.")
			fmt.Println()
			fmt.Println("  1  Sign in (opens your browser — password or Google)")
			fmt.Println("  2  Sign in here with email and password")
			fmt.Println("  0  Exit")
			choice := prompt("\n  Choose: ")
			switch choice {
			case "1", "2":
				var err error
				if choice == "1" {
					err = browserLogin(c, true)
				} else {
					err = cmdLogin(c, []string{"--password"})
				}
				show(err)
				if err == nil {
					if j, e := c.agent("agent_get", nil, ""); e == nil && obj(j["settings"]) == nil {
						fmt.Println()
						if a := prompt("  Set up the agent now? [Y/n] "); a == "" || isYes(a) {
							show(cmdSet(c, nil, true))
						}
					}
				}
				pause()
			case "0", "q", "":
				return
			}
			continue
		}

		j, err := c.agent("agent_get", nil, "")
		if err != nil {
			show(err)
			if errors.Is(err, errNotLoggedIn) {
				c.cfg.Token = ""
				saveConfig(c.cfg)
			}
			pause()
			if errors.Is(err, errNotLoggedIn) {
				continue
			}
			return
		}
		s := obj(j["settings"])
		state := "not set up"
		active := false
		if s != nil {
			active = boolv(s["active"])
			state = map[bool]string{true: "RUNNING", false: "PAUSED"}[active]
		}
		who := map[string]string{"seeker": "job seeker", "employer": "employer"}[str(j["mode"])]
		fmt.Printf("  %s (%s)   Agent: %s   New results: %d\n\n", str(j["name"]), who, state, num(obj(j["stats"])["unseen"]))

		items := []struct{ key, label string }{
			{"1", "Set up / change what the agent looks for"},
			{"2", "Status and settings"},
			{"3", "Results — what the agent did"},
			{"4", "Run the agent now"},
			{"5", "Watch live (desktop notifications)"},
			{"c", "CV from this computer: upload or keep in sync"},
			{"b", "Background helper (notifications when this window is closed)"},
			{"e", "Export to Excel and calendar"},
		}
		if s != nil {
			items = append(items, struct{ key, label string }{"6", map[bool]string{true: "Pause the agent", false: "Resume the agent"}[active]})
		}
		items = append(items,
			struct{ key, label string }{"7", "Open cvguru.ee"},
			struct{ key, label string }{"9", "Sign out"},
			struct{ key, label string }{"0", "Exit"},
		)
		for _, it := range items {
			fmt.Printf("  %s  %s\n", it.key, it.label)
		}
		fmt.Println("\n  Tip: everything here also works as a command, e.g. cvguru run  (cvguru help)")

		switch strings.TrimSpace(prompt("\n  Choose: ")) {
		case "1":
			clearScreen()
			show(cmdSet(c, nil, true))
			pause()
		case "2":
			clearScreen()
			show(cmdStatus(c, nil))
			pause()
		case "3":
			clearScreen()
			show(cmdLog(c, []string{"--why", "-n", "15"}))
			pause()
		case "4":
			show(cmdRun(c, nil))
			pause()
		case "5":
			clearScreen()
			fmt.Println("  Watching. Press Ctrl+C to go back to the menu.")
			sig := make(chan os.Signal, 1)
			signal.Notify(sig, os.Interrupt)
			go func() { <-sig; stopWatch <- struct{}{} }()
			show(cmdWatch(c, []string{"--notify", "--every", "1m"}))
			signal.Stop(sig)
		case "6":
			if s != nil {
				show(cmdToggle(c, !active))
				pause()
			}
		case "c", "C":
			clearScreen()
			show(cmdCVs(c, nil))
			fmt.Println()
			if c.cfg.CVSync != "" {
				fmt.Println("  Syncing now: " + c.cfg.CVSync)
			}
			fmt.Println("  Drag your CV file (PDF or Word) into this window, or type its path.")
			fmt.Println("  It is uploaded now, and every new saved version is uploaded automatically.")
			p := strings.Trim(strings.TrimSpace(prompt("\n  File (Enter = back, - = stop syncing): ")), `"'`)
			switch p {
			case "":
			case "-":
				show(cmdCV(c, []string{"sync", "--off"}))
				pause()
			default:
				if err := uploadAndUse(c, p, "", true, true); err != nil {
					show(err)
				} else if abs, err := filepath.Abs(p); err == nil {
					c.cfg.CVSync = abs
					saveConfig(c.cfg)
					fmt.Println("  Kept in sync from now on" + map[bool]string{true: ".", false: " — turn on the background helper (b) so it works with this window closed."}[helperRunning()])
				}
				pause()
			}
		case "b", "B":
			clearScreen()
			printHelperStatus(c)
			fmt.Println()
			if helperRunning() {
				if isYes(prompt("  Turn the background helper off? [y/N] ")) {
					show(helperUninstall())
				}
			} else if a := prompt("  Turn it on (starts at every login)? [Y/n] "); a == "" || isYes(a) {
				show(helperInstall(c))
			}
			pause()
		case "e", "E":
			clearScreen()
			show(cmdExport(c, []string{"--auto"}))
			if c.cfg.ExportDir != "" {
				openURL(c.cfg.ExportDir)
			}
			pause()
		case "7":
			openURL(c.cfg.URL)
		case "9":
			show(cmdLogout(c, nil))
			pause()
		case "0", "q":
			return
		}
	}
}

func openURL(u string) {
	switch runtime.GOOS {
	case "windows":
		exec.Command("rundll32", "url.dll,FileProtocolHandler", u).Start()
	case "darwin":
		exec.Command("open", u).Start()
	default:
		exec.Command("xdg-open", u).Start()
	}
}
