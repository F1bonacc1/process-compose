package loader

import (
	"dario.cat/mergo"
	"fmt"
	"github.com/f1bonacc1/process-compose/src/types"
	"reflect"
	"sort"
	"strings"
)

type specials struct {
	m map[reflect.Type]func(dst, src reflect.Value) error
}

var processSpecials = &specials{
	m: map[reflect.Type]func(dst, src reflect.Value) error{
		reflect.TypeFor[types.Environment](): mergeSlice(toEnvVarMap, toEnvVarSlice),
		// namespaces are overridden as a whole, not appended to
		reflect.TypeFor[types.Namespaces](): func(dst, src reflect.Value) error {
			if src.Len() > 0 {
				dst.Set(src)
			}
			return nil
		},
		// watch paths are overridden as a whole. mergeProcess uses
		// WithAppendSlice, so without this an override file would add its paths
		// to the base ones instead of replacing them - leaving no way to narrow
		// a watch in an override.
		reflect.TypeFor[[]types.WatchPath](): func(dst, src reflect.Value) error {
			if src.Len() > 0 {
				dst.Set(src)
			}
			return nil
		},
	},
}

var projectSpecials = &specials{
	m: map[reflect.Type]func(dst, src reflect.Value) error{
		reflect.TypeFor[types.Environment](): mergeSlice(toEnvVarMap, toEnvVarSlice),
		reflect.TypeFor[types.Processes]():   specialProcessesMerge,
		// mergo replaces a map entry whole, so an override setting only
		// max_concurrent_startups would drop the base startup_timeout.
		reflect.TypeFor[types.NamespacesConfig](): mergeNamespacesConfig,
	},
}

func mergeNamespacesConfig(dst, src reflect.Value) error {
	base, ok := dst.Interface().(types.NamespacesConfig)
	if !ok {
		return fmt.Errorf("invalid type: %+v", dst)
	}
	override, ok := src.Interface().(types.NamespacesConfig)
	if !ok {
		return fmt.Errorf("invalid type: %+v", src)
	}
	if len(override) == 0 {
		return nil
	}
	if base == nil {
		base = types.NamespacesConfig{}
	}
	for ns, cfg := range override {
		merged := base[ns]
		if err := mergo.Merge(&merged, cfg, mergo.WithOverride); err != nil {
			return fmt.Errorf("cannot merge namespace %s - %v", ns, err)
		}
		base[ns] = merged
	}
	dst.Set(reflect.ValueOf(base))
	return nil
}

func (s *specials) Transformer(t reflect.Type) func(dst, src reflect.Value) error {
	if fn, ok := s.m[t]; ok {
		return fn
	}
	return nil
}

type toMapFn func(s any) (map[any]any, error)
type writeValueFromMapFn func(reflect.Value, map[any]any) error

func mergeSlice(toMap toMapFn, writeValue writeValueFromMapFn) func(dst, src reflect.Value) error {
	return func(dst, src reflect.Value) error {
		dstMap, err := sliceToMap(toMap, dst)
		if err != nil {
			return err
		}
		srcMap, err := sliceToMap(toMap, src)
		if err != nil {
			return err
		}
		if err := mergo.Map(&dstMap, srcMap, mergo.WithOverride); err != nil {
			return err
		}
		return writeValue(dst, dstMap)
	}
}

func sliceToMap(toMap toMapFn, v reflect.Value) (map[any]any, error) {
	// check if valid
	if !v.IsValid() {
		return nil, fmt.Errorf("invalid value : %+v", v)
	}
	return toMap(v.Interface())
}

func toEnvVarMap(s any) (map[any]any, error) {
	envVars, ok := s.(types.Environment)
	if !ok {
		return nil, fmt.Errorf("not an Environment slice: %v", s)
	}
	m := map[any]any{}
	for _, v := range envVars {
		kv := strings.SplitN(v, "=", 2)
		if len(kv) == 2 {
			m[kv[0]] = kv[1]
		}
	}
	return m, nil
}

func toEnvVarSlice(dst reflect.Value, m map[any]any) error {
	var s types.Environment
	for k, v := range m {
		kv := fmt.Sprintf("%s=%s", k.(string), v.(string))
		s = append(s, kv)
	}
	sort.Strings(s)
	dst.Set(reflect.ValueOf(s))
	return nil
}

func merge(opts *LoaderOptions) (*types.Project, error) {
	base := opts.projects[0]
	for i, override := range opts.projects[1:] {
		if err := mergeProjects(base, override); err != nil {
			return base, fmt.Errorf("cannot merge projects from %s - %v", opts.FileNames[i], err)
		}
	}
	return base, nil
}

func specialProcessesMerge(dst, src reflect.Value) error {
	if !dst.IsValid() {
		return fmt.Errorf("invalid value: %+v", dst)
	}
	if !src.IsValid() {
		return fmt.Errorf("invalid value: %+v", src)
	}
	var (
		dstProc types.Processes
		srcProc types.Processes
		ok      bool
	)
	if dstProc, ok = dst.Interface().(types.Processes); !ok {
		return fmt.Errorf("invalid type: %+v", dst)
	}
	if srcProc, ok = src.Interface().(types.Processes); !ok {
		return fmt.Errorf("invalid type: %+v", src)
	}
	merged, err := mergeProcesses(dstProc, srcProc)
	dst.Set(reflect.ValueOf(merged))
	return err
}
func mergeProcesses(base, override types.Processes) (types.Processes, error) {
	for name, overrideProcess := range override {
		if baseProcess, ok := base[name]; ok {
			merged, err := mergeProcess(&baseProcess, &overrideProcess)
			if err != nil {
				return nil, fmt.Errorf("cannot merge process %s - %v", name, err)
			}
			base[name] = *merged
			continue
		}
		base[name] = overrideProcess
	}

	return base, nil
}

func mergeProcess(base, override *types.ProcessConfig) (*types.ProcessConfig, error) {
	if err := mergo.Merge(base, override,
		mergo.WithAppendSlice,
		mergo.WithOverride,
		mergo.WithTransformers(processSpecials)); err != nil {
		return nil, err
	}

	return base, nil
}

func mergeProjects(base, override *types.Project) error {
	if err := mergo.Merge(base, override,
		mergo.WithAppendSlice,
		mergo.WithOverride,
		mergo.WithTransformers(projectSpecials)); err != nil {
		return err
	}
	return nil
}
