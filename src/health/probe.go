package health

import (
	"fmt"
	"maps"
	"net"
	"net/http"
	"net/url"
	"strconv"
	"strings"
)

type Probe struct {
	Exec             *ExecProbe `yaml:"exec,omitempty" json:"exec,omitempty"`
	HttpGet          *HttpProbe `yaml:"http_get,omitempty" json:"httpGet,omitempty"`
	InitialDelay     int        `yaml:"initial_delay_seconds,omitempty" json:"initialDelay,omitempty"`
	PeriodSeconds    int        `yaml:"period_seconds,omitempty" json:"periodSeconds,omitempty"`
	TimeoutSeconds   int        `yaml:"timeout_seconds,omitempty" json:"timeoutSeconds,omitempty"`
	SuccessThreshold int        `yaml:"success_threshold,omitempty" json:"successThreshold,omitempty"`
	FailureThreshold int        `yaml:"failure_threshold,omitempty" json:"failureThreshold,omitempty"`
}

type ExecProbe struct {
	Command    string `yaml:"command,omitempty" json:"command,omitempty"`
	WorkingDir string `yaml:"working_dir,omitempty" json:"workingDir,omitempty"`
}

type HttpProbe struct {
	Host       string            `yaml:"host,omitempty" json:"host,omitempty"`
	Path       string            `yaml:"path,omitempty" json:"path,omitempty"`
	Scheme     string            `yaml:"scheme,omitempty" json:"scheme,omitempty"`
	Port       string            `yaml:"port,omitempty" json:"port,omitempty" jsonschema:"oneof_type=string;integer"`
	NumPort    int               `yaml:"num_port,omitempty" json:"numPort,omitempty" jsonschema:"-"`
	Headers    map[string]string `yaml:"headers,omitempty" json:"headers,omitempty"`
	StatusCode int               `yaml:"status_code,omitempty" json:"statusCode,omitempty"`
}

// Clone returns a deep copy of the probe. Each replica of a scaled process
// needs its own copy: probe fields are template-rendered per replica (a port
// built from PC_REPLICA_NUM, for example), and a pointer shared by every
// replica would leave them all with the value rendered for the first one.
func (p *Probe) Clone() *Probe {
	if p == nil {
		return nil
	}
	newProbe := *p
	if p.Exec != nil {
		exec := *p.Exec
		newProbe.Exec = &exec
	}
	if p.HttpGet != nil {
		httpGet := *p.HttpGet
		httpGet.Headers = maps.Clone(p.HttpGet.Headers)
		newProbe.HttpGet = &httpGet
	}
	return &newProbe
}

func (h *HttpProbe) getUrl() (*url.URL, error) {
	host := h.Host
	if ip := net.ParseIP(host); ip != nil && ip.To4() == nil {
		host = "[" + host + "]"
	}
	urlStr := ""
	if h.NumPort != 0 {
		urlStr = fmt.Sprintf("%s://%s:%d%s", h.Scheme, host, h.NumPort, h.Path)
	}
	if h.NumPort == 0 {
		urlStr = fmt.Sprintf("%s://%s%s", h.Scheme, host, h.Path)
	}
	return url.Parse(urlStr)
}

func (p *Probe) ValidateAndSetDefaults() {
	if p.InitialDelay < 0 {
		p.InitialDelay = 0
	}
	if p.PeriodSeconds < 1 {
		p.PeriodSeconds = 10
	}
	if p.TimeoutSeconds < 1 {
		p.TimeoutSeconds = 1
	}
	if p.SuccessThreshold < 1 {
		p.SuccessThreshold = 1
	}
	if p.FailureThreshold < 1 {
		p.FailureThreshold = 3
	}

	if p.HttpGet != nil {
		p.HttpGet.validateAndSetHttpDefaults()
	}
}

func (p *HttpProbe) validateAndSetHttpDefaults() {
	if len(strings.TrimSpace(p.Host)) == 0 {
		p.Host = "127.0.0.1"
	}
	if len(strings.TrimSpace(p.Scheme)) == 0 {
		p.Scheme = "http"
	}
	if len(strings.TrimSpace(p.Path)) == 0 {
		p.Path = "/"
	}
	if p.Port == "" {
		p.NumPort = 0
	} else {
		p.NumPort, _ = strconv.Atoi(p.Port)
	}
	if p.NumPort < 1 || p.NumPort > 65535 {
		// if undefined or wrong value - will be treated as undefined
		p.NumPort = 0
	}
	if p.StatusCode < 1 || p.StatusCode >= 400 {
		p.StatusCode = http.StatusOK
	}
}
