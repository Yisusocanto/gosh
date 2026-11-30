package docker

import (
	"context"
	"fmt"
	"path"
	"sort"
	"strings"
	"sync"
	"time"

	"github.com/Yisusocanto/gosh/internal/sshclient"
)

// Runner abstracts remote SSH command execution so the Docker service layer
// stays completely decoupled from the concrete SSH transport and easily testable.
type Runner interface {
	Run(ctx context.Context, command string) (sshclient.ExecResult, error)
	Stream(ctx context.Context, command string, onLine func(string)) error
}

// ActionResult summarizes the outcome of a Docker management action.
type ActionResult struct {
	Summary  string
	Output   string
	Duration time.Duration
}

// Service exposes high-level Docker, Docker Compose, and VPS operations over a Runner.
type Service struct {
	runner      Runner
	mu          sync.RWMutex
	projectDir  string
	composeFile string
}

// NewService creates a Docker service bound to a remote Runner and project directory.
func NewService(runner Runner, projectDir, composeFile string) *Service {
	if strings.TrimSpace(projectDir) == "" {
		projectDir = "~"
	}
	return &Service{
		runner:      runner,
		projectDir:  strings.TrimSpace(projectDir),
		composeFile: strings.TrimSpace(composeFile),
	}
}

// ProjectDir returns the currently active remote project directory.
func (s *Service) ProjectDir() string {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return s.projectDir
}

// SetProjectDir updates the remote project directory while keeping the compose file unchanged.
func (s *Service) SetProjectDir(dir string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	dir = strings.TrimSpace(dir)
	if dir == "" {
		dir = "~"
	}
	s.projectDir = dir
}

// SetProject updates both the remote project directory and optional compose file.
func (s *Service) SetProject(dir, composeFile string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	dir = strings.TrimSpace(dir)
	if dir == "" {
		dir = "~"
	}
	s.projectDir = dir
	s.composeFile = strings.TrimSpace(composeFile)
}

// ComposeFile returns the optional custom compose filename.
func (s *Service) ComposeFile() string {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return s.composeFile
}

// ListComposeServices lists all services in the active Docker Compose project.
// If no custom compose file is set and the directory only contains a non-default
// compose file (e.g. docker-compose.prod.yml), it auto-detects it seamlessly.
// It also merges services defined in the compose file that have not been started yet.
func (s *Service) ListComposeServices(ctx context.Context) ([]Container, error) {
	res, err := s.runner.Run(ctx, s.composeCmd("ps -a --format json"))
	if err != nil {
		return nil, err
	}

	// If default compose lookup failed because the file has a custom name like
	// docker-compose.prod.yml, check the directory and auto-select if unambiguous.
	if res.ExitCode != 0 && s.ComposeFile() == "" && strings.Contains(strings.ToLower(res.CombinedOutput()), "no configuration file") {
		if detected, detectErr := s.detectComposeFilesInDir(ctx); detectErr == nil && len(detected) > 0 {
			if len(detected) == 1 {
				s.SetProject(s.ProjectDir(), detected[0])
				res, err = s.runner.Run(ctx, s.composeCmd("ps -a --format json"))
				if err != nil {
					return nil, err
				}
			} else {
				return nil, fmt.Errorf("multiple compose files found in %s (%s) — press `p` to pick one", s.ProjectDir(), strings.Join(detected, ", "))
			}
		}
	}

	if res.ExitCode != 0 {
		msg := strings.TrimSpace(res.CombinedOutput())
		if msg == "" {
			msg = fmt.Sprintf("docker compose ps exited with code %d", res.ExitCode)
		}
		return nil, fmt.Errorf("%s", msg)
	}

	containers, err := ParseComposePS(res.Stdout)
	if err != nil {
		return nil, err
	}

	// Best-effort: include defined services from the compose file that are currently down/not created
	// so users can still see and start individual services even after `docker compose down`.
	cfgRes, cfgErr := s.runner.Run(ctx, s.composeCmd("config --services"))
	if cfgErr == nil && cfgRes.ExitCode == 0 {
		present := make(map[string]struct{}, len(containers))
		for _, c := range containers {
			if c.Service != "" {
				present[c.Service] = struct{}{}
			}
		}
		for _, line := range strings.Split(cfgRes.Stdout, "\n") {
			svcName := strings.TrimSpace(line)
			if svcName == "" {
				continue
			}
			if _, ok := present[svcName]; !ok {
				containers = append(containers, Container{
					ID:        "—",
					Name:      svcName,
					Service:   svcName,
					Image:     "—",
					State:     "down",
					Status:    "Not created (press u to start)",
					IsCompose: true,
				})
			}
		}
		sortContainers(containers)
	}

	return containers, nil
}

func (s *Service) detectComposeFilesInDir(ctx context.Context) ([]string, error) {
	cmd := CdCommand(s.ProjectDir()) + ` && ls -1 docker-compose*.yml docker-compose*.yaml compose*.yml compose*.yaml 2>/dev/null`
	res, err := s.runner.Run(ctx, cmd)
	if err != nil {
		return nil, err
	}
	var files []string
	for _, line := range strings.Split(res.Stdout, "\n") {
		line = strings.TrimSpace(line)
		if line != "" {
			files = append(files, line)
		}
	}
	sort.Strings(files)
	return files, nil
}

// ListAllContainers lists every container on the VPS regardless of Compose project.
func (s *Service) ListAllContainers(ctx context.Context) ([]Container, error) {
	cmd := `docker ps -a --format '{{json .}}'`
	res, err := s.runner.Run(ctx, cmd)
	if err != nil {
		return nil, err
	}
	if res.ExitCode != 0 {
		msg := strings.TrimSpace(res.CombinedOutput())
		if msg == "" {
			msg = fmt.Sprintf("docker ps exited with code %d", res.ExitCode)
		}
		return nil, fmt.Errorf("%s", msg)
	}
	return ParseDockerPS(res.Stdout)
}

// ComposeUpAll starts or recreates all services in the project (`docker compose up -d`).
func (s *Service) ComposeUpAll(ctx context.Context) (ActionResult, error) {
	return s.runAction(ctx, s.composeCmd("up -d"), "Started all compose services")
}

// ComposeUpService starts a single service (`docker compose up -d <service>`).
func (s *Service) ComposeUpService(ctx context.Context, service string) (ActionResult, error) {
	return s.runAction(ctx, s.composeCmd("up -d "+ShellQuote(service)), fmt.Sprintf("Started service %q", service))
}

// ComposeStopAll stops all services without removing containers (`docker compose stop`).
func (s *Service) ComposeStopAll(ctx context.Context) (ActionResult, error) {
	return s.runAction(ctx, s.composeCmd("stop"), "Stopped all compose services")
}

// ComposeStopService stops a single service (`docker compose stop <service>`).
func (s *Service) ComposeStopService(ctx context.Context, service string) (ActionResult, error) {
	return s.runAction(ctx, s.composeCmd("stop "+ShellQuote(service)), fmt.Sprintf("Stopped service %q", service))
}

// ComposeRestartAll restarts all services (`docker compose restart`).
func (s *Service) ComposeRestartAll(ctx context.Context) (ActionResult, error) {
	return s.runAction(ctx, s.composeCmd("restart"), "Restarted all compose services")
}

// ComposeRestartService restarts a single service (`docker compose restart <service>`).
func (s *Service) ComposeRestartService(ctx context.Context, service string) (ActionResult, error) {
	return s.runAction(ctx, s.composeCmd("restart "+ShellQuote(service)), fmt.Sprintf("Restarted service %q", service))
}

// ComposeDown stops and removes containers & networks (`docker compose down`).
func (s *Service) ComposeDown(ctx context.Context) (ActionResult, error) {
	return s.runAction(ctx, s.composeCmd("down"), "Brought down compose stack")
}

// ComposeBuildUp rebuilds images and starts all services (`docker compose up -d --build`).
func (s *Service) ComposeBuildUp(ctx context.Context) (ActionResult, error) {
	return s.runAction(ctx, s.composeCmd("up -d --build"), "Rebuilt and started compose stack")
}

// ComposePull pulls latest images for all services (`docker compose pull`).
func (s *Service) ComposePull(ctx context.Context) (ActionResult, error) {
	return s.runAction(ctx, s.composeCmd("pull"), "Pulled latest images")
}

// ContainerStart starts a standalone container by ID or name.
func (s *Service) ContainerStart(ctx context.Context, target string) (ActionResult, error) {
	return s.runAction(ctx, "docker start "+ShellQuote(target), fmt.Sprintf("Started container %q", target))
}

// ContainerStop stops a standalone container by ID or name.
func (s *Service) ContainerStop(ctx context.Context, target string) (ActionResult, error) {
	return s.runAction(ctx, "docker stop "+ShellQuote(target), fmt.Sprintf("Stopped container %q", target))
}

// ContainerRestart restarts a standalone container by ID or name.
func (s *Service) ContainerRestart(ctx context.Context, target string) (ActionResult, error) {
	return s.runAction(ctx, "docker restart "+ShellQuote(target), fmt.Sprintf("Restarted container %q", target))
}

// FetchLogs retrieves the last `tail` lines of logs for a compose service, standalone container,
// or the whole compose stack when target is empty.
func (s *Service) FetchLogs(ctx context.Context, target string, isCompose bool, tail int) (string, error) {
	if tail <= 0 {
		tail = 200
	}
	var cmd string
	if isCompose {
		if target == "" {
			cmd = s.composeCmd(fmt.Sprintf("logs --no-color --tail=%d", tail))
		} else {
			cmd = s.composeCmd(fmt.Sprintf("logs --no-color --tail=%d %s", tail, ShellQuote(target)))
		}
	} else {
		cmd = fmt.Sprintf("docker logs --tail=%d %s", tail, ShellQuote(target))
	}

	res, err := s.runner.Run(ctx, cmd)
	if err != nil {
		return "", err
	}
	if res.ExitCode != 0 {
		return "", fmt.Errorf("%s", strings.TrimSpace(res.CombinedOutput()))
	}
	return res.CombinedOutput(), nil
}

// StreamLogs streams live logs (`-f`) line-by-line until ctx is canceled.
func (s *Service) StreamLogs(ctx context.Context, target string, isCompose bool, tail int, onLine func(string)) error {
	if tail <= 0 {
		tail = 100
	}
	var cmd string
	if isCompose {
		if target == "" {
			cmd = s.composeCmd(fmt.Sprintf("logs --no-color --follow --tail=%d", tail))
		} else {
			cmd = s.composeCmd(fmt.Sprintf("logs --no-color --follow --tail=%d %s", tail, ShellQuote(target)))
		}
	} else {
		cmd = fmt.Sprintf("docker logs --follow --tail=%d %s", tail, ShellQuote(target))
	}
	return s.runner.Stream(ctx, cmd, onLine)
}

// SystemStats collects VPS host health metrics and live Docker container resource stats.
func (s *Service) SystemStats(ctx context.Context) (SystemInfo, error) {
	hostScript := strings.Join([]string{
		`echo "HOSTNAME=$(hostname 2>/dev/null || echo unknown)"`,
		`echo "OS=$(grep -m1 '^PRETTY_NAME=' /etc/os-release 2>/dev/null | cut -d= -f2- || uname -sr)"`,
		`echo "UPTIME=$(uptime -p 2>/dev/null || uptime | awk -F'up ' '{print $2}' | cut -d',' -f1)"`,
		`echo "CORES=$(nproc 2>/dev/null || echo 1)"`,
		`echo "LOAD=$(cut -d' ' -f1-3 /proc/loadavg 2>/dev/null || echo n/a)"`,
		`echo "MEM=$(free -m 2>/dev/null | awk '/^Mem:/ {print $2, $3}')"`,
		`echo "DISK=$(df -h / 2>/dev/null | awk 'NR==2 {print $2, $3, $5}')"`,
		`echo "DOCKER=$(docker --version 2>/dev/null | sed 's/Docker version //; s/,.*//')"`,
	}, "; ")

	res, err := s.runner.Run(ctx, hostScript)
	if err != nil {
		return SystemInfo{}, err
	}
	info := ParseSystemInfo(res.Stdout)

	statsRes, err := s.runner.Run(ctx, `docker stats --no-stream --format '{{json .}}'`)
	if err == nil && statsRes.ExitCode == 0 {
		info.Stats = ParseDockerStats(statsRes.Stdout)
	}

	return info, nil
}

// DiscoverProjects discovers Docker Compose projects on the VPS by combining:
//  1. Actively deployed Compose projects reported by `docker compose ls -a --format json`
//  2. Compose files matching `docker-compose*.y*ml` / `compose*.y*ml` up to depth 6 under $HOME, /srv, and /opt.
func (s *Service) DiscoverProjects(ctx context.Context) ([]DiscoveredProject, error) {
	byKey := make(map[string]DiscoveredProject)

	// 1. Active/known Docker Compose projects on the host.
	if lsRes, err := s.runner.Run(ctx, `docker compose ls -a --format json 2>/dev/null`); err == nil && lsRes.ExitCode == 0 {
		for _, proj := range ParseComposeLS(lsRes.Stdout) {
			key := proj.Dir + "/" + proj.ComposeFile
			byKey[key] = proj
		}
	}

	// 2. Filesystem scan (including custom names like docker-compose.prod.yml and deeper deploy/ folders).
	findCmd := `find "$HOME" /srv /opt -maxdepth 6 \( -name ".git" -o -name "node_modules" -o -name "vendor" -o -name ".cache" -o -name ".venv" \) -prune -o -type f \( -name "docker-compose*.yml" -o -name "docker-compose*.yaml" -o -name "compose*.yml" -o -name "compose*.yaml" \) -print 2>/dev/null | head -n 60`
	res, err := s.runner.Run(ctx, findCmd)
	if err != nil && len(byKey) == 0 {
		return nil, err
	}

	for _, line := range strings.Split(res.Stdout, "\n") {
		line = strings.TrimSpace(line)
		if line == "" {
			continue
		}
		dir := path.Dir(line)
		file := path.Base(line)
		key := dir + "/" + file
		if _, exists := byKey[key]; !exists {
			byKey[key] = DiscoveredProject{
				Dir:         dir,
				ComposeFile: file,
			}
		}
	}

	projects := make([]DiscoveredProject, 0, len(byKey))
	for _, p := range byKey {
		projects = append(projects, p)
	}
	sort.Slice(projects, func(i, j int) bool {
		if projects[i].Active != projects[j].Active {
			return projects[i].Active
		}
		if projects[i].Dir != projects[j].Dir {
			return projects[i].Dir < projects[j].Dir
		}
		return projects[i].ComposeFile < projects[j].ComposeFile
	})

	return projects, nil
}

// RunInProject executes an arbitrary shell command inside the active project_dir.
func (s *Service) RunInProject(ctx context.Context, rawCmd string) (sshclient.ExecResult, error) {
	cmd := CdCommand(s.ProjectDir()) + " && " + rawCmd
	return s.runner.Run(ctx, cmd)
}

func (s *Service) runAction(ctx context.Context, cmd, summary string) (ActionResult, error) {
	res, err := s.runner.Run(ctx, cmd)
	if err != nil {
		return ActionResult{}, err
	}
	out := strings.TrimSpace(res.CombinedOutput())
	if res.ExitCode != 0 {
		if out == "" {
			out = fmt.Sprintf("command exited with status %d", res.ExitCode)
		}
		return ActionResult{Output: out, Duration: res.Duration}, fmt.Errorf("%s", out)
	}
	return ActionResult{
		Summary:  summary,
		Output:   out,
		Duration: res.Duration,
	}, nil
}

func (s *Service) composeCmd(subcmd string) string {
	s.mu.RLock()
	dir := s.projectDir
	file := s.composeFile
	s.mu.RUnlock()

	base := "docker compose"
	if file != "" {
		base += " -f " + ShellQuote(file)
	}
	return CdCommand(dir) + " && " + base + " " + subcmd
}

// CdCommand builds a POSIX-safe `cd` command that properly expands a leading `~`
// while single-quoting the rest of the path to prevent shell injection or word splitting.
func CdCommand(dir string) string {
	dir = strings.TrimSpace(dir)
	if dir == "" || dir == "~" {
		return `cd "$HOME"`
	}
	if strings.HasPrefix(dir, "~/") {
		rest := strings.TrimPrefix(dir, "~/")
		return `cd "$HOME/"` + ShellQuote(rest)
	}
	return "cd " + ShellQuote(dir)
}

// ShellQuote safely single-quotes a string for POSIX sh/bash.
func ShellQuote(s string) string {
	return "'" + strings.ReplaceAll(s, "'", `'\''`) + "'"
}
