package docker

import (
	"context"
	"strings"
	"testing"

	"github.com/Yisusocanto/gosh/internal/sshclient"
)

type fakeRunner struct {
	lastCmd string
	res     sshclient.ExecResult
	err     error
}

func (f *fakeRunner) Run(_ context.Context, command string) (sshclient.ExecResult, error) {
	f.lastCmd = command
	return f.res, f.err
}

func (f *fakeRunner) Stream(_ context.Context, command string, _ func(string)) error {
	f.lastCmd = command
	return f.err
}

func TestCdCommandAndShellQuote(t *testing.T) {
	tests := []struct {
		dir  string
		want string
	}{
		{"", `cd "$HOME"`},
		{"~", `cd "$HOME"`},
		{"~/my-app/deploy", `cd "$HOME/"'my-app/deploy'`},
		{"/srv/my app/deploy", `cd '/srv/my app/deploy'`},
		{"/srv/it's/app", `cd '/srv/it'\''s/app'`},
	}
	for _, tt := range tests {
		if got := CdCommand(tt.dir); got != tt.want {
			t.Errorf("CdCommand(%q) = %q, want %q", tt.dir, got, tt.want)
		}
	}
}

func TestParseComposePS_NDJSONAndArray(t *testing.T) {
	ndjson := `{"ID":"abcdef1234567890","Name":"proj-api-1","Service":"api","Image":"myorg/api:latest","State":"running","Status":"Up 2 hours (healthy)","Health":"healthy","Publishers":[{"PublishedPort":8080,"TargetPort":8080,"Protocol":"tcp"}]}
{"ID":"9999998888887777","Name":"proj-db-1","Service":"db","Image":"postgres:16","State":"exited","Status":"Exited (0) 5 minutes ago","Health":""}`

	items, err := ParseComposePS(ndjson)
	if err != nil {
		t.Fatalf("ParseComposePS NDJSON: %v", err)
	}
	if len(items) != 2 {
		t.Fatalf("expected 2 containers, got %d", len(items))
	}
	if items[0].Service != "api" || items[0].State != "running" || items[0].Ports != "8080->8080/tcp" {
		t.Fatalf("unexpected first container: %+v", items[0])
	}
	if items[1].Service != "db" || items[1].State != "exited" {
		t.Fatalf("unexpected second container: %+v", items[1])
	}

	arrayJSON := `[{"ID":"1111222233334444","Name":"web-1","Service":"web","Image":"nginx:alpine","State":"running","Status":"Up 10 minutes","Ports":"80->80/tcp"}]`
	arrItems, err := ParseComposePS(arrayJSON)
	if err != nil {
		t.Fatalf("ParseComposePS Array: %v", err)
	}
	if len(arrItems) != 1 || arrItems[0].Service != "web" {
		t.Fatalf("unexpected array parse: %+v", arrItems)
	}
}

func TestParseSystemInfo(t *testing.T) {
	raw := `HOSTNAME=vps-prod-01
OS="Ubuntu 24.04.1 LTS"
UPTIME=up 14 days, 3 hours
CORES=4
LOAD=0.25 0.19 0.14
MEM=7950 3180
DISK=50G 21G 42%
DOCKER=27.3.1`

	info := ParseSystemInfo(raw)
	if info.Hostname != "vps-prod-01" {
		t.Errorf("hostname = %q", info.Hostname)
	}
	if info.OS != "Ubuntu 24.04.1 LTS" {
		t.Errorf("os = %q", info.OS)
	}
	if info.CPUCores != 4 || info.MemTotalMB != 7950 || info.MemUsedMB != 3180 {
		t.Errorf("unexpected CPU/Mem: %+v", info)
	}
	if info.DiskPercent != 42 || info.DockerVersion != "27.3.1" {
		t.Errorf("unexpected Disk/Docker: %+v", info)
	}
}

func TestServiceComposeCommands(t *testing.T) {
	runner := &fakeRunner{res: sshclient.ExecResult{ExitCode: 0}}
	svc := NewService(runner, "~/my-app/deploy", "docker-compose.prod.yml")

	if _, err := svc.ComposeUpService(context.Background(), "api"); err != nil {
		t.Fatalf("ComposeUpService error: %v", err)
	}
	wantSub := `cd "$HOME/"'my-app/deploy' && docker compose -f 'docker-compose.prod.yml' up -d 'api'`
	if runner.lastCmd != wantSub {
		t.Fatalf("got command:\n  %s\nwant:\n  %s", runner.lastCmd, wantSub)
	}

	if _, err := svc.ComposeDown(context.Background()); err != nil {
		t.Fatalf("ComposeDown error: %v", err)
	}
	if !strings.HasSuffix(runner.lastCmd, "docker compose -f 'docker-compose.prod.yml' down") {
		t.Fatalf("unexpected down command: %s", runner.lastCmd)
	}
}

func TestParseComposeLS(t *testing.T) {
	raw := `[{"Name":"deploy","Status":"running(3)","ConfigFiles":"/home/deploy/apps/demo-api/deploy/docker-compose.prod.yml"}]`
	projs := ParseComposeLS(raw)
	if len(projs) != 1 {
		t.Fatalf("expected 1 project, got %d", len(projs))
	}
	p := projs[0]
	if p.Dir != "/home/deploy/apps/demo-api/deploy" || p.ComposeFile != "docker-compose.prod.yml" || !p.Active {
		t.Fatalf("unexpected parsed compose ls project: %+v", p)
	}
}

type scriptedRunner struct {
	handler func(cmd string) (sshclient.ExecResult, error)
}

func (s *scriptedRunner) Run(_ context.Context, cmd string) (sshclient.ExecResult, error) {
	return s.handler(cmd)
}

func (s *scriptedRunner) Stream(_ context.Context, _ string, _ func(string)) error {
	return nil
}

func TestListComposeServices_AutoDetectCustomFileAndDownServices(t *testing.T) {
	runner := &scriptedRunner{
		handler: func(cmd string) (sshclient.ExecResult, error) {
			switch {
			case strings.Contains(cmd, "ls -1 docker-compose"):
				return sshclient.ExecResult{Stdout: "docker-compose.prod.yml\n"}, nil
			case strings.Contains(cmd, "-f 'docker-compose.prod.yml' ps -a"):
				return sshclient.ExecResult{Stdout: "[]"}, nil
			case strings.Contains(cmd, "ps -a --format json"):
				return sshclient.ExecResult{ExitCode: 14, Stderr: "no configuration file provided: not found"}, nil
			case strings.Contains(cmd, "config --services"):
				return sshclient.ExecResult{Stdout: "api\npostgres\n"}, nil
			default:
				return sshclient.ExecResult{}, nil
			}
		},
	}

	svc := NewService(runner, "~/apps/demo-api/deploy", "")
	items, err := svc.ListComposeServices(context.Background())
	if err != nil {
		t.Fatalf("ListComposeServices error: %v", err)
	}
	if svc.ComposeFile() != "docker-compose.prod.yml" {
		t.Fatalf("expected auto-detected compose file docker-compose.prod.yml, got %q", svc.ComposeFile())
	}
	if len(items) != 2 || items[0].State != "down" || items[1].State != "down" {
		t.Fatalf("expected 2 down services, got %+v", items)
	}
}
