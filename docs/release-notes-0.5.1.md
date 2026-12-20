## v0.5.1: Roblox and sign-in start on Windows

### Fixed
- **Windows:** Roblox joined games slowly or not at all, because it asks for dozens of region hosts
  that the hosts file could not list. `fragma apps on` now also adds a name resolution rule (NRPT)
  for `roblox.com`, `discord.com`, `discord.gg`, `discordapp.com`, `discordapp.net` and their
  subdomains, answered by a small DNS server inside fragma.
- **Windows:** on some PCs the "Run" entry was skipped after a reboot, so fragma was off. `install`
  now also creates a scheduled task that starts fragma when you sign in. `uninstall` removes it.
- **Windows:** `apps` asks for administrator rights once, and the elevated copy never asks again.
- The DNS answers for app names are cached for ten minutes.
