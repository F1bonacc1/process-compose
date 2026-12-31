package mcp

import (
	"strings"
	"testing"

	"github.com/f1bonacc1/process-compose/src/types"
)

func TestHandleToolInvocation_Placeholders(t *testing.T) {
	tests := []struct {
		name        string
		command     string
		argType     types.MCPArgumentType
		args        map[string]any
		wantStarted bool
		wantErrText string
	}{
		{
			name:        "escaped placeholder in the command",
			command:     `echo 'Use \@{name} syntax for' @{arg}`,
			argType:     types.MCPArgTypeString,
			args:        map[string]any{"arg": "placeholders"},
			wantStarted: true,
		},
		{
			name:        "argument value that contains @{",
			command:     "git show @{arg}",
			argType:     types.MCPArgTypeString,
			args:        map[string]any{"arg": "HEAD@{1}"},
			wantStarted: true,
		},
		{
			name:        "argument value of the wrong type",
			command:     "head -n @{arg} app.log",
			argType:     types.MCPArgTypeInteger,
			args:        map[string]any{"arg": "ten"},
			wantErrText: "invalid value for argument 'arg'",
		},
		{
			name:        "malformed placeholder in the command",
			command:     "echo n=@{arg",
			argType:     types.MCPArgTypeInteger,
			args:        map[string]any{"arg": 5},
			wantErrText: "malformed placeholder in 'echo n=@{arg'",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			runner := &fakeRunner{getStateResult: &types.ProcessState{Status: types.ProcessStateCompleted}}
			s := newTestServer(runner)
			err := s.RegisterProcess(&types.ProcessConfig{
				Name:    "tool",
				Command: tt.command,
				MCP: &types.MCPProcessConfig{
					Type:      types.MCPProcessTypeTool,
					Arguments: []types.MCPArgument{{Name: "arg", Type: tt.argType}},
				},
			})
			if err != nil {
				t.Fatalf("RegisterProcess() error = %v", err)
			}

			res, err := s.handleToolInvocation("tool", callRequest(tt.args))
			if err != nil {
				t.Fatalf("handleToolInvocation() error = %v", err)
			}
			if started := runner.startCalled == "tool"; started != tt.wantStarted {
				t.Errorf("process started = %v, want %v (result: %q)", started, tt.wantStarted, resultText(res))
			}
			if resultIsError(res) == tt.wantStarted {
				t.Errorf("tool error = %v, want %v (result: %q)", resultIsError(res), !tt.wantStarted, resultText(res))
			}
			if !strings.Contains(resultText(res), tt.wantErrText) {
				t.Errorf("result = %q, want it to contain %q", resultText(res), tt.wantErrText)
			}
		})
	}
}
