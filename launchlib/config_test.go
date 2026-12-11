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
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestParseStaticConfig(t *testing.T) {
	for i, currCase := range []struct {
		name string
		data string
		want PrimaryStaticLauncherConfig
	}{
		{
			name: "java static config",
			data: `
configType: java
configVersion: 1
serviceName: primary
mainClass: mainClass
javaHome: javaHome
env:
  SOME_ENV_VAR: /etc/profile
  OTHER_ENV_VAR: /etc/redhat-release
classpath:
  - classpath1
  - classpath2
jvmOpts:
  - jvmOpt1
  - jvmOpt2
args:
  - arg1
  - arg2
`,
			want: PrimaryStaticLauncherConfig{
				VersionedConfig: VersionedConfig{
					Version: 1,
				},
				ServiceName: "primary",
				StaticLauncherConfig: StaticLauncherConfig{
					TypedConfig: TypedConfig{
						Type: "java",
					},
					Env: map[string]string{
						"SOME_ENV_VAR":  "/etc/profile",
						"OTHER_ENV_VAR": "/etc/redhat-release",
					},
					Executable: "java",
					Args:       []string{"arg1", "arg2"},
					JavaConfig: JavaConfig{
						MainClass: "mainClass",
						JavaHome:  "javaHome",
						Classpath: []string{"classpath1", "classpath2"},
						JvmOpts:   []string{"jvmOpt1", "jvmOpt2"},
					},
				},
			},
		},
		{
			name: "executable static config",
			data: `
configType: executable
configVersion: 1
serviceName: foo
executable: /usr/bin/postgres
env:
  SOME_ENV_VAR: /etc/profile
  OTHER_ENV_VAR: /etc/redhat-release
args:
  - arg1
  - arg2
`,
			want: PrimaryStaticLauncherConfig{
				VersionedConfig: VersionedConfig{
					Version: 1,
				},
				ServiceName: "foo",
				StaticLauncherConfig: StaticLauncherConfig{
					TypedConfig: TypedConfig{
						Type: "executable",
					},
					Env: map[string]string{
						"SOME_ENV_VAR":  "/etc/profile",
						"OTHER_ENV_VAR": "/etc/redhat-release",
					},
					Executable: "/usr/bin/postgres",
					Args:       []string{"arg1", "arg2"},
				},
			},
		},
		{
			name: "with subProcess config",
			data: `
configType: executable
configVersion: 1
serviceName: primary
executable: /usr/bin/postgres
env:
  SOME_ENV_VAR: /etc/profile
  OTHER_ENV_VAR: /etc/redhat-release
args:
  - arg1
  - arg2
subProcesses:
  envoy:
    configType: executable
    executable: /etc/envoy/envoy
    args:
      - arg3
`,
			want: PrimaryStaticLauncherConfig{
				VersionedConfig: VersionedConfig{
					Version: 1,
				},
				ServiceName: "primary",
				StaticLauncherConfig: StaticLauncherConfig{
					TypedConfig: TypedConfig{
						Type: "executable",
					},
					Env: map[string]string{
						"SOME_ENV_VAR":  "/etc/profile",
						"OTHER_ENV_VAR": "/etc/redhat-release",
					},
					Executable: "/usr/bin/postgres",
					Args:       []string{"arg1", "arg2"},
				},
				SubProcesses: map[string]StaticLauncherConfig{
					"envoy": {
						TypedConfig: TypedConfig{
							Type: "executable",
						},
						Executable: "/etc/envoy/envoy",
						Args:       []string{"arg3"},
					},
				},
			},
		},
	} {
		got, _ := parseStaticConfig([]byte(currCase.data))
		assert.Equal(t, currCase.want, got, "Case %d: %s", i, currCase.name)
	}
}

func TestParseCustomConfig(t *testing.T) {
	for i, currCase := range []struct {
		name string
		data string
		want PrimaryCustomLauncherConfig
	}{
		{
			name: "java custom config",
			data: `
configType: java
configVersion: 1
env:
  SOME_ENV_VAR: /etc/profile
  OTHER_ENV_VAR: /etc/redhat-release
jvmOpts:
  - jvmOpt1
  - jvmOpt2
`,
			want: PrimaryCustomLauncherConfig{
				VersionedConfig: VersionedConfig{
					Version: 1,
				},
				CustomLauncherConfig: CustomLauncherConfig{
					TypedConfig: TypedConfig{
						Type: "java",
					},
					Env: map[string]string{
						"SOME_ENV_VAR":  "/etc/profile",
						"OTHER_ENV_VAR": "/etc/redhat-release",
					},
					JvmOpts:                 []string{"jvmOpt1", "jvmOpt2"},
					DisableContainerSupport: false,
					HeapPercentage:          nil,
					Experimental:            ExperimentalLauncherConfig{},
				},
			},
		},
		{
			name: "java custom config without env",
			data: `
configType: java
configVersion: 1
jvmOpts:
  - jvmOpt1
  - jvmOpt2
`,
			want: PrimaryCustomLauncherConfig{
				VersionedConfig: VersionedConfig{
					Version: 1,
				},
				CustomLauncherConfig: CustomLauncherConfig{
					TypedConfig: TypedConfig{
						Type: "java",
					},
					JvmOpts:      []string{"jvmOpt1", "jvmOpt2"},
					Experimental: ExperimentalLauncherConfig{},
				},
			},
		},
		{
			name: "java custom config with env placeholder v1",
			data: `
configType: java
configVersion: 1
env:
  SOME_ENV_VAR: '{{CWD}}/etc/profile'
jvmOpts:
  - jvmOpt1
  - jvmOpt2
`,
			want: PrimaryCustomLauncherConfig{
				VersionedConfig: VersionedConfig{
					Version: 1,
				},
				CustomLauncherConfig: CustomLauncherConfig{
					TypedConfig: TypedConfig{
						Type: "java",
					},
					Env: map[string]string{
						"SOME_ENV_VAR": "{{CWD}}/etc/profile",
					},
					JvmOpts:      []string{"jvmOpt1", "jvmOpt2"},
					Experimental: ExperimentalLauncherConfig{},
				},
			},
		},
		{
			name: "java custom config with subProcess",
			data: `
configType: java
configVersion: 1
env:
  SOME_ENV_VAR: '{{CWD}}/etc/profile'
jvmOpts:
  - jvmOpt1
  - jvmOpt2
cgroupsV1:
  memory: groupA
  cpuset: groupB
subProcesses:
  envoy:
    configType: executable
    env:
      LOG_LEVEL: info
`,
			want: PrimaryCustomLauncherConfig{
				VersionedConfig: VersionedConfig{
					Version: 1,
				},
				CgroupsV1: map[string]string{
					"memory": "groupA",
					"cpuset": "groupB",
				},
				CustomLauncherConfig: CustomLauncherConfig{
					TypedConfig: TypedConfig{
						Type: "java",
					},
					Env: map[string]string{
						"SOME_ENV_VAR": "{{CWD}}/etc/profile",
					},
					JvmOpts:      []string{"jvmOpt1", "jvmOpt2"},
					Experimental: ExperimentalLauncherConfig{},
				},
				SubProcesses: map[string]CustomLauncherConfig{
					"envoy": {
						TypedConfig: TypedConfig{
							Type: "executable",
						},
						Env: map[string]string{
							"LOG_LEVEL": "info",
						},
					},
				},
			},
		},
		{
			name: "java custom config with container support disabled",
			data: `
configType: java
configVersion: 1
jvmOpts:
  - jvmOpt1
  - jvmOpt2
dangerousDisableContainerSupport: true
heapPercentage: 75
`,
			want: PrimaryCustomLauncherConfig{
				VersionedConfig: VersionedConfig{
					Version: 1,
				},
				CustomLauncherConfig: CustomLauncherConfig{
					TypedConfig: TypedConfig{
						Type: "java",
					},
					JvmOpts:                 []string{"jvmOpt1", "jvmOpt2"},
					DisableContainerSupport: true,
					HeapPercentage:          new(75.0),
					Experimental:            ExperimentalLauncherConfig{},
				},
			},
		},
		{
			name: "executable custom config",
			data: `
configType: executable
configVersion: 1
env:
  SOME_ENV_VAR: /etc/profile
  OTHER_ENV_VAR: /etc/redhat-release
`,
			want: PrimaryCustomLauncherConfig{
				VersionedConfig: VersionedConfig{
					Version: 1,
				},
				CustomLauncherConfig: CustomLauncherConfig{
					TypedConfig: TypedConfig{
						Type: "executable",
					},
					Env: map[string]string{
						"SOME_ENV_VAR":  "/etc/profile",
						"OTHER_ENV_VAR": "/etc/redhat-release",
					},
					Experimental: ExperimentalLauncherConfig{},
				},
			},
		},
		{
			name: "nonexistent key",
			data: `
configType: executable
configVersion: 1
nonexistentKey: value
env:
  SOME_ENV_VAR: /etc/profile
  OTHER_ENV_VAR: /etc/redhat-release
`,
			want: PrimaryCustomLauncherConfig{
				VersionedConfig: VersionedConfig{
					Version: 1,
				},
				CustomLauncherConfig: CustomLauncherConfig{
					TypedConfig: TypedConfig{
						Type: "executable",
					},
					Env: map[string]string{
						"SOME_ENV_VAR":  "/etc/profile",
						"OTHER_ENV_VAR": "/etc/redhat-release",
					},
					Experimental: ExperimentalLauncherConfig{},
				},
			},
		},
		{
			name: "experimental limitGcThreads is parsed",
			data: `
configType: java
configVersion: 1
experimental:
  limitGcThreads: true
`,
			want: PrimaryCustomLauncherConfig{
				VersionedConfig: VersionedConfig{
					Version: 1,
				},
				CustomLauncherConfig: CustomLauncherConfig{
					TypedConfig: TypedConfig{
						Type: "java",
					},
					Experimental: ExperimentalLauncherConfig{
						LimitGCThreads: true,
					},
				},
			},
		},
		{
			name: "top-level limitGcThreads is parsed",
			data: `
configType: java
configVersion: 1
limitGcThreads: false
`,
			want: PrimaryCustomLauncherConfig{
				VersionedConfig: VersionedConfig{
					Version: 1,
				},
				CustomLauncherConfig: CustomLauncherConfig{
					TypedConfig: TypedConfig{
						Type: "java",
					},
					LimitGCThreads: new(false),
				},
			},
		},
		{
			name: "allowHeapShrink is parsed",
			data: `
configType: java
configVersion: 1
experimental:
  allowHeapShrink: true
`,
			want: PrimaryCustomLauncherConfig{
				VersionedConfig: VersionedConfig{
					Version: 1,
				},
				CustomLauncherConfig: CustomLauncherConfig{
					TypedConfig: TypedConfig{
						Type: "java",
					},
					Experimental: ExperimentalLauncherConfig{
						AllowHeapShrink: true,
					},
				},
			},
		},
		{
			name: "top-level allowHeapShrink is parsed",
			data: `
configType: java
configVersion: 1
allowHeapShrink: true
`,
			want: PrimaryCustomLauncherConfig{
				VersionedConfig: VersionedConfig{
					Version: 1,
				},
				CustomLauncherConfig: CustomLauncherConfig{
					TypedConfig: TypedConfig{
						Type: "java",
					},
					AllowHeapShrink: true,
				},
			},
		},
		{
			name: "min and max heap free ratio are parsed",
			data: `
configType: java
configVersion: 1
minHeapFreeRatio: 20
maxHeapFreeRatio: 40
`,
			want: PrimaryCustomLauncherConfig{
				VersionedConfig: VersionedConfig{
					Version: 1,
				},
				CustomLauncherConfig: CustomLauncherConfig{
					TypedConfig: TypedConfig{
						Type: "java",
					},
					MinHeapFreeRatio: new(20),
					MaxHeapFreeRatio: new(40),
				},
			},
		},
		{
			name: "executionMode is parsed",
			data: `
configType: java
configVersion: 1
experimental:
  executionMode: native
  nativeImageExecutablePath: /service/bin/my-application-native
  nativeImageArguments:
    - arg1
    - arg2
env:
  SOME_ENV_VAR: /etc/profile
  OTHER_ENV_VAR: /etc/redhat-release
`,
			want: PrimaryCustomLauncherConfig{
				VersionedConfig: VersionedConfig{
					Version: 1,
				},
				CustomLauncherConfig: CustomLauncherConfig{
					TypedConfig: TypedConfig{
						Type: "java",
					},
					Env: map[string]string{
						"SOME_ENV_VAR":  "/etc/profile",
						"OTHER_ENV_VAR": "/etc/redhat-release",
					},
					Experimental: ExperimentalLauncherConfig{
						ExecutionMode:             ExecutionModeNative,
						NativeImageExecutablePath: "/service/bin/my-application-native",
						NativeImageArguments:      []string{"arg1", "arg2"},
					},
				},
			},
		},
		{
			name: "ZGC canary is parsed",
			data: `
configType: java
configVersion: 1
experimental:
  zgcCanaryHostnameSuffix: "-1-0"
`,
			want: PrimaryCustomLauncherConfig{
				VersionedConfig: VersionedConfig{
					Version: 1,
				},
				CustomLauncherConfig: CustomLauncherConfig{
					TypedConfig: TypedConfig{
						Type: "java",
					},
					Experimental: ExperimentalLauncherConfig{
						ZGCCanaryHostnameSuffix: "-1-0",
					},
				},
			},
		},
	} {
		got, _ := parseCustomConfig([]byte(currCase.data))
		assert.Equal(t, currCase.want, got, "Case %d: %s", i, currCase.name)
	}
}

func TestParseStaticConfigFailures(t *testing.T) {
	for i, currCase := range []struct {
		name string
		msg  string
		data string
	}{
		{
			name: "bad YAML",
			msg: "Failed to deserialize Static Launcher Config, please check the syntax of your " +
				"configuration file",
			data: `
bad: yaml:
`,
		},
		{
			name: "invalid config type",
			msg:  `Can handle configType\=\{.+\} only, found config`,
			data: `
configType: config
configVersion: 1
serviceName: primary
executable: postgres
`,
		},
		{
			name: "invalid config version",
			msg:  `Can handle configVersion\=\{1\} only, found 2`,
			data: `
configType: executable
configVersion: 2
serviceName: primary
executable: postgres
`,
		},
		{
			name: "invalid subProcess config type",
			msg: "failed to validate subProcess launcher configuration 'incorrect': Can handle " +
				"configType\\=\\{.+\\} only, found config",
			data: `
configType: executable
configVersion: 1
executable: postgres
serviceName: primary
subProcesses:
  incorrect:
    configType: config
`,
		},
		{
			name: "invalid subProcess name",
			msg: "invalid subProcess name '../breakout' in static config: process name '../breakout' " +
				"does not match required pattern '.+'",
			data: `
configType: executable
configVersion: 1
executable: postgres
serviceName: primary
subProcesses:
  ../breakout:
    configType: java
`,
		},
		{
			name: "invalid executable",
			msg:  `Can handle executable\=\{.+\} only, found /bin/rm`,
			data: `
configType: executable
configVersion: 1
executable: /bin/rm
serviceName: primary
args:
  - "-rf"
  - "/"
`,
		},
		{
			name: "missing executable",
			msg:  `Config type \"executable\" requires top-level \"executable:\" value`,
			data: `
configType: executable
serviceName: primary
configVersion: 1
`,
		},
		{
			name: "missing java main class and classpath",
			msg:  `(MainClass|Classpath): zero value`,
			data: `
configType: java
configVersion: 1
serviceName: primary
`,
		},
		{
			name: "missing java main class",
			msg:  `MainClass: zero value`,
			data: `
configType: java
configVersion: 1
serviceName: primary
classpath:
  - thing1
  - thing2
`,
		},
		{
			name: "missing java classpath",
			msg:  `Classpath: zero value`,
			data: `
configType: java
configVersion: 1
serviceName: primary
mainClass: hello.world
`,
		},
		{
			name: "missing service name",
			msg:  "invalid service name '' in static config: process name '' does not match required pattern '.+'",
			data: `
configType: java
configVersion: 1
mainClass: hello.world
classpath:
  - thing1
  - thing2
`,
		},
		{
			name: "invalid service name",
			msg: "invalid service name 'tidle~seps' in static config: process name 'tidle~seps' " +
				"does not match required pattern '.+'",
			data: `
configType: java
configVersion: 1
serviceName: tidle~seps
mainClass: hello.world
classpath:
  - thing1
  - thing2
`,
		},
		{
			name: "subProcess with same service name",
			msg:  "subProcess name 'foo' cannot be the same as ServiceName",
			data: `
configType: java
configVersion: 1
serviceName: foo
mainClass: hello.world
classpath:
  - thing1
  - thing2
subProcesses:
  foo:
    configType: java
`,
		},
	} {
		_, err := parseStaticConfig([]byte(currCase.data))
		assert.NotEqual(t, err, nil, "Case %d: %s had no errors", i, currCase.name)
		assert.Regexp(t, currCase.msg, err.Error(), "Case %d: %s had the wrong error message", i, currCase.name)
	}

}

func TestValidateHeapFreeRatio(t *testing.T) {
	for _, tc := range []struct {
		name string
		data string
		msg  string
	}{
		{
			name: "minHeapFreeRatio below range",
			data: "configType: java\nconfigVersion: 1\nminHeapFreeRatio: -1\n",
			msg:  "minHeapFreeRatio must be in \\[0, 100\\], found -1",
		},
		{
			name: "maxHeapFreeRatio above range",
			data: "configType: java\nconfigVersion: 1\nmaxHeapFreeRatio: 101\n",
			msg:  "maxHeapFreeRatio must be in \\[0, 100\\], found 101",
		},
		{
			name: "min greater than max",
			data: "configType: java\nconfigVersion: 1\nminHeapFreeRatio: 80\nmaxHeapFreeRatio: 40\n",
			msg:  "minHeapFreeRatio \\(80\\) must be less than or equal to maxHeapFreeRatio \\(40\\)",
		},
		{
			name: "invalid ratio in subProcess",
			data: "configType: java\nconfigVersion: 1\nsubProcesses:\n  sidecar:\n    configType: java\n    maxHeapFreeRatio: 200\n",
			msg:  "invalid heap free ratio config in custom subProcess config sidecar: maxHeapFreeRatio must be in \\[0, 100\\], found 200",
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			_, err := parseCustomConfig([]byte(tc.data))
			assert.Error(t, err, "%s expected an error", tc.name)
			assert.Regexp(t, tc.msg, err.Error(), "%s had the wrong error message", tc.name)
		})
	}
}

func TestValidateTrimNativeHeapInterval(t *testing.T) {
	for _, tc := range []struct {
		name string
		data string
		msg  string
	}{
		{
			name: "zero",
			data: "configType: java\nconfigVersion: 1\nexperimental:\n  trimNativeHeapIntervalSeconds: 0\n",
			msg:  "trimNativeHeapIntervalSeconds must be in \\[1, 4294967\\], found 0",
		},
		{
			name: "above JVM range",
			data: "configType: java\nconfigVersion: 1\nexperimental:\n  trimNativeHeapIntervalSeconds: 4294968\n",
			msg:  "trimNativeHeapIntervalSeconds must be in \\[1, 4294967\\], found 4294968",
		},
		{
			name: "invalid interval in subProcess",
			data: "configType: java\nconfigVersion: 1\nsubProcesses:\n  sidecar:\n    configType: java\n    experimental:\n      trimNativeHeapIntervalSeconds: -1\n",
			msg:  "invalid experimental config in custom subProcess config sidecar: trimNativeHeapIntervalSeconds must be in \\[1, 4294967\\], found -1",
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			_, err := parseCustomConfig([]byte(tc.data))
			require.Error(t, err, "%s expected an error", tc.name)
			assert.Regexp(t, tc.msg, err.Error(), "%s had the wrong error message", tc.name)
		})
	}

	config, err := parseCustomConfig([]byte("configType: java\nconfigVersion: 1\nexperimental:\n  trimNativeHeap: true\n  trimNativeHeapIntervalSeconds: 15\n"))
	require.NoError(t, err)
	assert.Equal(t, new(15), config.Experimental.TrimNativeHeapIntervalSeconds)
}

func TestValidateHeapFreeRatioAllowsOneValue(t *testing.T) {
	assert.NoError(t, validateHeapFreeRatio(CustomLauncherConfig{MinHeapFreeRatio: new(80)}))
	assert.NoError(t, validateHeapFreeRatio(CustomLauncherConfig{MaxHeapFreeRatio: new(20)}))
}
