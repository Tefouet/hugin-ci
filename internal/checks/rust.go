package checks

import (
	"context"
	"io"
	"path/filepath"
)

func detectRust(root string) bool { return fileExists(filepath.Join(root, "Cargo.toml")) }

func rustTools(string) []string { return []string{"cargo"} }

func runRust(ctx context.Context, root string, out io.Writer) Outcome {
	return runCmd(ctx, root, out, 0, "cargo", "test", "--workspace")
}
