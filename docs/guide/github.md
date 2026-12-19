# Store a map on GitHub

Use the [GitHub CLI](https://cli.github.com/) on the computer running the viewer.
Run `gh auth login --hostname github.com --web`, then `infrawalk serve --edit` in the map folder.
Open the printed URL and choose **GitHub**. Check the active account before selecting a private repository.
You can also create a private repository under that account. Existing repositories need an initial commit.

## Save and restore

- **Review changes** lists additions, updates and deletions under `infrawalk/` on the default branch.
  **Commit and push** writes a single commit with the map's HCL files, including observed data and all work spaces.
  Use a dedicated repository with suitable team access. The viewer checks the local snapshot and branch head again before pushing.
- **Open latest map** opens an editable copy under `.infrawalk/github-*/` in the original map folder.
  **Map history** lists the most recent 30 commits touching the map. Restore a revision as a copy and review
  it before pushing it as a new commit. If a teammate pushed first, open the latest copy and reconcile your edits.
- Use **Manage access on GitHub** for collaborators. A teammate can run `infrawalk init my-map` and
  `infrawalk serve --edit my-map`, then select the repository and open its latest map.

Copies stay on disk. After a server restart, run `infrawalk serve --edit <copy-directory>` to reopen one.
The viewer accepts up to 500 map files totaling 16 MiB and rejects symlinks and invalid maps.
Keep unrelated files outside the managed `infrawalk/` folder.
