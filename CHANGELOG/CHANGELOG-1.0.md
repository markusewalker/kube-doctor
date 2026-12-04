# KubeDoctor v1.0

- [v1.0.0](#v100)

## v1.0.0

### Added

- `-a` / `--all` on `cluster info`, `health` and `diagnose` to run against every context in the kubeconfig
  instead of one. With `--output json`, `health` and `diagnose` print one array of reports. A context that
  cannot be reached is reported and the others still run. `--all` cannot be combined with `--context`.
- Web UI: select several saved reports and delete them together. Deleting one at a time still works.
- Web UI: hover over the Deployments readiness bar on the dashboard to see which deployments are unavailable.
  Each one links to that deployment, already selected, in the topology for the context you are viewing.
- `unavailableDeployments` in the health report (`health --output json` and `GET /api/v1/health`), listing
  each deployment that has fewer available replicas than desired.
- Releases are documented in one changelog file per minor version under `CHANGELOG/`, and each release page
  points to the section for that release.

### Changed

- `--version` shows the client and server versions and the architecture more clearly.
- The Helm chart's install notes (`NOTES.txt`) are more descriptive.
- Selecting reports to compare no longer stops at two or at one cluster: any number can be selected, and
  Compare is available only when exactly two reports from the same cluster are chosen.