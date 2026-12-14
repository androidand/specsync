# Tasks

- [x] 1.1 Record the written file's hash beside it; install replaces a file matching its record, keeps an edited or unrecorded one; `-rollback` and `-temp` write the record too; tests
- [x] 1.2 `-drift` reports an unedited older copy as `outdated`; the auto-update on binary upgrade (`doctor`, npm postinstall) keeps edited files and records what it writes, and still replaces an unrecorded older file as before; tests
- [x] 1.3 README / agent-help text for `install-skill`
- [x] 1.4 Review fixes: the auto-update and npm install never downgrade a copy a newer specsync recorded (the record names the writing version); SKILL.md and its record are written via temp file + rename, the old record dropped first, and a failed record write is reported as such; a symlinked skill directory or SKILL.md is left alone (only `-rollback` replaces it, and says so); tests
