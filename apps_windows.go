package main

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
)

func systemHosts() string {
	return filepath.Join(os.Getenv("SystemRoot"), "System32", "drivers", "etc", "hosts")
}

func appsEnabled() bool {
	b, err := os.ReadFile(systemHosts())
	return err == nil && strings.Contains(string(b), hostsBegin)
}

// Windows can also be told which DNS server to ask for particular domains (the
// Name Resolution Policy Table). Unlike the hosts file it takes wildcards, so
// `fragma apps on` points appDomains with all their subdomains at fragma's own
// DNS server. The comment marks our rule so that only it is ever removed.
const nrptComment = "fragma"

// elevatedArg marks the copy started with administrator rights. That copy never
// starts another one, whatever happens.
const elevatedArg = "--elevated"

const findRules = "@(Get-DnsClientNrptRule | Where-Object Comment -eq '" + nrptComment + "')"

func powershell(script string) (string, error) {
	out, err := exec.Command("powershell", "-NoProfile", "-NonInteractive", "-Command", "$ErrorActionPreference='Stop'; "+script).Output()
	return strings.TrimSpace(string(out)), err
}

func psQuote(s string) string { return "'" + strings.ReplaceAll(s, "'", "''") + "'" }

func rulesEnabled() bool {
	out, err := powershell(findRules + ".Count")
	return err == nil && out != "0"
}

// changeRules adds our name resolution rule (on) or removes it. It needs
// administrator rights.
func changeRules(on bool) error {
	script := findRules + " | ForEach-Object { Remove-DnsClientNrptRule -Name $_.Name -Force }"
	if on {
		var names []string
		for _, d := range appDomains {
			names = append(names, psQuote(d), psQuote("."+d))
		}
		script += fmt.Sprintf("; Add-DnsClientNrptRule -Namespace %s -NameServers '127.0.0.1' -Comment %s", strings.Join(names, ","), psQuote(nrptComment))
	}
	_, err := powershell(script + "; Clear-DnsClientCache")
	return err
}

// runApps switches the entries for programs that ignore the proxy: the hosts
// file block and the name resolution rule. Changing them needs administrator
// rights, so Windows asks for them (once).
func runApps(args []string) {
	elevated := len(args) == 2 && args[1] == elevatedArg
	if len(args) == 0 || len(args) != 1 && !elevated || args[0] != "on" && args[0] != "off" && args[0] != "status" {
		fail(T("win.appsusage"))
	}
	on := args[0] == "on"
	path := systemHosts()
	b, err := os.ReadFile(path)
	if err != nil {
		fail(err.Error())
	}
	want := editHosts(string(b), on)
	if args[0] != "status" {
		needRights := false
		var hostsErr error
		if want != string(b) {
			_, hostsErr = updateHosts(path, on)
			needRights = errors.Is(hostsErr, fs.ErrPermission)
		}
		var rulesErr error
		if rulesEnabled() != on {
			if rulesErr = changeRules(on); rulesErr != nil {
				needRights = true
			}
		}
		if needRights && !elevated {
			hostsErr, rulesErr = nil, nil
			hostsErr = exec.Command("powershell", "-NoProfile", "-Command", fmt.Sprintf(
				"Start-Process -FilePath %s -ArgumentList 'apps','%s','%s' -Verb RunAs -Wait -WindowStyle Hidden",
				psQuote(self()), args[0], elevatedArg)).Run()
		}
		now, readErr := os.ReadFile(path)
		if hostsErr != nil || readErr != nil || string(now) != want {
			msg := T("win.appsfail")
			if hostsErr != nil {
				msg += ": " + hostsErr.Error()
			}
			fail(msg)
		}
		if elevated {
			return // the copy that asked for us reports
		}
		exec.Command("ipconfig", "/flushdns").Run()
		fmt.Println("  " + T("win.appsbackup", path+hostsBackup))
		if rulesEnabled() != on {
			fmt.Println("  " + T("win.rulefail"))
		}
	}
	if appsEnabled() {
		fmt.Println("  " + T("win.appson"))
	} else {
		fmt.Println("  " + T("win.appsoff"))
	}
}
