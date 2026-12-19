package cmd

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"path"
	"runtime"
	"strconv"
	"time"

	"github.com/f1bonacc1/process-compose/src/admitter"
	"github.com/f1bonacc1/process-compose/src/api"
	"github.com/f1bonacc1/process-compose/src/app"
	"github.com/f1bonacc1/process-compose/src/client"
	"github.com/f1bonacc1/process-compose/src/config"
	"github.com/f1bonacc1/process-compose/src/loader"
	"github.com/f1bonacc1/process-compose/src/mcp"
	"github.com/f1bonacc1/process-compose/src/types"
	"github.com/f1bonacc1/process-compose/src/updater"
	"github.com/rs/zerolog"
	"github.com/rs/zerolog/log"
	"github.com/spf13/cobra"
)

var (
	opts      *loader.LoaderOptions
	logFile   *os.File
	updateMsg chan string // receives update notification from background check

	// rootCmd represents the base command when called without any subcommands
	rootCmd = &cobra.Command{
		Use:   "process-compose",
		Short: "Processes scheduler and orchestrator",
		PersistentPreRun: func(cmd *cobra.Command, args []string) {
			// Client-mode invocations, including shell completion (see
			// isCompletionCmd), log to a separate file so they don't
			// truncate the log of a running server: PC_CLIENT_LOG_FILE, or a
			// "-client" sibling of the server's path. Only an explicit
			// --log-file needs to be checked here.
			if !cmd.Flags().Changed(flagLogFile) && (isClientCmd(cmd) || isCompletionCmd(cmd) || *pcFlags.IsDetachedWithTui) {
				*pcFlags.LogFile = config.GetClientLogFilePath()
			}
			logFile = setupLogger()
			log.Info().Msgf("Process Compose %s", config.Version)
			if isUnixSocketMode(cmd) {
				*pcFlags.IsUnixSocket = true
			}
			pcFlags.PcThemeChanged = cmd.Flags().Changed(flagTheme)
			pcFlags.SortColumnChanged = cmd.Flags().Changed(flagSort)
			config.CliApiTokenPath = *pcFlags.ApiTokenPath

			if shouldCheckForUpdates(cmd) {
				checkForUpdatesInBackground()
			}
		},
		PersistentPostRun: func(cmd *cobra.Command, args []string) {
			if updateMsg != nil {
				select {
				case msg, ok := <-updateMsg:
					if ok && msg != "" {
						fmt.Fprint(os.Stderr, msg)
					}
				case <-time.After(500 * time.Millisecond):
					// Don't block exit for too long
				}
			}
		},
		Run: func(cmd *cobra.Command, args []string) {
			runProjectCmd([]string{})
		},
		DisableAutoGenTag: true,
	}
)

var (
	// Saved standard streams for MCP stdio transport
	savedStdin  io.Reader = os.Stdin
	savedStdout io.Writer = os.Stdout
	isMCPStdio  bool      = false
)

func runProjectCmd(args []string) {
	defer func() {
		_ = logFile.Close()
	}()

	// First pass to check for MCP stdio mode
	runner, project := getProjectRunner(args, *pcFlags.NoDependencies, "", []string{})

	// Check if MCP stdio is enabled
	if project != nil && project.MCPServer.IsStdio() {
		isMCPStdio = true
		// Hijack Stdout: redirect os.Stdout to os.Stderr
		// This ensures any fmt.Printf goes to stderr
		os.Stdout = os.Stderr
	}

	if opts.DryRun {
		processNames, _ := runner.GetLexicographicProcessNames()
		fmt.Printf("Validated %d configured processes from %d files.\n", len(processNames), len(opts.FileNames)+len(opts.EnvFileNames))
		os.Exit(0)
	}
	if *pcFlags.IsDetached || *pcFlags.IsDetachedWithTui {
		//placing it here ensures that if the compose.yaml is invalid, the program will exit immediately
		runInDetachedMode()
	}
	err := waitForProjectAndServer(!*pcFlags.IsTuiEnabled, runner, project)
	handleErrorAndExit(err)
}

// Execute adds all child commands to the root command and sets flags appropriately.
// This is called by main.main(). It only needs to happen once to the rootCmd.
func Execute() {

	err := rootCmd.Execute()
	if err != nil {
		os.Exit(1)
	}
}

func init() {
	opts = &loader.LoaderOptions{
		FileNames: []string{},
	}

	nsAdmitter := &admitter.NamespaceAdmitter{}
	opts.AddAdmitter(nsAdmitter)

	rootCmd.Flags().BoolVarP(pcFlags.IsTuiEnabled, "tui", "t", *pcFlags.IsTuiEnabled, "enable TUI (disable with -t=false) (env: "+config.EnvVarNameTui+")")
	rootCmd.Flags().StringArrayVar(pcFlags.ShortcutPaths, "shortcuts", config.GetShortCutsPaths(nil), "paths to shortcut config files to load (env: "+config.EnvVarNameShortcuts+")")
	rootCmd.Flags().BoolVar(pcFlags.KeepTuiOn, "keep-tui", *pcFlags.KeepTuiOn, "keep TUI running even after all processes exit")
	rootCmd.Flags().BoolVar(pcFlags.KeepProjectOn, "keep-project", *pcFlags.KeepProjectOn, "keep the project running even after all processes exit")
	rootCmd.PersistentFlags().BoolVar(pcFlags.NoServer, "no-server", *pcFlags.NoServer, "disable HTTP server (env: "+config.EnvVarNameNoServer+")")
	rootCmd.PersistentFlags().BoolVar(pcFlags.IsOrderedShutdown, "ordered-shutdown", *pcFlags.IsOrderedShutdown, "shut down processes in reverse dependency order")
	rootCmd.Flags().BoolVarP(pcFlags.HideDisabled, "hide-disabled", "d", *pcFlags.HideDisabled, "hide disabled processes (env: "+config.EnvVarHideDisabled+")")
	rootCmd.Flags().VarP(refreshRateFlag{pcFlags.RefreshRate}, "ref-rate", "r", "TUI refresh interval in seconds or as a Go duration string (e.g. 1s)")
	rootCmd.Flags().Var(refreshRateFlag{pcFlags.SlowRefreshRate}, "slow-ref-rate", "Slow(er) refresh interval for resources (CPU, RAM) in seconds or as a Go duration string (e.g. 1s). The value should be higher than --ref-rate")
	rootCmd.PersistentFlags().IntVarP(pcFlags.PortNum, "port", "p", *pcFlags.PortNum, "port number (env: "+config.EnvVarNamePort+")")
	rootCmd.PersistentFlags().StringVarP(pcFlags.Address, "address", "", *pcFlags.Address, "address to listen on (env: "+config.EnvVarNameAddress+")")
	rootCmd.Flags().StringArrayVarP(&opts.FileNames, "config", "f", config.GetConfigDefault(), "path to config files to load (env: "+config.EnvVarNameConfig+")")
	rootCmd.Flags().StringArrayVarP(&opts.EnvFileNames, "env", "e", []string{".env"}, "path to env files to load")
	rootCmd.Flags().StringArrayVarP(&nsAdmitter.EnabledNamespaces, "namespace", "n", config.GetNamespaceDefault(), "run only specified namespaces (default all, env: "+config.EnvVarNameNamespace+")")
	rootCmd.PersistentFlags().StringVarP(pcFlags.LogFile, flagLogFile, "L", *pcFlags.LogFile, "Specify the log file path (env: "+config.LogPathEnvVarName+")")
	rootCmd.PersistentFlags().BoolVar(pcFlags.IsReadOnlyMode, "read-only", *pcFlags.IsReadOnlyMode, "enable read-only mode (env: "+config.EnvVarReadOnlyMode+")")
	rootCmd.Flags().BoolVar(pcFlags.DisableDotEnv, "disable-dotenv", *pcFlags.DisableDotEnv, "disable .env file loading (env: "+config.EnvVarDisableDotEnv+"=1)")
	rootCmd.Flags().BoolVar(pcFlags.IsTuiFullScreen, "tui-fs", *pcFlags.IsTuiFullScreen, "enable TUI full screen (env: "+config.EnvVarTuiFullScreen+"=1)")
	rootCmd.Flags().BoolVar(pcFlags.LogsTruncate, "logs-truncate", *pcFlags.LogsTruncate, "truncate process logs buffer on startup")
	rootCmd.Flags().BoolVar(pcFlags.WithRecursiveMetrics, "recursive-metrics", *pcFlags.WithRecursiveMetrics, "collect metrics recursively (env: "+config.EnvVarWithRecursiveMetrics+")")
	rootCmd.Flags().BoolVar(pcFlags.NoWatch, "no-watch", *pcFlags.NoWatch, "disable file watching, ignoring all 'watch' configuration (env: "+config.EnvVarNoWatch+")")
	rootCmd.Flags().BoolVar(&opts.DryRun, "dry-run", false, "validate the config and exit")
	rootCmd.PersistentFlags().StringVar(pcFlags.ApiTokenPath, "token-file", *pcFlags.ApiTokenPath, "path to a file containing the API token (env: "+config.EnvVarApiTokenPath+")")
	rootCmd.PersistentFlags().BoolVar(pcFlags.LogNoColor, "log-no-color", *pcFlags.LogNoColor, "disable color output in the log file (env: "+config.EnvVarLogNoColor+")")
	rootCmd.Flags().AddFlag(commonFlags.Lookup(flagReverse))
	rootCmd.Flags().AddFlag(commonFlags.Lookup(flagSort))
	rootCmd.Flags().AddFlag(commonFlags.Lookup(flagTheme))

	_ = rootCmd.Flags().MarkDeprecated("keep-tui", "use --keep-project instead")

	if runtime.GOOS != "windows" {
		rootCmd.Flags().BoolVarP(pcFlags.IsDetached, "detached", "D", *pcFlags.IsDetached, "run process-compose in detached mode")
		rootCmd.Flags().BoolVar(pcFlags.IsDetachedWithTui, "detached-with-tui", *pcFlags.IsDetachedWithTui, "run process-compose in detached mode with TUI")
		rootCmd.Flags().BoolVar(pcFlags.DetachOnSuccess, "detach-on-success", *pcFlags.DetachOnSuccess, "detach the process-compose TUI after successful startup. Requires --detached-with-tui")
		rootCmd.PersistentFlags().StringVarP(pcFlags.UnixSocketPath, "unix-socket", "u", config.GetUnixSocketPath(), "path to unix socket (env: "+config.EnvVarUnixSocketPath+")")
		rootCmd.PersistentFlags().BoolVarP(pcFlags.IsUnixSocket, "use-uds", "U", *pcFlags.IsUnixSocket, "use unix domain sockets instead of tcp")
	}
}

func logFatal(err error, format string, args ...any) {
	fmt.Printf(format, args...)
	fmt.Printf(": %v\n", err)
	log.Fatal().Err(err).Msgf(format, args...)
}

func setupLogger() *os.File {
	dirName := path.Dir(*pcFlags.LogFile)
	if err := os.MkdirAll(dirName, 0700); err != nil && !os.IsExist(err) {
		fmt.Printf("Failed to create log directory: %s - %v\n", dirName, err)
		os.Exit(1)
	}
	file, err := os.OpenFile(*pcFlags.LogFile, config.LogFileFlags, config.LogFileMode)
	if err != nil {
		logFatal(err, "Failed to open log file: %s", *pcFlags.LogFile)
	}
	writers := []io.Writer{
		&zerolog.FilteredLevelWriter{

			Level: zerolog.DebugLevel,
			Writer: zerolog.LevelWriterAdapter{Writer: zerolog.ConsoleWriter{
				Out:        file,
				TimeFormat: "06-01-02 15:04:05.000",
				NoColor:    *pcFlags.LogNoColor,
			}},
		},
		&zerolog.FilteredLevelWriter{

			Level: zerolog.FatalLevel,
			Writer: zerolog.LevelWriterAdapter{Writer: zerolog.ConsoleWriter{
				Out:        os.Stderr,
				TimeFormat: "06-01-02 15:04:05.000",
			}},
		},
	}
	writer := zerolog.MultiLevelWriter(writers...)

	// add caller only in debug mode
	if os.Getenv("PC_DEBUG") != "" {
		log.Logger = zerolog.New(writer).With().Timestamp().Caller().Logger()
	} else {
		log.Logger = zerolog.New(writer).With().Timestamp().Logger()
	}
	zerolog.TimeFieldFormat = time.RFC3339Nano

	zerolog.SetGlobalLevel(config.GetLogLevel())

	return file
}

// Logs and exits with a non-zero code if there are any errors.
func handleErrorAndExit(err error) {
	if err != nil {
		log.Error().Err(err).Send()
		var exitErr *app.ExitError
		if errors.As(err, &exitErr) {
			os.Exit(exitErr.Code)
		}
		os.Exit(1)
	}
}

func startHttpServerIfEnabled(useLogger bool, runner *app.ProjectRunner) (*http.Server, error) {
	if !*pcFlags.NoServer {
		if *pcFlags.IsUnixSocket {
			return api.StartHttpServerWithUnixSocket(useLogger, *pcFlags.UnixSocketPath, runner)
		}
		return api.StartHttpServerWithTCP(useLogger, *pcFlags.Address, *pcFlags.PortNum, runner)
	}

	return nil, nil
}

func waitForProjectAndServer(useLogger bool, runner *app.ProjectRunner, project *types.Project) error {
	// Create and start MCP server if enabled
	mcpManager := mcp.NewMCPManager(runner, project.MCPServer, project.Processes)

	if isMCPStdio {
		mcpManager.SetStdio(savedStdin, savedStdout)
	}

	if err := mcpManager.Start(); err != nil {
		return err
	}

	// Keep project running if MCP server is active, so we don't exit if all processes are disabled/MCP
	if mcpManager != nil {
		*pcFlags.KeepProjectOn = true
	}

	server, err := startHttpServerIfEnabled(useLogger, runner)
	if err != nil {
		return err
	}
	// Blocks until shutdown.
	if err = runProject(runner); err != nil {
		return err
	}

	// Stop MCP server
	if err := mcpManager.Stop(); err != nil {
		log.Error().Err(err).Msg("Failed to stop MCP server")
	}

	if server != nil {
		shutdownTimeout := 5 * time.Second
		ctx, cancel := context.WithTimeout(context.Background(), shutdownTimeout)
		defer cancel()
		if err := server.Shutdown(ctx); err != nil {
			return err
		}
	}

	return nil
}

func getClient() *client.PcClient {
	if *pcFlags.IsUnixSocket {
		return client.NewUdsClient(*pcFlags.UnixSocketPath, *pcFlags.LogLength)
	}
	return client.NewTcpClient(*pcFlags.Address, *pcFlags.PortNum, *pcFlags.LogLength)
}

// clientModeAnnotation marks commands that act as clients of a running
// process-compose server; they log to a separate file and skip the update
// check (see PersistentPreRun).
const clientModeAnnotation = "pc-client-mode"

// isClientCmd reports whether the resolved command talks to a running
// process-compose server instead of starting one. Commands opt in with the
// clientModeAnnotation; subcommands inherit it from any annotated parent.
func isClientCmd(cmd *cobra.Command) bool {
	for c := cmd; c != nil; c = c.Parent() {
		if _, ok := c.Annotations[clientModeAnnotation]; ok {
			return true
		}
	}
	return false
}

// isCompletionCmd reports whether cmd is one of the shell completion commands
// that cobra adds itself: the hidden `__complete` (or its `__completeNoDesc`
// alias), which shells run on every <TAB>, or `completion <shell>`, which
// prints the completion script and is often run from shell startup files, as
// in `source <(process-compose completion bash)`.
func isCompletionCmd(cmd *cobra.Command) bool {
	return cmd.Name() == cobra.ShellCompRequestCmd ||
		(cmd.HasParent() && cmd.Parent().Name() == "completion")
}

func isUnixSocketMode(cmd *cobra.Command) bool {
	cobra.OnFinalize()
	return *pcFlags.IsUnixSocket ||
		os.Getenv(config.EnvVarUnixSocketPath) != "" ||
		cmd.Flags().Changed("unix-socket")
}

// refreshRateFlag is a custom flag type for the TUI's refresh rate.
// It accepts both an integer in seconds and a duration string.
type refreshRateFlag struct {
	dst *time.Duration
}

func (f refreshRateFlag) String() string {
	d := *f.dst
	if d%time.Second == 0 {
		return strconv.Itoa(int(d / time.Second))
	}
	return d.String()
}

func (f refreshRateFlag) Set(str string) error {
	i, err := strconv.Atoi(str)
	if err == nil {
		*f.dst = time.Duration(i) * time.Second
		return nil
	}
	d, err := time.ParseDuration(str)
	if err == nil {
		*f.dst = d
		return nil
	}
	return fmt.Errorf(
		"invalid refresh rate %q, must be a duration or an integer in seconds",
		str)
}

func (f refreshRateFlag) Type() string {
	return "duration"
}

// shouldCheckForUpdates reports whether this invocation should query GitHub
// for a newer release. Client commands are skipped: they are short-lived and
// often run from scripts in a loop, and every check spends the machine's
// unauthenticated GitHub API quota (60 requests per hour per IP). Shell
// completion commands are skipped too: they run on every <TAB> or at shell
// startup, and PersistentPostRun would delay them while it waits for the check.
func shouldCheckForUpdates(cmd *cobra.Command) bool {
	if config.CheckForUpdates != "true" || isMCPStdio || isClientCmd(cmd) || isCompletionCmd(cmd) {
		return false
	}
	isVersionUpdate := cmd.Name() == versionUpdateCmd.Name() && cmd.Parent() != nil && cmd.Parent().Name() == versionCmd.Name()
	return !isVersionUpdate
}

func checkForUpdatesInBackground() {
	updateMsg = make(chan string, 1)
	go func() {
		latest, err := updater.GetLatestReleaseName()
		if err != nil {
			close(updateMsg)
			return
		}
		if updater.CompareVersions(config.Version, latest) >= 0 {
			close(updateMsg)
			return
		}
		hint := "process-compose version update"
		if _, err := updater.CheckCanReplace(); err != nil {
			if runtime.GOOS == "windows" {
				hint = "an Administrator shell to run: process-compose version update"
			} else {
				hint = "sudo process-compose version update"
			}
		}
		updateMsg <- fmt.Sprintf("\n\033[33mInfo:\033[0m New version available: %s -> %s. Run '%s'\n",
			config.Version, latest, hint)
	}()
}
