package docker

import (
	"encoding/json"
	"fmt"
	"path"
	"sort"
	"strconv"
	"strings"
)

// Container represents a Docker container or Docker Compose service instance.
type Container struct {
	ID        string
	Name      string
	Service   string
	Image     string
	State     string // running, exited, restarting, paused, created, dead, down
	Status    string // e.g. "Up 3 days (healthy)", "Exited (0) 2 hours ago"
	Health    string // healthy, unhealthy, starting, ""
	Ports     string
	IsCompose bool
}

// DisplayName returns the compose service name if available, otherwise container name.
func (c Container) DisplayName() string {
	if c.Service != "" {
		return c.Service
	}
	return c.Name
}

// DiscoveredProject represents a Docker Compose project file found on the VPS.
type DiscoveredProject struct {
	Dir         string // Directory containing the compose file
	ComposeFile string // Filename (e.g. docker-compose.yml or docker-compose.prod.yml)
	ProjectName string // Compose project name when discovered via `docker compose ls`
	Active      bool   // True when currently active/known by Docker Compose
	Status      string // e.g. "running(3)" from `docker compose ls`
}

// ContainerStat represents live resource consumption from `docker stats`.
type ContainerStat struct {
	Name     string `json:"Name"`
	CPUPerc  string `json:"CPUPerc"`
	MemUsage string `json:"MemUsage"`
	MemPerc  string `json:"MemPerc"`
	NetIO    string `json:"NetIO"`
	BlockIO  string `json:"BlockIO"`
	PIDs     string `json:"PIDs"`
}

// SystemInfo summarizes remote VPS health alongside container resource usage.
type SystemInfo struct {
	Hostname      string
	OS            string
	Uptime        string
	CPUCores      int
	LoadAvg       string
	MemUsedMB     int
	MemTotalMB    int
	MemPercent    float64
	DiskUsed      string
	DiskTotal     string
	DiskPercent   float64
	DockerVersion string
	Stats         []ContainerStat
}

type composePublisher struct {
	URL           string `json:"URL"`
	TargetPort    int    `json:"TargetPort"`
	PublishedPort int    `json:"PublishedPort"`
	Protocol      string `json:"Protocol"`
}

type rawComposeContainer struct {
	ID         string             `json:"ID"`
	Name       string             `json:"Name"`
	Service    string             `json:"Service"`
	Image      string             `json:"Image"`
	State      string             `json:"State"`
	Status     string             `json:"Status"`
	Health     string             `json:"Health"`
	Ports      string             `json:"Ports"`
	Publishers []composePublisher `json:"Publishers"`
}

type rawComposeLS struct {
	Name        string `json:"Name"`
	Status      string `json:"Status"`
	ConfigFiles string `json:"ConfigFiles"`
}

type rawDockerPS struct {
	ID     string `json:"ID"`
	Names  string `json:"Names"`
	Image  string `json:"Image"`
	State  string `json:"State"`
	Status string `json:"Status"`
	Ports  string `json:"Ports"`
	Labels string `json:"Labels"`
}

// ParseComposePS parses JSON output from `docker compose ps -a --format json`.
// Supports both NDJSON (Compose v2.21+) and JSON array output (older Compose v2).
func ParseComposePS(raw string) ([]Container, error) {
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" || trimmed == "[]" {
		return []Container{}, nil
	}

	var items []rawComposeContainer
	if strings.HasPrefix(trimmed, "[") {
		if err := json.Unmarshal([]byte(trimmed), &items); err != nil {
			return nil, fmt.Errorf("parse compose ps array: %w", err)
		}
	} else {
		for _, line := range strings.Split(trimmed, "\n") {
			line = strings.TrimSpace(line)
			if line == "" || !strings.HasPrefix(line, "{") {
				continue
			}
			var item rawComposeContainer
			if err := json.Unmarshal([]byte(line), &item); err != nil {
				return nil, fmt.Errorf("parse compose ps line: %w", err)
			}
			items = append(items, item)
		}
	}

	containers := make([]Container, 0, len(items))
	for _, it := range items {
		ports := strings.TrimSpace(it.Ports)
		if ports == "" && len(it.Publishers) > 0 {
			ports = formatPublishers(it.Publishers)
		}
		containers = append(containers, Container{
			ID:        shortID(it.ID),
			Name:      strings.TrimPrefix(it.Name, "/"),
			Service:   it.Service,
			Image:     it.Image,
			State:     strings.ToLower(strings.TrimSpace(it.State)),
			Status:    it.Status,
			Health:    strings.ToLower(strings.TrimSpace(it.Health)),
			Ports:     ports,
			IsCompose: true,
		})
	}

	sortContainers(containers)
	return containers, nil
}

// ParseComposeLS parses output from `docker compose ls -a --format json`.
func ParseComposeLS(raw string) []DiscoveredProject {
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" || trimmed == "[]" {
		return nil
	}

	var items []rawComposeLS
	if strings.HasPrefix(trimmed, "[") {
		if err := json.Unmarshal([]byte(trimmed), &items); err != nil {
			return nil
		}
	} else {
		for _, line := range strings.Split(trimmed, "\n") {
			line = strings.TrimSpace(line)
			if !strings.HasPrefix(line, "{") {
				continue
			}
			var item rawComposeLS
			if err := json.Unmarshal([]byte(line), &item); err == nil {
				items = append(items, item)
			}
		}
	}

	var projects []DiscoveredProject
	for _, it := range items {
		// ConfigFiles can be comma-separated when multiple files are used; take the primary file.
		firstFile := strings.TrimSpace(strings.Split(it.ConfigFiles, ",")[0])
		if firstFile == "" {
			continue
		}
		projects = append(projects, DiscoveredProject{
			Dir:         path.Dir(firstFile),
			ComposeFile: path.Base(firstFile),
			ProjectName: it.Name,
			Active:      true,
			Status:      it.Status,
		})
	}
	return projects
}

// ParseDockerPS parses NDJSON output from `docker ps -a --format '{{json .}}'`.
func ParseDockerPS(raw string) ([]Container, error) {
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" {
		return []Container{}, nil
	}

	var containers []Container
	for _, line := range strings.Split(trimmed, "\n") {
		line = strings.TrimSpace(line)
		if line == "" || !strings.HasPrefix(line, "{") {
			continue
		}
		var item rawDockerPS
		if err := json.Unmarshal([]byte(line), &item); err != nil {
			return nil, fmt.Errorf("parse docker ps line: %w", err)
		}
		service := extractLabel(item.Labels, "com.docker.compose.service")
		health := inferHealth(item.Status)
		containers = append(containers, Container{
			ID:        shortID(item.ID),
			Name:      strings.TrimPrefix(item.Names, "/"),
			Service:   service,
			Image:     item.Image,
			State:     strings.ToLower(strings.TrimSpace(item.State)),
			Status:    item.Status,
			Health:    health,
			Ports:     cleanPorts(item.Ports),
			IsCompose: false,
		})
	}

	sortContainers(containers)
	return containers, nil
}

// ParseDockerStats parses NDJSON output from `docker stats --no-stream --format '{{json .}}'`.
func ParseDockerStats(raw string) []ContainerStat {
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" {
		return nil
	}
	var stats []ContainerStat
	for _, line := range strings.Split(trimmed, "\n") {
		line = strings.TrimSpace(line)
		if line == "" || !strings.HasPrefix(line, "{") {
			continue
		}
		var st ContainerStat
		if err := json.Unmarshal([]byte(line), &st); err == nil {
			st.Name = strings.TrimPrefix(st.Name, "/")
			stats = append(stats, st)
		}
	}
	sort.Slice(stats, func(i, j int) bool {
		return stats[i].Name < stats[j].Name
	})
	return stats
}

// ParseSystemInfo parses the structured key=value output produced by the VPS health script.
func ParseSystemInfo(raw string) SystemInfo {
	info := SystemInfo{
		Hostname:      "unknown",
		OS:            "Linux",
		Uptime:        "unknown",
		DockerVersion: "unknown",
	}

	for _, line := range strings.Split(raw, "\n") {
		line = strings.TrimSpace(line)
		key, val, ok := strings.Cut(line, "=")
		if !ok {
			continue
		}
		val = strings.TrimSpace(val)
		switch key {
		case "HOSTNAME":
			if val != "" {
				info.Hostname = val
			}
		case "OS":
			if val != "" {
				info.OS = strings.Trim(val, `"`)
			}
		case "UPTIME":
			if val != "" {
				info.Uptime = val
			}
		case "CORES":
			if n, err := strconv.Atoi(val); err == nil {
				info.CPUCores = n
			}
		case "LOAD":
			if val != "" {
				info.LoadAvg = val
			}
		case "MEM":
			fields := strings.Fields(val)
			if len(fields) >= 2 {
				total, err1 := strconv.Atoi(fields[0])
				used, err2 := strconv.Atoi(fields[1])
				if err1 == nil && err2 == nil && total > 0 {
					info.MemTotalMB = total
					info.MemUsedMB = used
					info.MemPercent = float64(used) / float64(total) * 100
				}
			}
		case "DISK":
			fields := strings.Fields(val)
			if len(fields) >= 3 {
				info.DiskTotal = fields[0]
				info.DiskUsed = fields[1]
				pctStr := strings.TrimSuffix(fields[2], "%")
				if pct, err := strconv.ParseFloat(pctStr, 64); err == nil {
					info.DiskPercent = pct
				}
			}
		case "DOCKER":
			if val != "" {
				info.DockerVersion = val
			}
		}
	}

	return info
}

func formatPublishers(pubs []composePublisher) string {
	seen := make(map[string]struct{})
	var out []string
	for _, p := range pubs {
		var entry string
		if p.PublishedPort > 0 {
			entry = fmt.Sprintf("%d->%d/%s", p.PublishedPort, p.TargetPort, p.Protocol)
		} else if p.TargetPort > 0 {
			entry = fmt.Sprintf("%d/%s", p.TargetPort, p.Protocol)
		}
		if entry == "" {
			continue
		}
		if _, dup := seen[entry]; !dup {
			seen[entry] = struct{}{}
			out = append(out, entry)
		}
	}
	return strings.Join(out, ", ")
}

func cleanPorts(ports string) string {
	if ports == "" {
		return ""
	}
	parts := strings.Split(ports, ",")
	seen := make(map[string]struct{})
	var out []string
	for _, p := range parts {
		p = strings.TrimSpace(p)
		p = strings.TrimPrefix(p, "0.0.0.0:")
		p = strings.TrimPrefix(p, ":::")
		if p == "" {
			continue
		}
		if _, dup := seen[p]; !dup {
			seen[p] = struct{}{}
			out = append(out, p)
		}
	}
	return strings.Join(out, ", ")
}

func extractLabel(labels, key string) string {
	prefix := key + "="
	for _, part := range strings.Split(labels, ",") {
		if strings.HasPrefix(part, prefix) {
			return strings.TrimPrefix(part, prefix)
		}
	}
	return ""
}

func inferHealth(status string) string {
	lower := strings.ToLower(status)
	switch {
	case strings.Contains(lower, "(healthy)"):
		return "healthy"
	case strings.Contains(lower, "(unhealthy)"):
		return "unhealthy"
	case strings.Contains(lower, "(health: starting)"):
		return "starting"
	default:
		return ""
	}
}

func shortID(id string) string {
	if len(id) > 12 {
		return id[:12]
	}
	return id
}

func sortContainers(containers []Container) {
	sort.SliceStable(containers, func(i, j int) bool {
		ri := stateRank(containers[i].State)
		rj := stateRank(containers[j].State)
		if ri != rj {
			return ri < rj
		}
		return containers[i].DisplayName() < containers[j].DisplayName()
	})
}

func stateRank(state string) int {
	switch state {
	case "running":
		return 0
	case "restarting":
		return 1
	case "paused":
		return 2
	case "created":
		return 3
	case "exited":
		return 4
	default:
		return 5
	}
}
