package main

import (
	"fmt"
	"strings"
)

// The "Run" registry entry was seen to be skipped by Windows after a reboot on
// some machines. So `install` also registers a scheduled task that runs when the
// current user signs in. It needs no administrator rights. If both start fragma,
// the second one finds the first running and ends.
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

// addSignInTask registers the task; a failure is not fatal, the registry entry
// is still there.
func addSignInTask(exe string, o runOpts) error {
	_, err := powershell(taskScript(exe, append([]string{"start"}, o.args()...)))
	return err
}

func removeSignInTask() {
	powershell(fmt.Sprintf("Unregister-ScheduledTask -TaskName %s -Confirm:$false", psQuote(taskName)))
}
