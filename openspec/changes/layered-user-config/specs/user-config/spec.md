# user-config

## ADDED Requirements

### Requirement: Layered settings
specsync SHALL compute the `worktrees`, `save`, `pr`, `cleanup` and `sync` settings for a repository per key, taking the first layer that sets the key from: the repository's `openspec/specsync.yml`, the matching workspace entry in the user config, the user config's top-level sections, and the built-in default. A list value SHALL replace the value from a lower layer.

#### Scenario: User layout for a repo with no config
- **WHEN** the user config sets `worktrees.path: "{dir}/{repo}/{name}"` and a repository has no `openspec/specsync.yml`
- **THEN** `specsync start` creates the worktree at `<dir>/<repo>/<name>`

#### Scenario: Repo wins
- **WHEN** the user config sets `worktrees.launcher: orca` and the repository file sets `worktrees.launcher: git`
- **THEN** the effective launcher is `git`

#### Scenario: No user config
- **WHEN** there is no user config
- **THEN** every setting is what the repository file and the built-in defaults give, as before

### Requirement: Workspaces
The user config SHALL accept a `workspaces` list whose entries have a `root` and any of the layered sections. An entry SHALL apply to a repository when its root contains the repository's main checkout, after expanding `~/` and `$VAR` and resolving symlinks on both. When several roots contain it, the deepest SHALL apply.

#### Scenario: Two workspaces
- **WHEN** one entry has root `~/work` and another `~/work/client`, and the repository is under `~/work/client`
- **THEN** the `~/work/client` entry applies

#### Scenario: Outside every workspace
- **WHEN** the repository is under no root
- **THEN** only the top-level user sections apply

### Requirement: Portable paths
`worktrees.dir` and `worktrees.path` SHALL accept `~/` and `$VAR` in any layer. A relative `worktrees.dir` SHALL be taken from the repository's main checkout.

#### Scenario: Relative dir from the user config
- **WHEN** the user config sets `worktrees.dir: ../worktrees`
- **THEN** each repository's worktrees go in the `worktrees` folder beside that repository's main checkout

### Requirement: Trust follows the file
Hooks that come from the user config SHALL run without `specsync trust`. Hooks that come from the repository file SHALL still require it.

#### Scenario: User hook
- **WHEN** `worktrees.hooks` is set only in the user config and the repository is not trusted
- **THEN** `specsync start` runs the hook

#### Scenario: Repo hook
- **WHEN** `worktrees.hooks` is set in the repository file and the repository is not trusted
- **THEN** `specsync start` refuses and names the hooks

### Requirement: User config check
The config check SHALL report, with file and line, an unknown key in the user config, a repository-only key (`gates`, `flow`, `board`, `text`, `ideas_repo`) in it, and a workspace entry without a `root`. `specsync doctor config` SHALL name the source of each key that is set.

#### Scenario: Gates in the user config
- **WHEN** the user config has a top-level `gates:` key
- **THEN** the config check reports that gates are set per repository
