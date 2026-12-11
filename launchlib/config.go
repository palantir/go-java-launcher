// Copyright 2016 Palantir Technologies, Inc.
//
// Licensed under the Apache License, Version 2.0 (the "License");
// you may not use this file except in compliance with the License.
// You may obtain a copy of the License at
//
//     http://www.apache.org/licenses/LICENSE-2.0
//
// Unless required by applicable law or agreed to in writing, software
// distributed under the License is distributed on an "AS IS" BASIS,
// WITHOUT WARRANTIES OR CONDITIONS OF ANY KIND, either express or implied.
// See the License for the specific language governing permissions and
// limitations under the License.

package launchlib

import (
	"fmt"
	"io"
	"os"
	"path"
	"regexp"
	"strconv"
	"strings"

	"github.com/pkg/errors"
	"gopkg.in/validator.v2"
	"gopkg.in/yaml.v2"
)

var (
	processNamePattern = regexp.MustCompile("^[a-z0-9-]+$")
)

type VersionedConfig struct {
	Version int `yaml:"configVersion"`
}

type TypedConfig struct {
	Type string `yaml:"configType"`
}

type JavaConfig struct {
	JavaHome  string   `yaml:"javaHome"`
	MainClass string   `yaml:"mainClass" validate:"nonzero"`
	JvmOpts   []string `yaml:"jvmOpts"`
	Classpath []string `yaml:"classpath" validate:"nonzero"`
}

type StaticLauncherConfig struct {
	TypedConfig `yaml:",inline"`
	JavaConfig  `yaml:",inline"`
	Env         map[string]string `yaml:"env"`
	Executable  string            `yaml:"executable,omitempty"`
	Args        []string          `yaml:"args"`
	Dirs        []string          `yaml:"dirs"`
}

type PrimaryStaticLauncherConfig struct {
	VersionedConfig      `yaml:",inline"`
	ServiceName          string `yaml:"serviceName"`
	StaticLauncherConfig `yaml:",inline"`
	SubProcesses         map[string]StaticLauncherConfig `yaml:"subProcesses"`
}

type CustomLauncherConfig struct {
	TypedConfig             `yaml:",inline"`
	JvmOpts                 []string                   `yaml:"jvmOpts"`
	Env                     map[string]string          `yaml:"env"`
	Experimental            ExperimentalLauncherConfig `yaml:"experimental"`
	DisableContainerSupport bool                       `yaml:"dangerousDisableContainerSupport"`
	HeapPercentage          *float64                   `yaml:"heapPercentage" validate:"gt=0,lte=100"`
	// AllowHeapShrink, when true, omits the launcher-generated -Xms flag in the cgroup-based heap sizing path
	// and removes -XX:+AlwaysPreTouch, allowing the JVM to start with a small heap and grow/shrink dynamically.
	// Only takes effect in container mode (CONTAINER env var set and dangerousDisableContainerSupport is false).
	// The equivalent field under experimental is retained for backwards compatibility with existing overrides;
	// either setting being true enables the behavior.
	AllowHeapShrink bool `yaml:"allowHeapShrink,omitempty"`
	// MinHeapFreeRatio and MaxHeapFreeRatio, when set, add -XX:MinHeapFreeRatio and -XX:MaxHeapFreeRatio to the JVM
	// options in the cgroup-based heap sizing path, replacing any equivalents already present in jvmOpts. Both are
	// integer percentages in [0, 100] and the JVM requires MinHeapFreeRatio <= MaxHeapFreeRatio. They only influence
	// the JVM once the heap is allowed to resize (e.g. with allowHeapShrink: true); with a fixed heap (-Xms == -Xmx)
	// they have no effect. Only takes effect in container mode (CONTAINER env var set and dangerousDisableContainerSupport
	// is false). Exposed as dedicated options so installation-level heap ratio overrides do not replace the product-level
	// jvmOpts list.
	MinHeapFreeRatio *int `yaml:"minHeapFreeRatio,omitempty"`
	MaxHeapFreeRatio *int `yaml:"maxHeapFreeRatio,omitempty"`
	// LimitGCThreads controls GC thread sizing based on cgroup v2 cpu.weight (typically derived from the CPU request in
	// Kubernetes), or cpu.shares on cgroup v1, capped by both runtime.NumCPU() and ceil(CPU quota / period), matching
	// the JVM's container CPU count. The quota comes from cpu.max on cgroup v2 or cpu.cfs_quota_us/cpu.cfs_period_us on
	// cgroup v1. Enabled when unset; set to false to opt out.
	//
	// When enabled in container mode, the launcher adds -XX:ParallelGCThreads derived from these values
	// unless -XX:ParallelGCThreads, -XX:ConcGCThreads, or -XX:ActiveProcessorCount is already set explicitly.
	// Only applies when G1 is explicitly enabled; G1 derives its default ConcGCThreads from ParallelGCThreads.
	LimitGCThreads *bool `yaml:"limitGcThreads,omitempty"`
}

type ExperimentalLauncherConfig struct {
	// Acceptable values are "native" and "jvm". If omitted, the default value is "jvm".
	ExecutionMode ExecutionMode `yaml:"executionMode,omitempty"`
	// NativeImageArguments specifies additional arguments that will be passed to the executable when running in native execution mode.
	NativeImageArguments      []string `yaml:"nativeImageArguments"`
	NativeImageExecutablePath string   `yaml:"nativeImageExecutablePath"`
	// Deprecated: use the top-level allowHeapShrink field on CustomLauncherConfig instead. This field is retained
	// for backwards compatibility with existing overrides that set it under experimental.
	AllowHeapShrink bool `yaml:"allowHeapShrink,omitempty"`
	// Deprecated: use the top-level limitGcThreads field on CustomLauncherConfig instead, which is enabled by default.
	// This field is retained for backwards compatibility with existing overrides that set it under experimental. Since
	// the behavior is now on by default, setting it has no effect; use the top-level field to opt out.
	LimitGCThreads bool `yaml:"limitGcThreads,omitempty"`
	// TrimNativeHeap enables -XX:TrimNativeHeapInterval for services with a cgroup CPU request of at most 4 cores and
	// a max heap of at most 8 GiB, so the JVM periodically returns memory freed into glibc malloc arenas to the OS.
	// Only applies in the cgroup-based heap sizing path. Can also be set with envvar
	// LAUNCHER_EXPERIMENTAL_TRIM_NATIVE_HEAP; a non-empty value overrides this setting.
	TrimNativeHeap bool `yaml:"trimNativeHeap,omitempty"`
	// TrimNativeHeapIntervalSeconds sets the interval used when TrimNativeHeap is enabled. Defaults to 5 seconds when
	// unset. Must be in [1, 4294967], the range of the JVM's millisecond interval. Has no effect unless TrimNativeHeap
	// is enabled.
	TrimNativeHeapIntervalSeconds *int `yaml:"trimNativeHeapIntervalSeconds,omitempty"`
	// PinMallocMmapThreshold adds glibc.malloc.mmap_threshold=131072 to GLIBC_TUNABLES for services with a cgroup CPU
	// request of at most 200m and a max heap of at most 1 GiB. This turns off glibc's dynamic mmap threshold, so large
	// malloc'd blocks go back to the OS when freed instead of staying in the malloc arenas. Only applies in the
	// cgroup-based heap sizing path, and an existing glibc.malloc.mmap_threshold setting is left alone. Can also be set
	// with envvar LAUNCHER_EXPERIMENTAL_PIN_MALLOC_MMAP_THRESHOLD; a non-empty value overrides this setting.
	PinMallocMmapThreshold bool `yaml:"pinMallocMmapThreshold,omitempty"`
	// ZGCCanaryHostnameSuffix replaces the SLS Packaging GC profile options on the host whose name has the
	// configured suffix.
	ZGCCanaryHostnameSuffix string `yaml:"zgcCanaryHostnameSuffix,omitempty"`
}

type PrimaryCustomLauncherConfig struct {
	VersionedConfig      `yaml:",inline"`
	CustomLauncherConfig `yaml:",inline"`
	SubProcesses         map[string]CustomLauncherConfig `yaml:"subProcesses"`
	CgroupsV1            map[string]string               `yaml:"cgroupsV1"`
}

type AllowedLauncherConfigValues struct {
	ConfigTypes    map[string]struct{}
	ConfigVersions map[int]struct{}
	Executables    map[string]struct{}
}

var allowedLauncherConfigs = AllowedLauncherConfigValues{
	ConfigTypes:    map[string]struct{}{"java": {}, "executable": {}},
	ConfigVersions: map[int]struct{}{1: {}},
	Executables: map[string]struct{}{
		"java":           {},
		"postgres":       {},
		"influxd":        {},
		"grafana-server": {},
		"envoy":          {}},
}

type ExecutionMode string

// ExecutionModeNative indicates that the application should be launched as a GraalVM native image executable. ExecutionModeJvm
// indicates that the application should be launched as a JVM application.
const (
	ExecutionModeNative ExecutionMode = "native"
	ExecutionModeJvm    ExecutionMode = "jvm"
)

func GetConfigsFromFiles(
	staticConfigFile string, customConfigFile string, stdout io.Writer) (
	PrimaryStaticLauncherConfig, PrimaryCustomLauncherConfig, error) {
	staticConfig, err := getStaticConfigFromFile(staticConfigFile)
	if err != nil {
		return PrimaryStaticLauncherConfig{}, PrimaryCustomLauncherConfig{}, err
	}

	customConfig, err := getCustomConfigFromFile(customConfigFile, stdout)
	if err != nil {
		return PrimaryStaticLauncherConfig{}, PrimaryCustomLauncherConfig{}, err
	}

	// create empty CustomLauncherConfigs for subProcesses not explicitly defined already
	for name, static := range staticConfig.SubProcesses {
		if _, ok := customConfig.SubProcesses[name]; !ok {
			if customConfig.SubProcesses == nil {
				customConfig.SubProcesses = map[string]CustomLauncherConfig{}
			}

			customConfig.SubProcesses[name] = CustomLauncherConfig{
				Type: static.Type,
			}
		}
	}

	return staticConfig, customConfig, verifyStaticWithCustomConfig(staticConfig, customConfig)
}

func validateSubProcessLimit(numberSubProcesses int) error {
	if numberSubProcesses > 1 {
		return errors.New("only one named subProcesses is currently allowed")
	}
	return nil
}

func validateProcessName(name string) error {
	if !processNamePattern.MatchString(name) {
		return errors.Errorf("process name '%s' does not match required pattern '%s'", name, processNamePattern)
	}
	return nil
}

func parseStaticConfig(yamlString []byte) (PrimaryStaticLauncherConfig, error) {
	var config PrimaryStaticLauncherConfig
	if err := yaml.Unmarshal(yamlString, &config); err != nil {
		return PrimaryStaticLauncherConfig{},
			errors.Wrap(err, "Failed to deserialize Static Launcher Config, please check the syntax of "+
				"your configuration file")
	}

	if err := config.VersionedConfig.validateVersion(allowedLauncherConfigs.ConfigVersions); err != nil {
		return PrimaryStaticLauncherConfig{}, err
	}

	if err := validateProcessName(config.ServiceName); err != nil {
		return PrimaryStaticLauncherConfig{},
			errors.Wrapf(err, "invalid service name '%s' in static config", config.ServiceName)
	}

	if err := validateStaticConfig(&config.StaticLauncherConfig); err != nil {
		return PrimaryStaticLauncherConfig{}, err
	}

	if err := validateSubProcessLimit(len(config.SubProcesses)); err != nil {
		return PrimaryStaticLauncherConfig{}, err
	}

	for name, subProcess := range config.SubProcesses {
		if err := validateProcessName(name); err != nil {
			return PrimaryStaticLauncherConfig{},
				errors.Wrapf(err, "invalid subProcess name '%s' in static config", name)
		}

		if name == config.ServiceName {
			return PrimaryStaticLauncherConfig{},
				errors.Errorf("subProcess name '%s' cannot be the same as ServiceName", name)
		}

		if err := validateStaticConfig(&subProcess); err != nil {
			return PrimaryStaticLauncherConfig{},
				errors.Wrapf(err, "failed to validate subProcess launcher configuration '%s'", name)
		}
	}
	return config, nil
}

func validateStaticConfig(config *StaticLauncherConfig) error {
	if err := config.TypedConfig.validateType(allowedLauncherConfigs.ConfigTypes); err != nil {
		return err
	}

	if config.Type == "java" {
		config.Executable = "java"
		if err := validator.Validate(config.JavaConfig); err != nil {
			return err
		}
	}

	return validateExecutableConfig(config.Executable)
}

func getStaticConfigFromFile(staticConfigFile string) (PrimaryStaticLauncherConfig, error) {
	if staticData, err := os.ReadFile(staticConfigFile); err != nil {
		return PrimaryStaticLauncherConfig{},
			errors.Wrap(err, "Failed to read static config file: "+staticConfigFile)
	} else if staticConfig, err := parseStaticConfig(staticData); err != nil {
		return PrimaryStaticLauncherConfig{}, err
	} else {
		return staticConfig, nil
	}
}

func verifyStaticWithCustomConfig(staticConfig PrimaryStaticLauncherConfig,
	customConfig PrimaryCustomLauncherConfig) error {
	for name := range customConfig.SubProcesses {
		if _, ok := staticConfig.SubProcesses[name]; !ok {
			return errors.Errorf(
				"custom subProcess config '%s' does not exist in the static config file", name)
		}
	}

	for name, subStatic := range staticConfig.SubProcesses {
		if subCustom, ok := customConfig.SubProcesses[name]; !ok {
			return errors.Errorf(
				"no custom config exists for subProcess '%s' defined in the static config file", name)
		} else if subStatic.Type != subCustom.Type {
			return errors.Errorf(
				"custom config for subProcess '%s' has different type '%s' from static type '%s'",
				name, subCustom.Type, subStatic.Type)
		}
	}
	return nil
}

func parseCustomConfig(yamlString []byte) (PrimaryCustomLauncherConfig, error) {
	var config PrimaryCustomLauncherConfig
	if err := yaml.Unmarshal(yamlString, &config); err != nil {
		return PrimaryCustomLauncherConfig{},
			errors.Wrap(err, "Failed to deserialize Custom Launcher Config, please check the syntax of "+
				"your configuration file")
	}

	if err := config.VersionedConfig.validateVersion(allowedLauncherConfigs.ConfigVersions); err != nil {
		return PrimaryCustomLauncherConfig{}, err
	}

	if err := config.TypedConfig.validateType(allowedLauncherConfigs.ConfigTypes); err != nil {
		return PrimaryCustomLauncherConfig{}, err
	}

	if err := validateSubProcessLimit(len(config.SubProcesses)); err != nil {
		return PrimaryCustomLauncherConfig{}, err
	}

	for name, subProcess := range config.SubProcesses {
		if err := validateProcessName(name); err != nil {
			return PrimaryCustomLauncherConfig{}, errors.Wrapf(err, "invalid subProcess name '%s' in "+
				"custom config", name)
		}

		if err := subProcess.TypedConfig.validateType(allowedLauncherConfigs.ConfigTypes); err != nil {
			return PrimaryCustomLauncherConfig{}, errors.Wrapf(err, "invalid launch config in custom "+
				"subProcess config %s", name)
		}

		if err := validateHeapFreeRatio(subProcess); err != nil {
			return PrimaryCustomLauncherConfig{}, errors.Wrapf(err, "invalid heap free ratio config in custom "+
				"subProcess config %s", name)
		}

		if err := validateTrimNativeHeapInterval(subProcess); err != nil {
			return PrimaryCustomLauncherConfig{}, errors.Wrapf(err, "invalid experimental config in custom "+
				"subProcess config %s", name)
		}
	}
	if err := validateExecutionMode(config.Experimental.ExecutionMode); err != nil {
		return PrimaryCustomLauncherConfig{}, err
	}
	if err := validateHeapFreeRatio(config.CustomLauncherConfig); err != nil {
		return PrimaryCustomLauncherConfig{}, err
	}
	if err := validateTrimNativeHeapInterval(config.CustomLauncherConfig); err != nil {
		return PrimaryCustomLauncherConfig{}, err
	}
	return config, nil
}

// validateTrimNativeHeapInterval rejects intervals the JVM would refuse at startup. The JVM flag is a uint in
// milliseconds, and 0 would disable trimming rather than mean "use the default".
func validateTrimNativeHeapInterval(config CustomLauncherConfig) error {
	interval := config.Experimental.TrimNativeHeapIntervalSeconds
	if interval != nil && (*interval < 1 || *interval > trimNativeHeapMaxIntervalSeconds) {
		return errors.Errorf("trimNativeHeapIntervalSeconds must be in [1, %d], found %d",
			trimNativeHeapMaxIntervalSeconds, *interval)
	}
	return nil
}

// validateHeapFreeRatio validates the bounds of each dedicated heap free ratio setting and compares them when both
// are set. It does not inspect jvmOpts, so the JVM validates pairs that combine a dedicated setting with a jvmOpts
// entry for the other ratio. These checks are performed directly because CustomLauncherConfig is not passed to
// validator.Validate.
func validateHeapFreeRatio(config CustomLauncherConfig) error {
	if config.MinHeapFreeRatio != nil && (*config.MinHeapFreeRatio < 0 || *config.MinHeapFreeRatio > 100) {
		return errors.Errorf("minHeapFreeRatio must be in [0, 100], found %d", *config.MinHeapFreeRatio)
	}
	if config.MaxHeapFreeRatio != nil && (*config.MaxHeapFreeRatio < 0 || *config.MaxHeapFreeRatio > 100) {
		return errors.Errorf("maxHeapFreeRatio must be in [0, 100], found %d", *config.MaxHeapFreeRatio)
	}
	if config.MinHeapFreeRatio != nil && config.MaxHeapFreeRatio != nil &&
		*config.MinHeapFreeRatio > *config.MaxHeapFreeRatio {
		return errors.Errorf("minHeapFreeRatio (%d) must be less than or equal to maxHeapFreeRatio (%d)",
			*config.MinHeapFreeRatio, *config.MaxHeapFreeRatio)
	}
	return nil
}

func getCustomConfigFromFile(customConfigFile string, stdout io.Writer) (PrimaryCustomLauncherConfig, error) {
	if customData, err := os.ReadFile(customConfigFile); err != nil {
		_, _ = fmt.Fprintf(stdout, "Failed to read custom config file, assuming no custom config: %s\n",
			customConfigFile)
		return PrimaryCustomLauncherConfig{}, nil
	} else if customConfig, err := parseCustomConfig(customData); err != nil {
		return PrimaryCustomLauncherConfig{}, err
	} else {
		return customConfig, nil
	}
}

func (config *VersionedConfig) validateVersion(allowedVersions map[int]struct{}) error {
	if _, ok := allowedVersions[config.Version]; !ok {
		return fmt.Errorf("Can handle configVersion=%v only, found %d",
			toString(convertMap(allowedVersions)), config.Version)
	}
	return nil
}

func (config *TypedConfig) validateType(allowedTypes map[string]struct{}) error {
	if _, ok := allowedTypes[config.Type]; !ok {
		return fmt.Errorf("Can handle configType=%v only, found %s",
			toString(allowedTypes), config.Type)
	}
	return nil
}

func validateExecutableConfig(executable string) error {
	if executable == "" {
		return errors.New("Config type \"executable\" requires top-level \"executable:\" value")
	}
	if _, ok := allowedLauncherConfigs.Executables[path.Base(executable)]; !ok {
		return fmt.Errorf("Can handle executable=%v only, found %v",
			toString(allowedLauncherConfigs.Executables), executable)
	}
	return nil
}

func toString(inputMap map[string]struct{}) string {
	collection := make([]string, 0, len(inputMap))
	for k := range inputMap {
		collection = append(collection, k)
	}
	return "{" + strings.Join(collection, ", ") + "}"
}

func convertMap(intMap map[int]struct{}) map[string]struct{} {
	stringMap := make(map[string]struct{})
	for k, v := range intMap {
		stringMap[strconv.Itoa(k)] = v
	}
	return stringMap
}

func validateExecutionMode(mode ExecutionMode) error {
	if mode == "" {
		return nil
	}
	if mode != ExecutionModeNative && mode != ExecutionModeJvm {
		return fmt.Errorf("experimental.executionMode must be one of {'%s', '%s'} (default '%s') found '%s'", ExecutionModeNative, ExecutionModeJvm, ExecutionModeJvm, mode)
	}
	return nil
}
