package health

import (
	"net/http"
	"net/http/httptest"
	"net/url"
	"sync"
	"testing"
	"time"

	"github.com/f1bonacc1/go-health/v2"
	"github.com/f1bonacc1/go-health/v2/checkers"
	"github.com/f1bonacc1/process-compose/src/command"
	"github.com/google/go-cmp/cmp"
)

func TestProber_getHttpChecker(t *testing.T) {
	type fields struct {
		Name       string
		Probe      Probe
		Env        []string
		OnCheckEnd func(bool, bool, string, any)
	}
	tests := []struct {
		name    string
		fields  fields
		want    health.ICheckable
		wantErr bool
	}{
		{
			name:   "Happy path: default http probe",
			fields: fields{Probe: Probe{HttpGet: &HttpProbe{}}},
			want: &checkers.HTTP{Config: &checkers.HTTPConfig{
				URL: &url.URL{
					Scheme: "http",
					Host:   "127.0.0.1",
					Path:   "/",
				},
				Method:     http.MethodGet,
				StatusCode: 200,
				Client:     &http.Client{Timeout: time.Second},
				Timeout:    time.Second,
			}},
		},
		{
			name: "Happy path: include headers in http probe",
			fields: fields{
				Name:  "http",
				Probe: Probe{HttpGet: &HttpProbe{Headers: map[string]string{"foo": "bar"}}},
			},
			want: &checkers.HTTP{
				Config: &checkers.HTTPConfig{
					URL: &url.URL{
						Scheme: "http",
						Host:   "127.0.0.1",
						Path:   "/",
					},
					Method:     http.MethodGet,
					Headers:    http.Header{"Foo": {"bar"}},
					StatusCode: 200,
					Client:     &http.Client{Timeout: time.Second},
					Timeout:    time.Second,
				},
			},
		},
		{
			name: "Happy path: include status in http probe",
			fields: fields{
				Name:  "http",
				Probe: Probe{HttpGet: &HttpProbe{StatusCode: 204}},
			},
			want: &checkers.HTTP{
				Config: &checkers.HTTPConfig{
					URL: &url.URL{
						Scheme: "http",
						Host:   "127.0.0.1",
						Path:   "/",
					},
					Method:     http.MethodGet,
					StatusCode: 204,
					Client:     &http.Client{Timeout: time.Second},
					Timeout:    time.Second,
				},
			},
		},
		{
			name: "Happy path: error codes are not allowed",
			fields: fields{
				Name:  "http",
				Probe: Probe{HttpGet: &HttpProbe{StatusCode: 404}},
			},
			want: &checkers.HTTP{
				Config: &checkers.HTTPConfig{
					URL: &url.URL{
						Scheme: "http",
						Host:   "127.0.0.1",
						Path:   "/",
					},
					Method:     http.MethodGet,
					StatusCode: 200,
					Client:     &http.Client{Timeout: time.Second},
					Timeout:    time.Second,
				},
			},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			p, err := New(tt.fields.Name, tt.fields.Probe, tt.fields.Env, *command.DefaultShellConfig(), tt.fields.OnCheckEnd)
			if (err != nil) != tt.wantErr {
				t.Errorf("health.New error = %v, wantErr %v", err, tt.wantErr)
				return
			}
			got, err := p.getHttpChecker()
			if (err != nil) != tt.wantErr {
				t.Errorf("Prober.getHttpChecker error = %v, wantErr %v", err, tt.wantErr)
				return
			}

			if !cmp.Equal(got, tt.want) {
				t.Errorf("Probe.getHttpChecker diff = %s", cmp.Diff(got, tt.want))
			}
		})
	}
}

func TestProber_httpCheckerSendsHostHeader(t *testing.T) {
	other := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Host == "app.example.com" {
			t.Errorf("redirect to another address got Host %q", r.Host)
		}
	}))
	defer other.Close()
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Host != "app.example.com" {
			w.WriteHeader(http.StatusNotFound)
			return
		}
		switch r.URL.Path {
		case "/relative":
			http.Redirect(w, r, "/", http.StatusFound)
		case "/other":
			http.Redirect(w, r, other.URL, http.StatusFound)
		}
	}))
	defer server.Close()
	addr, err := url.Parse(server.URL)
	if err != nil {
		t.Fatal(err)
	}

	for _, header := range []string{"Host", "host"} {
		for _, path := range []string{"/", "/relative", "/other"} {
			t.Run(header+" "+path, func(t *testing.T) {
				probe := Probe{HttpGet: &HttpProbe{
					Host:    addr.Hostname(),
					Port:    addr.Port(),
					Path:    path,
					Headers: map[string]string{header: "app.example.com"},
				}}
				p, err := New("http", probe, nil, *command.DefaultShellConfig(), nil)
				if err != nil {
					t.Fatal(err)
				}
				checker, err := p.getHttpChecker()
				if err != nil {
					t.Fatal(err)
				}
				if _, err := checker.Status(); err != nil {
					t.Errorf("probe with a Host header failed: %v", err)
				}
			})
		}
	}
}

func TestProberConcurrentStopAndRestart(t *testing.T) {
	hc := health.New()
	hc.DisableLogging()
	checked := make(chan struct{}, 1)
	if err := hc.AddCheck(&health.Config{
		Name:     "restart",
		Checker:  lifecycleChecker{},
		Interval: time.Hour,
		OnComplete: func(*health.State) {
			select {
			case checked <- struct{}{}:
			default:
			}
		},
	}); err != nil {
		t.Fatal(err)
	}
	p := &Prober{hc: hc}
	t.Cleanup(p.Stop)
	waitForCheck := func() {
		t.Helper()
		select {
		case <-checked:
		case <-time.After(5 * time.Second):
			t.Fatal("probe did not start")
		}
	}
	p.Start()
	waitForCheck()

	start := make(chan struct{})
	var stopped sync.WaitGroup
	for range 64 {
		stopped.Go(func() {
			<-start
			p.Stop()
		})
	}
	close(start)
	stopped.Wait()
	if err := hc.Stop(); err != health.ErrAlreadyStopped {
		t.Fatalf("health checker still running after concurrent stops: %v", err)
	}

	p.Start()
	waitForCheck()
	p.Stop()
}

func TestProberStopCancelsDelayedStart(t *testing.T) {
	hc := health.New()
	hc.DisableLogging()
	if err := hc.AddCheck(&health.Config{
		Name:     "delayed",
		Checker:  lifecycleChecker{},
		Interval: time.Hour,
	}); err != nil {
		t.Fatal(err)
	}
	p := &Prober{hc: hc, probe: Probe{InitialDelay: 1}}
	t.Cleanup(p.Stop)
	p.Start()
	p.Stop()
	time.Sleep(1100 * time.Millisecond)
	if err := hc.Stop(); err != health.ErrAlreadyStopped {
		t.Fatalf("stopped probe started after its initial delay: %v", err)
	}
}

type lifecycleChecker struct{}

func (lifecycleChecker) Status() (any, error) {
	return nil, nil
}
