# Tasks

- [x] Render the proposal unfolded in the issue body; pull reads both the new and the folded format
- [x] Record a fingerprint of the body each sync writes; a sync stops for a change whose issue body was edited since, and `pull -issue N` records the edit as read
- [x] Render a change slug that has a synced issue as a link to it; write `owner/repo #N` as `owner/repo#N`; pull restores the slug
- [x] `lint` flags unlinked change slugs and bare cross-repo `#N`
- [ ] README and `site/features.json` describe the behaviour; release note in the proposal
