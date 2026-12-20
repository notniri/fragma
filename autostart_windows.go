package main

import (
	"fmt"
	"strings"
)

// Autostart is a scheduled task that runs when the current user signs in. A
// "Run" registry entry (used before) was seen to be skipped by Windows after a
// reboot. The task needs no administrator rights to create.
const taskName = "fragma"

// taskScript is the PowerShell that registers the task.
func taskScript(exe string, args []string) string {
	return "$u = [Security.Principal.WindowsIdentity]::GetCurrent().Name; " +
		fmt.Sprintf("$a = New-ScheduledTaskAction -Execute %s -Argument %s; ", psQuote(exe), psQuote(strings.Join(args, " "))) +
		"$t = New-ScheduledTaskTrigger -AtLogOn -User $u; " +
		"$p = New-ScheduledTaskPrincipal -UserId $u -LogonType Interactive -RunLevel Limited; " +
		// the defaults would skip it on battery and end it after three days
		"$s = New-ScheduledTaskSettingsSet -AllowStartIfOnBatteries -DontStopIfGoingOnBatteries -ExecutionTimeLimit 0; " +
		fmt.Sprintf("Register-ScheduledTask -TaskName %s -Action $a -Trigger $t -Principal $p -Settings $s -Force | Out-Null", psQuote(taskName))
}

// enableAutostart makes fragma start at sign-in, and drops the old entry.
func enableAutostart(exe string, o runOpts) error {
	if _, err := powershell(taskScript(exe, append([]string{"start"}, o.args()...))); err != nil {
		// better the registry entry than nothing
		return regSet(runKey, "fragma", `"`+exe+`" start `+strings.Join(o.args(), " "))
	}
	reg("delete", runKey, "/v", "fragma", "/f") // fails if absent
	return nil
}

func disableAutostart() {
	reg("delete", runKey, "/v", "fragma", "/f") // fails if absent
	powershell(fmt.Sprintf("Unregister-ScheduledTask -TaskName %s -Confirm:$false", psQuote(taskName)))
}
