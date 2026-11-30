// SPDX-License-Identifier: GPL-3.0-only
// Copyright (C) 2026 Arthur Rodrigues Xavier da Silva

// Package replay is the command-line front end of application/replay:
// `replay verify <file>` re-runs a recorded colony and reports whether every
// checkpoint hash matches (#8). It first checks the recorded content hash
// against this build's and exits 1 on a mismatch.
package replay
