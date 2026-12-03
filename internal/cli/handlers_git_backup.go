package cli

import (
	"context"
	"flag"
	"fmt"
	"io"
	"strings"

	"github.com/quantum-6/skillvault/internal/sync/gitbackup"
)

// RunGitBackup executes the Git backup CLI without initializing the active vault.
func RunGitBackup(ctx context.Context, out io.Writer, args []string) error {
	opts := gitbackup.Options{DefaultDB: dbPath(), VaultHome: vaultDir()}
	// Accept the legacy global configuration flag both before and after the action.
	if len(args) > 0 && (args[0] == "--config" || args[0] == "-c") {
		if len(args) < 2 {
			return fmt.Errorf("%s requires a path", args[0])
		}
		opts.Config, args = args[1], args[2:]
	} else if len(args) > 0 {
		if value, ok := strings.CutPrefix(args[0], "--config="); ok {
			opts.Config, args = value, args[1:]
		}
	}
	opts.Action = "sync"
	if len(args) > 0 && !strings.HasPrefix(args[0], "-") {
		opts.Action, args = args[0], args[1:]
	}
	flags := flag.NewFlagSet("skillvault sync git "+opts.Action, flag.ContinueOnError)
	flags.SetOutput(io.Discard)
	flags.StringVar(&opts.Config, "config", opts.Config, "configuration file")
	flags.StringVar(&opts.Config, "c", opts.Config, "configuration file")
	switch opts.Action {
	case "status", "pull":
	case "init":
		flags.StringVar(&opts.Repo, "repo", "", "URL or path of the backup Git repository")
	case "snapshot":
		flags.BoolVar(&opts.IncludeObjects, "include-objects", false, "write a local database and referenced artifact archive bundle")
		fallthrough
	case "sync":
		flags.StringVar(&opts.Note, "note", "", "note for the snapshot commit")
		flags.BoolVar(&opts.NoPush, "no-push", false, "write the snapshot and catalog locally")
	case "unify":
		flags.StringVar(&opts.Output, "out", "", "path for the merged database")
	case "apply":
		flags.StringVar(&opts.Objects, "objects", "", "matching vault.objects.zip archive to restore")
		flags.StringVar(&opts.Source, "unified", "", "database to restore")
		flags.BoolVar(&opts.Yes, "yes", false, "confirm replacing the active vault")
		flags.BoolVar(&opts.Yes, "y", false, "confirm replacing the active vault")
	default:
		return fmt.Errorf("unknown Git backup action %q; see skillvault sync git --help", opts.Action)
	}
	if err := flags.Parse(args); err != nil {
		return err
	}
	if flags.NArg() > 0 {
		return fmt.Errorf("unexpected Git backup arguments: %s", strings.Join(flags.Args(), " "))
	}
	if opts.Action == "apply" && opts.Source == "" {
		return fmt.Errorf("apply requires --unified <database>")
	}
	return gitbackup.Run(ctx, out, opts)
}
