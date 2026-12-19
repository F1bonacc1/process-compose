package client

import (
	"context"
	"errors"
	"fmt"
	"net"
	"net/http"
	"os"
	"sync"
	"time"

	"github.com/f1bonacc1/process-compose/src/api"
	"github.com/f1bonacc1/process-compose/src/config"
	"github.com/f1bonacc1/process-compose/src/pclog"
	"github.com/f1bonacc1/process-compose/src/types"
	"github.com/rs/zerolog/log"
)

type pcRoundTripper struct {
	token string
	next  http.RoundTripper
}

func (t *pcRoundTripper) RoundTrip(req *http.Request) (*http.Response, error) {
	if t.token != "" {
		req.Header.Set(config.TokenHeader, t.token)
	}
	resp, err := t.next.RoundTrip(req)
	if err == nil && resp.StatusCode == http.StatusUnauthorized {
		log.Fatal().Msgf("authentication failed: invalid or missing %s", config.EnvVarApiToken)
	}
	return resp, err
}

var (
	zeroTime = time.Unix(0, 0)
)

type PcClient struct {
	address    string
	logLength  int
	logger     *LogClient
	errMtx     sync.Mutex
	firstError time.Time
	isErrored  bool
	client     *http.Client
}

func NewUdsClient(sockPath string, logLength int) *PcClient {

	udsClient := &http.Client{
		Transport: &http.Transport{
			DisableKeepAlives: true,
			DialContext: func(ctx context.Context, _, _ string) (net.Conn, error) {
				return (&net.Dialer{}).DialContext(ctx, "unix", sockPath)
			},
		},
	}
	c := newClient("unix", udsClient, logLength)
	c.logger = NewLogClient("unix", sockPath)
	return c
}

func NewTcpClient(host string, port, logLength int) *PcClient {
	address := fmt.Sprintf("%s:%d", host, port)
	c := newClient(address, &http.Client{}, logLength)
	c.logger = NewLogClient(address, "")
	return c
}

func newClient(address string, client *http.Client, logLength int) *PcClient {
	token := config.GetApiToken()
	next := client.Transport
	if next == nil {
		next = http.DefaultTransport
	}
	client.Transport = &pcRoundTripper{
		token: token,
		next:  next,
	}
	return &PcClient{
		address:    address,
		logLength:  logLength,
		firstError: zeroTime,
		isErrored:  false,
		client:     client,
	}
}

// SetTimeout limits how long each request made by the client may take, for
// latency-sensitive callers like shell completion. Zero means no limit.
func (p *PcClient) SetTimeout(timeout time.Duration) {
	p.client.Timeout = timeout
}

func (p *PcClient) ShutDownProject() error {
	return p.shutDownProject()
}

func (p *PcClient) IsRemote() bool {
	return true
}

func (p *PcClient) GetProjectName() (string, error) {
	return p.getProjectName()
}

func (p *PcClient) GetLogLength() int {
	return p.logLength
}

func (p *PcClient) GetLogsAndSubscribe(name string, observer pclog.LogObserver) error {
	fn := func(message api.LogMessage) {
		_, _ = observer.WriteString(message.Message)
	}
	_, err := p.logger.ReadProcessLogs(name, p.logLength, true, fn)
	return err
}

func (p *PcClient) UnSubscribeLogger(name string, observer pclog.LogObserver) error {
	return p.logger.CloseChannel()
}

func (p *PcClient) GetProcessLog(name string, offsetFromEnd, limit int) ([]string, error) {
	return p.getProcessLog(name, offsetFromEnd, limit)
}

func (p *PcClient) GetLexicographicProcessNames() ([]string, error) {
	names, err := p.GetProcessesName()
	return names, err
}

func (p *PcClient) GetProcessInfo(name string) (*types.ProcessConfig, error) {
	return p.getProcessInfo(name)
}

func (p *PcClient) GetProcessPorts(name string) (*types.ProcessPorts, error) {
	return p.getProcessPorts(name)
}

func (p *PcClient) GetProcessState(name string) (*types.ProcessState, error) {
	state, err := p.getProcessState(name)
	return state, err
}

func (p *PcClient) GetProcessesState() (*types.ProcessesState, error) {
	return p.GetRemoteProcessesState()
}

func (p *PcClient) StopProcess(name string) error {
	return p.stopProcess(name)
}

func (p *PcClient) SendSignal(name string, sig int) error {
	return p.sendSignal(name, sig)
}

func (p *PcClient) StopProcesses(names []string) (map[string]string, error) {
	return p.stopProcesses(names)
}

func (p *PcClient) StartProcess(name string) error {
	return p.startProcess(name)
}

func (p *PcClient) RestartProcess(name string) error {
	return p.restartProcess(name)
}

func (p *PcClient) SendProcessKeys(name string, keys string) error {
	return p.sendProcessKeys(name, keys)
}

func (p *PcClient) StartNamespace(name string) error {
	return p.startNamespace(name)
}

func (p *PcClient) StopNamespace(name string) error {
	return p.stopNamespace(name)
}

func (p *PcClient) RestartNamespace(name string) error {
	return p.restartNamespace(name)
}

func (p *PcClient) ScaleProcess(name string, scale int) error {
	return p.scaleProcess(name, scale)
}

func (p *PcClient) IsAlive() error {
	return p.logError(p.isAlive())
}

func (p *PcClient) ErrorForSecs() int {
	p.errMtx.Lock()
	defer p.errMtx.Unlock()
	if !p.isErrored {
		return 0
	}
	return int(time.Since(p.firstError).Seconds())
}

func (p *PcClient) logError(err error) error {
	p.errMtx.Lock()
	defer p.errMtx.Unlock()
	if err == nil {
		p.isErrored = false
		return nil
	}
	if !p.isErrored {
		p.isErrored = true
		p.firstError = time.Now()
	}
	return err
}

func (p *PcClient) GetProjectState(withMemory bool) (*types.ProjectState, error) {
	return p.getProjectState(withMemory)
}

func (p *PcClient) SetProcessPassword(_, _ string) error {
	return errors.New("set process password not allowed for PC client")
}

func (p *PcClient) UpdateProject(project *types.Project) (map[string]string, error) {
	return p.updateProject(project)
}

func (p *PcClient) UpdateProcess(updated *types.ProcessConfig) error {
	return p.updateProcess(updated)
}

func (p *PcClient) ReloadProject() (map[string]string, error) {
	return p.reloadProject()
}

func (p *PcClient) TruncateProcessLogs(name string) error {
	return p.truncateProcessLogs(name)
}

func (p *PcClient) GetProcessPty(name string) *os.File {
	return nil
}

func (p *PcClient) GetFullProcessEnvironment(proc *types.ProcessConfig) []string {
	return append(os.Environ(), proc.Environment...)
}

func (p *PcClient) GetDependencyGraph() (*types.DependencyGraph, error) {
	return p.getDependencyGraph()
}

func (p *PcClient) GetNamespaces() ([]string, error) {
	return p.getNamespaces()
}

// RegisterStateObserver is a no-op for the remote client. The state-stream
// WebSocket endpoint can be consumed via the dedicated SubscribeProcessStates
// helper (see state_stream.go); the IProject hooks are reserved for
// in-process use.
func (p *PcClient) RegisterStateObserver(_ types.StateObserver)   {}
func (p *PcClient) UnregisterStateObserver(_ types.StateObserver) {}
