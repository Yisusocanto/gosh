package tui

import (
	"time"

	"github.com/Yisusocanto/gosh/internal/config"
	"github.com/Yisusocanto/gosh/internal/docker"
	"github.com/Yisusocanto/gosh/internal/sshclient"
)

// connectResultMsg reports the result of dialing a VPS over SSH.
type connectResultMsg struct {
	profile config.ServerProfile
	client  *sshclient.Client
	err     error
}

// containersLoadedMsg delivers the refreshed list of Compose services or VPS containers.
type containersLoadedMsg struct {
	containers []docker.Container
	showAll    bool
	err        error
}

// dockerActionDoneMsg reports completion of a Docker lifecycle action (up/stop/restart/down/build).
type dockerActionDoneMsg struct {
	result docker.ActionResult
	err    error
}

// logsLoadedMsg delivers a static snapshot of container/service logs.
type logsLoadedMsg struct {
	target  string
	content string
	err     error
}

// logStreamStartedMsg carries the channel used to read live log lines from SSH.
type logStreamStartedMsg struct {
	streamID int
	lines    <-chan string
	done     <-chan error
}

// logStreamLineMsg delivers a single line from an active live log stream.
type logStreamLineMsg struct {
	streamID int
	line     string
}

// logStreamEndedMsg signals that the live log stream terminated.
type logStreamEndedMsg struct {
	streamID int
	err      error
}

// systemInfoLoadedMsg delivers VPS host health metrics and container resource stats.
type systemInfoLoadedMsg struct {
	info docker.SystemInfo
	err  error
}

// projectsDiscoveredMsg returns Compose projects discovered on the VPS.
type projectsDiscoveredMsg struct {
	projects []docker.DiscoveredProject
	err      error
}

// consoleResultMsg delivers the output of an ad-hoc command run in the Console tab.
type consoleResultMsg struct {
	command string
	result  sshclient.ExecResult
	err     error
}

// clearToastMsg clears an expired toast notification when its sequence ID matches.
type clearToastMsg struct {
	id int
}

// autoRefreshTickMsg triggers periodic background status refresh when on the Services tab.
type autoRefreshTickMsg struct {
	at time.Time
}
