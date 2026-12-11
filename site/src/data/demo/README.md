# Homepage demo output

Real output of hugin-ci, recorded by `scripts/record-demo.sh` from the Go
sources in `scripts/demo/`. Do not edit these files by hand: change the
scenes or the CLI, then run, from `site/`:

```sh
sh scripts/record-demo.sh
```

The script builds hugin-ci from this repository and plays the scenes in a
throwaway repository with its own `HOME`, in English and in French. The
token committed in the first scene is random and redacted by hugin-ci. The
only edits: the temporary directory is shortened to `/tmp/hugin-ci-run/`
and the local remote is shown as `github.com:acme/invoice.git`.
