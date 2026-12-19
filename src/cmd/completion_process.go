package cmd

import (
	"maps"
	"slices"
	"strings"
	"time"

	"github.com/f1bonacc1/process-compose/src/loader"
	"github.com/spf13/cobra"
)

// completionServerTimeout bounds how long <TAB> can wait for an unresponsive
// server.
const completionServerTimeout = 2 * time.Second

// completionEntry formats a process name and its optional description as a
// cobra completion candidate.
func completionEntry(name, description string) string {
	if desc, _, _ := strings.Cut(description, "\n"); desc != "" {
		// cobra expects "name\tdescription". We replace tabs with spaces in the
		// description. cobra doesn't currently care about tabs beyond the
		// first, but spaces are shorter and zsh converts such tabs into `:`s.
		return name + "\t" + strings.ReplaceAll(desc, "\t", " ")
	}
	return name
}

// completeProcessNamesFromConfig returns a cobra completion function that
// completes process names by loading the config file(s), without a running
// server. Used by commands that start their own server (run, up).
//
// For processes that have configured descriptions, the names come concatenated
// with the first line of the descriptions in the cobra-appropriate
// "name\tdescription" format.
//
// When single is true (for `run`, which takes one PROCESS), it stops offering
// names once PROCESS is present and falls back to the shell's default file
// completion, since `run` passes the arguments after `--` to PROCESS.
func completeProcessNamesFromConfig(single bool) func(*cobra.Command, []string, string) ([]string, cobra.ShellCompDirective) {
	return func(_ *cobra.Command, args []string, _ string) ([]string, cobra.ShellCompDirective) {
		if single && len(args) != 0 {
			// Ideally we'd offer files only after `--` and use
			// `cobra.ShellCompDirectiveNoFileComp` before `--`, but during
			// completion cmd.ArgsLenAtDash() is always >= 0 (spf13/cobra#1877),
			// so `run web <TAB>` and `run web -- <TAB>` look the same here.
			// Offering files for both is the lesser evil: before `--`, `run`
			// rejects them as extra arguments, but after `--` they're often
			// what the user wants.
			return nil, cobra.ShellCompDirectiveDefault
		}
		// cobra parses flags twice during completion, and array flags append on
		// the second pass, so `-f a.yaml` arrives as [a.yaml a.yaml]. Loading a
		// file twice breaks `extends:` ("... extends itself").
		seen := make(map[string]bool)
		opts.FileNames = slices.DeleteFunc(opts.FileNames, func(name string) bool {
			dup := seen[name]
			seen[name] = true
			return dup
		})
		// Avoid aborting or printing errors for e.g. unparseable YAML config
		opts.IsInternalLoader = true
		opts.DisableDotenv(*pcFlags.DisableDotEnv)
		project, err := loader.Load(opts)
		if err != nil {
			return nil, cobra.ShellCompDirectiveNoFileComp
		}
		// project.Processes is keyed by replica name (`web-0` and `web-1` for
		// `web` with `replicas: 2`). `up` accepts replica names, so it gets the
		// keys. `run` (the single=true case) accepts them too, but it gets only
		// the configured name `web`, which runs every replica, to keep the list
		// short; the map turns the two replicas into one entry.
		descriptions := make(map[string]string)
		for replicaName, proc := range project.Processes {
			name := replicaName
			if single {
				name = proc.Name
			}
			// Don't offer names that are already on the command line.
			if !slices.Contains(args, name) {
				descriptions[name] = proc.Description
			}
		}
		comps := make([]string, 0, len(descriptions))
		for _, name := range slices.Sorted(maps.Keys(descriptions)) {
			comps = append(comps, completionEntry(name, descriptions[name]))
		}
		return comps, cobra.ShellCompDirectiveNoFileComp
	}
}

// completeProcessNamesFromServer returns a cobra completion function that
// completes process names from a running process-compose server. Used by the
// `process` subcommands (start/stop/restart), which act on a live project; this
// also surfaces dynamically scaled replica names.
func completeProcessNamesFromServer(single bool) func(*cobra.Command, []string, string) ([]string, cobra.ShellCompDirective) {
	return func(cmd *cobra.Command, args []string, _ string) ([]string, cobra.ShellCompDirective) {
		if single && len(args) != 0 {
			return nil, cobra.ShellCompDirectiveNoFileComp
		}
		// Normally done in PersistentPreRun so that --unix-socket implies -U; but
		// during completion PreRun runs before flag parsing, so we must do it here.
		if isUnixSocketMode(cmd) {
			*pcFlags.IsUnixSocket = true
		}
		client := getClient()
		client.SetTimeout(completionServerTimeout)
		// Names only, no descriptions. TODO: consider adding process
		// descriptions to the server's `/processes` response.
		names, err := client.GetLexicographicProcessNames()
		if err != nil {
			return nil, cobra.ShellCompDirectiveNoFileComp
		}
		// Don't offer names that are already on the command line.
		names = slices.DeleteFunc(names, func(name string) bool { return slices.Contains(args, name) })
		return names, cobra.ShellCompDirectiveNoFileComp
	}
}
