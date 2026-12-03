# Changelog

All notable changes to KubeDoctor are recorded here. The format follows
[Keep a Changelog](https://keepachangelog.com/en/1.1.0/) and the project uses
[Semantic Versioning](https://semver.org/).

## [Unreleased]

## [0.1.0] - 2026-12-03

First release.

### Added

- CLI commands to inspect a cluster (`cluster info`), check its health (`health`) and run the diagnostic
  rules (`diagnose`), with text and JSON output.
- Root cause analysis that groups findings under the cause that explains them, with a confidence level
  and recommended steps.
- Web UI (`serve`) with dashboard, findings, topology and saved reports. It is read-only toward the cluster.
- Release binaries for Linux, macOS and Windows (amd64 and arm64), a Docker image and a Helm chart.

[Unreleased]: https://github.com/markusewalker/kube-doctor/compare/v0.1.0...HEAD
[0.1.0]: https://github.com/markusewalker/kube-doctor/releases/tag/v0.1.0