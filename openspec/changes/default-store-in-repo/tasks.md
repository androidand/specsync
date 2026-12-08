# Tasks

- [ ] 1.1 `ResolveSpecRoot` gates the default store on `OpenspecInRepo` (from `flow-without-openspec`); outside git only `./openspec` counts; tests: a repo below a folder with `openspec/` uses the default store, a repo subfolder with `openspec/` at the top does not, outside git
- [ ] 1.2 README (default store paragraph), skill text if it describes the lookup

## Notes

- Depends on `flow-without-openspec` (#259), which adds `OpenspecInRepo`.
