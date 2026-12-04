# KubeDoctor v0.1

- [v0.1.0](#v010)

## v0.1.0

Released 2026-12-03. First release.

### Added

- CLI commands to inspect a cluster (`cluster info`), check its health (`health`) and run the diagnostic
  rules (`diagnose`), with text and JSON output.
- Root cause analysis that groups findings under the cause that explains them, with a confidence level
  and recommended steps.
- Web UI (`serve`) with dashboard, findings, topology and saved reports. It is read-only toward the cluster.
- Release binaries for Linux, macOS and Windows (amd64 and arm64), a Docker image and a Helm chart.