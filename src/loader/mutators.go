package loader

import (
	"fmt"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"syscall"

	"github.com/f1bonacc1/process-compose/src/command"
	"github.com/f1bonacc1/process-compose/src/config"
	"github.com/f1bonacc1/process-compose/src/templater"
	"github.com/f1bonacc1/process-compose/src/types"
	"github.com/rs/zerolog/log"
)

type mutatorFunc func(p *types.Project)
type mutatorFuncE func(p *types.Project) error

func applyWithErr(p *types.Project, m ...mutatorFuncE) error {
	for _, mut := range m {
		if err := mut(p); err != nil {
			return err
		}
	}
	return nil
}

func apply(p *types.Project, m ...mutatorFunc) {
	for _, mut := range m {
		mut(p)
	}
}

func setDefaultShell(p *types.Project) {
	if p.ShellConfig == nil {
		p.ShellConfig = command.DefaultShellConfig()
	} else if p.ShellConfig.ElevatedShellCmd == "" || p.ShellConfig.ElevatedShellArg == "" {
		shell := command.DefaultShellConfig()
		p.ShellConfig.ElevatedShellCmd = shell.ElevatedShellCmd
		p.ShellConfig.ElevatedShellArg = shell.ElevatedShellArg
	}
	log.Info().Msgf("Global shell command: %s %s", p.ShellConfig.ShellCommand, p.ShellConfig.ShellArgument)
}

// setDefaultLogLength runs on the merged project: a default set on each file
// would override the log_length of the files merged before it.
func setDefaultLogLength(p *types.Project) {
	if p.LogLength == 0 {
		p.LogLength = defaultLogLength
	}
}

func assignDefaultProcessValues(p *types.Project) {
	if p.Processes == nil {
		p.Processes = make(map[string]types.ProcessConfig)
	}
	for name, proc := range p.Processes {
		proc.Namespace = proc.Namespace.Normalized()
		if proc.Replicas == 0 {
			proc.Replicas = 1
		}
		if proc.LaunchTimeout < 1 {
			proc.LaunchTimeout = types.DefaultLaunchTimeout
		}
		if proc.ShutDownParams.Signal == 0 {
			proc.ShutDownParams.Signal = int(syscall.SIGTERM)
		}
		proc.Name = name
		p.Processes[name] = proc
	}
}

// this function is used only in extended projects to assign the location of the compose.yaml as the working dir
func copyWorkingDirToProcesses(p *types.Project, wd string) {
	for name, proc := range p.Processes {
		if proc.WorkingDir == "" {
			proc.WorkingDir = wd
			p.Processes[name] = proc
		} else if !filepath.IsAbs(proc.WorkingDir) {
			proc.WorkingDir = filepath.Join(wd, proc.WorkingDir)
			p.Processes[name] = proc
		}
	}
}

// resolveWatchPaths makes every watch path absolute, resolving a relative one
// against the process working dir (falling back to the current directory, which
// is where a process without a working_dir runs). Mirrors how
// copyWorkingDirToProbes anchors exec probes.
//
// Resolution happens at load time so the watcher is handed unambiguous roots,
// and so the absolute paths are baked into OriginalConfig - which ScaleProcess
// replays verbatim to build replicas.
func resolveWatchPaths(p *types.Project) {
	cwd := ""
	for name, proc := range p.Processes {
		if !proc.Watch.IsEnabled() {
			continue
		}
		base := proc.WorkingDir
		if base == "" {
			if cwd == "" {
				var err error
				if cwd, err = os.Getwd(); err != nil {
					log.Error().Err(err).Msgf("failed to resolve watch paths for process %s", name)
					continue
				}
			}
			base = cwd
		}
		for i, watchPath := range proc.Watch.Paths {
			if watchPath.Path == "" {
				continue
			}
			if !filepath.IsAbs(watchPath.Path) {
				proc.Watch.Paths[i].Path = filepath.Join(base, watchPath.Path)
			} else {
				proc.Watch.Paths[i].Path = filepath.Clean(watchPath.Path)
			}
		}
		p.Processes[name] = proc
	}
}

// Exec Probes should use the same working dir if not specified otherwise
func copyWorkingDirToProbes(p *types.Project) {
	for name, proc := range p.Processes {
		if proc.LivenessProbe != nil &&
			proc.LivenessProbe.Exec != nil &&
			proc.LivenessProbe.Exec.WorkingDir == "" {
			proc.LivenessProbe.Exec.WorkingDir = proc.WorkingDir
		}
		if proc.ReadinessProbe != nil &&
			proc.ReadinessProbe.Exec != nil &&
			proc.ReadinessProbe.Exec.WorkingDir == "" {
			proc.ReadinessProbe.Exec.WorkingDir = proc.WorkingDir
		}
		if proc.MetricsProbe != nil &&
			proc.MetricsProbe.Exec != nil &&
			proc.MetricsProbe.Exec.WorkingDir == "" {
			proc.MetricsProbe.Exec.WorkingDir = proc.WorkingDir
		}
		p.Processes[name] = proc
	}
}

func cloneReplicas(p *types.Project) {
	groupReplicas := make(map[string][]string)
	procsToAdd := make([]types.ProcessConfig, 0)
	procsToDel := make([]string, 0)
	for name, proc := range p.Processes {
		if proc.Replicas > 1 {
			procsToDel = append(procsToDel, name)
		}
		for replica := 0; replica < proc.Replicas; replica++ {
			newProc := cloneProcess(&proc)
			newProc.ReplicaNum = replica
			repName := newProc.CalculateReplicaName()
			newProc.ReplicaName = repName
			groupReplicas[name] = append(groupReplicas[name], repName)
			if proc.Replicas == 1 {
				// Even if replicas == 1, we use newProc to ensure
				// it has its own memory separate from any other references.
				p.Processes[repName] = *newProc
			} else {
				procsToAdd = append(procsToAdd, *newProc)
			}
		}
	}
	for _, name := range procsToDel {
		delete(p.Processes, name)
	}
	for _, proc := range procsToAdd {
		p.Processes[proc.ReplicaName] = proc
	}

	// dependency rewrite when replicas are present
	for name, proc := range p.Processes {
		if len(proc.DependsOn) == 0 {
			continue
		}
		newDependsOn := make(types.DependsOnConfig)
		for depName, depConf := range proc.DependsOn {
			if replicas, ok := groupReplicas[depName]; ok && len(replicas) > 1 {
				for _, replicaName := range replicas {
					// if the user explicitly addressed this replica, dont overwrite it
					if _, exists := proc.DependsOn[replicaName]; !exists {
						newDependsOn[replicaName] = cloneDependency(depConf)
					}
				}
			} else {
				newDependsOn[depName] = cloneDependency(depConf)
			}
		}
		proc.DependsOn = newDependsOn
		p.Processes[name] = proc
	}
}

func cloneProcess(proc *types.ProcessConfig) *types.ProcessConfig {
	// 1. Create a copy of the struct (Shallow copy)
	newProc := *proc

	// 2. DEEP COPY the Vars Map
	newProc.Vars = maps.Clone(proc.Vars)

	// 3. DEEP COPY the DependsOn Map
	newProc.DependsOn = cloneDependencies(proc.DependsOn)

	// 4. DEEP COPY the Environment Slices
	newProc.Environment = slices.Clone(proc.Environment)
	newProc.Args = slices.Clone(proc.Args)
	newProc.Entrypoint = slices.Clone(proc.Entrypoint)

	// 5. DEEP COPY the Watch config, so per-replica path resolution doesn't
	// mutate every other replica through a shared pointer.
	newProc.Watch = proc.Watch.Clone()

	// 6. DEEP COPY the probes and the logger config, for the same reason: their
	// fields are template-rendered per replica, so sharing one pointer would
	// give every replica the values rendered for whichever replica the loader
	// happened to visit first.
	newProc.LivenessProbe = proc.LivenessProbe.Clone()
	newProc.ReadinessProbe = proc.ReadinessProbe.Clone()
	newProc.MetricsProbe = proc.MetricsProbe.Clone()
	newProc.LoggerConfig = proc.LoggerConfig.Clone()

	return &newProc
}

func cloneDependencies(deps types.DependsOnConfig) types.DependsOnConfig {
	if deps == nil {
		return nil
	}
	newDeps := make(types.DependsOnConfig, len(deps))
	for k, v := range deps {
		newDeps[k] = cloneDependency(v)
	}
	return newDeps
}

func cloneDependency(dep types.ProcessDependency) types.ProcessDependency {
	newDep := dep
	if dep.Extensions != nil {
		newDep.Extensions = maps.Clone(dep.Extensions)
	}
	return newDep
}

func assignExecutableAndArgs(p *types.Project) {
	elevatedShellArg := p.GetElevatedShellArg()
	for name, proc := range p.Processes {
		proc.AssignProcessExecutableAndArgs(p.ShellConfig, elevatedShellArg)

		p.Processes[name] = proc
	}
}

func renderTemplates(p *types.Project) error {
	tpl := templater.New(p.Vars)
	for name, proc := range p.Processes {
		tpl.RenderProcess(&proc)

		if tpl.GetError() != nil {
			if field := tpl.GetErrorField(); field != "" {
				return fmt.Errorf("error rendering template for process %s, field %s: %w", name, field, tpl.GetError())
			}
			return fmt.Errorf("error rendering template for process %s: %w", name, tpl.GetError())
		}
		p.Processes[name] = proc
	}
	return nil
}

func convertStrDisabledToBool(p *types.Project) {
	for name, proc := range p.Processes {
		switch proc.IsDisabled {
		case "false":
			proc.Disabled = false
		case "true":
			proc.Disabled = true
		}
		p.Processes[name] = proc
	}
}

func disableProcsInEnv(p *types.Project) {
	procsToDisable := os.Getenv(config.EnvVarDisabledProcs)
	if procsToDisable == "" {
		return
	}
	disabledProcs := make(map[string]bool)
	for name := range strings.SplitSeq(procsToDisable, ",") {
		disabledProcs[strings.TrimSpace(name)] = true
	}
	for name, proc := range p.Processes {
		// The replicas of a scaled process are listed by their replica names
		// (proc-0, proc-1), so check the configured name as well.
		if disabledProcs[name] || disabledProcs[proc.Name] {
			proc.Disabled = true
		}
		p.Processes[name] = proc
	}
}
