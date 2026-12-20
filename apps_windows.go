package main

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
)

// Windows can be told which DNS server to ask for particular domains (the Name
// Resolution Policy Table). `fragma apps on` points appDomains, with all their
// subdomains, at fragma. The comment marks our rule so only it is removed.
const nrptComment = "fragma"

func powershell(script string) (string, error) {
	out, err := exec.Command("powershell", "-NoProfile", "-NonInteractive", "-Command", "$ErrorActionPreference='Stop'; "+script).Output()
	return strings.TrimSpace(string(out)), err
}

func psQuote(s string) string { return "'" + strings.ReplaceAll(s, "'", "''") + "'" }

const findRules = "@(Get-DnsClientNrptRule | Where-Object Comment -eq '" + nrptComment + "')"

func appsEnabled() bool {
	out, err := powershell(findRules + ".Count")
	return err == nil && out != "0"
}

// elevatedArg marks the copy started with administrator rights. That copy never
// starts another one, whatever happens.
const elevatedArg = "--elevated"

// removeHostsBlock deletes the hosts file entries an earlier version added.
func removeHostsBlock() error {
	path := filepath.Join(os.Getenv("SystemRoot"), "System32", "drivers", "etc", "hosts")
	b, err := os.ReadFile(path)
	if err != nil {
		return err
	}
	if s := removeBlock(string(b)); s != string(b) {
		return os.WriteFile(path, []byte(s), 0o644)
	}
	return nil
}

func changeRules(on bool) error {
	script := findRules + " | ForEach-Object { Remove-DnsClientNrptRule -Name $_.Name -Force }"
	if on {
		var names []string
		for _, d := range appDomains {
			names = append(names, psQuote(d), psQuote("."+d))
		}
		script += fmt.Sprintf("; Add-DnsClientNrptRule -Namespace %s -NameServers '127.0.0.1' -Comment %s", strings.Join(names, ","), psQuote(nrptComment))
	}
	if _, err := powershell(script + "; Clear-DnsClientCache"); err != nil {
		return err
	}
	return removeHostsBlock()
}

// runApps switches the DNS rule for programs that ignore the proxy. Changing it
// needs administrator rights, so Windows asks for them.
func runApps(args []string) {
	elevated := len(args) == 2 && args[1] == elevatedArg // never re-elevates
	if len(args) == 0 || !elevated && len(args) != 1 || args[0] != "on" && args[0] != "off" && args[0] != "status" {
		fail(T("win.appsusage"))
	}
	if args[0] != "status" {
		on := args[0] == "on"
		var err error
		if elevated {
			err = changeRules(on) // fails without the rights
		} else if err = changeRules(on); err != nil {
			_, err = powershell(fmt.Sprintf("Start-Process -FilePath %s -ArgumentList 'apps','%s','%s' -Verb RunAs -Wait -WindowStyle Hidden", psQuote(self()), args[0], elevatedArg))
		}
		if err != nil || appsEnabled() != on {
			fail(T("win.appsfail"))
		}
	}
	if appsEnabled() {
		fmt.Println("  " + T("win.appson"))
	} else {
		fmt.Println("  " + T("win.appsoff"))
	}
}
