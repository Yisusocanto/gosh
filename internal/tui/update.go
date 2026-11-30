package tui

import (
	"context"
	"fmt"
	"path"
	"strings"
	"time"

	"charm.land/bubbles/v2/spinner"
	tea "charm.land/bubbletea/v2"
	"github.com/Yisusocanto/gosh/internal/config"
	"github.com/Yisusocanto/gosh/internal/docker"
)

const maxLogLines = 2000

// Update handles all Bubble Tea messages and routes events cleanly by screen, modal, and tab.
func (m *Model) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	switch msg := msg.(type) {
	case tea.WindowSizeMsg:
		m.width = msg.Width
		m.height = msg.Height
		m.resizeComponents()
		return m, nil

	case spinner.TickMsg:
		var cmd tea.Cmd
		m.spinner, cmd = m.spinner.Update(msg)
		return m, cmd

	case clearToastMsg:
		if m.toast.id == msg.id {
			m.toast = toastState{}
		}
		return m, nil

	case autoRefreshTickMsg:
		if m.screen == screenWorkspace && m.dockerSvc != nil {
			var cmds []tea.Cmd
			cmds = append(cmds, autoRefreshTickCmd())
			if m.tab == tabServices && !m.busy && m.modal == modalNone {
				cmds = append(cmds, fetchContainersCmd(m.ctx, m.dockerSvc, m.showAllDocker))
			}
			return m, tea.Batch(cmds...)
		}
		return m, nil

	case connectResultMsg:
		m.busy = false
		m.busyText = ""
		m.connectCancel = nil

		if msg.err != nil {
			m.screen = screenProfiles
			m.connectErr = msg.err.Error()
			return m, m.setToast(toastError, "Connection failed")
		}

		m.sshClient = msg.client
		m.activeProfile = msg.profile
		m.dockerSvc = docker.NewService(msg.client, msg.profile.EffectiveProjectDir(), msg.profile.ComposeFile)
		m.screen = screenWorkspace
		m.tab = tabServices
		m.modal = modalNone
		m.connectErr = ""
		m.servicesErr = ""
		m.busy = true
		m.busyText = "Loading services..."

		return m, tea.Batch(
			fetchContainersCmd(m.ctx, m.dockerSvc, m.showAllDocker),
			autoRefreshTickCmd(),
			m.setToast(toastSuccess, fmt.Sprintf("Connected to %s (%s)", msg.profile.Name, msg.profile.Address())),
		)

	case containersLoadedMsg:
		m.busy = false
		m.busyText = ""
		if msg.showAll != m.showAllDocker {
			return m, nil
		}
		if msg.err != nil {
			m.servicesErr = msg.err.Error()
			m.containers = nil
			return m, nil
		}
		m.servicesErr = ""
		m.containers = msg.containers
		if m.dockerSvc != nil && m.dockerSvc.ComposeFile() != "" {
			m.activeProfile.ComposeFile = m.dockerSvc.ComposeFile()
		}
		m.lastRefreshAt = time.Now()
		if m.serviceCursor >= len(m.containers) {
			m.serviceCursor = max(0, len(m.containers)-1)
		}
		return m, nil

	case dockerActionDoneMsg:
		m.busy = false
		m.busyText = ""
		if msg.err != nil {
			return m, tea.Batch(
				m.setToast(toastError, truncate(msg.err.Error(), 90)),
				fetchContainersCmd(m.ctx, m.dockerSvc, m.showAllDocker),
			)
		}
		dur := msg.result.Duration.Round(100 * time.Millisecond)
		return m, tea.Batch(
			m.setToast(toastSuccess, fmt.Sprintf("%s (%s)", msg.result.Summary, dur)),
			fetchContainersCmd(m.ctx, m.dockerSvc, m.showAllDocker),
		)

	case logsLoadedMsg:
		m.busy = false
		m.busyText = ""
		if msg.err != nil {
			m.logErr = msg.err.Error()
			return m, nil
		}
		m.logErr = ""
		if strings.TrimSpace(msg.content) == "" {
			m.logLines = []string{"(no log output yet)"}
		} else {
			m.logLines = strings.Split(msg.content, "\n")
			if len(m.logLines) > maxLogLines {
				m.logLines = m.logLines[len(m.logLines)-maxLogLines:]
			}
		}
		m.logViewport.SetContent(styleLogLines(m.logLines))
		m.logViewport.GotoBottom()
		return m, nil

	case logStreamStartedMsg:
		if msg.streamID != m.logStreamID {
			return m, nil
		}
		m.logStreamLines = msg.lines
		m.logStreamDone = msg.done
		return m, waitNextLogLineCmd(msg.streamID, msg.lines, msg.done)

	case logStreamLineMsg:
		if msg.streamID != m.logStreamID {
			return m, nil
		}
		wasAtBottom := m.logViewport.AtBottom()
		m.logLines = append(m.logLines, msg.line)
		if len(m.logLines) > maxLogLines {
			m.logLines = m.logLines[len(m.logLines)-maxLogLines:]
		}
		m.logViewport.SetContent(styleLogLines(m.logLines))
		if wasAtBottom {
			m.logViewport.GotoBottom()
		}
		return m, waitNextLogLineCmd(msg.streamID, m.logStreamLines, m.logStreamDone)

	case logStreamEndedMsg:
		if msg.streamID != m.logStreamID {
			return m, nil
		}
		m.logFollow = false
		m.logStreamLines = nil
		m.logStreamDone = nil
		if msg.err != nil && m.ctx.Err() == nil && !strings.Contains(msg.err.Error(), "context canceled") {
			m.logErr = msg.err.Error()
		}
		return m, nil

	case systemInfoLoadedMsg:
		m.busy = false
		m.busyText = ""
		if msg.err != nil {
			m.systemErr = msg.err.Error()
			return m, nil
		}
		m.systemErr = ""
		m.systemInfo = msg.info
		m.systemLoaded = true
		return m, nil

	case projectsDiscoveredMsg:
		m.discoverLoading = false
		if msg.err == nil {
			m.discoveredProjs = msg.projects
			if m.discoveredCursor >= len(m.discoveredProjs) {
				m.discoveredCursor = 0
			}
		}
		return m, nil

	case consoleResultMsg:
		m.busy = false
		m.busyText = ""
		var block strings.Builder
		header := m.styles.Bold.Render("$ " + msg.command)
		if msg.err != nil {
			badge := m.styles.PillDanger.Render("✕ ERROR")
			block.WriteString(header + "  " + badge + "\n")
			block.WriteString(m.styles.ToastError.Render(msg.err.Error()))
		} else {
			dur := msg.result.Duration.Round(10 * time.Millisecond)
			var badge string
			if msg.result.ExitCode == 0 {
				badge = m.styles.PillRunning.Render(fmt.Sprintf("✓ 0 (%s)", dur))
			} else {
				badge = m.styles.PillDanger.Render(fmt.Sprintf("✕ %d (%s)", msg.result.ExitCode, dur))
			}
			block.WriteString(header + "  " + badge + "\n")
			out := msg.result.CombinedOutput()
			if out == "" {
				block.WriteString(m.styles.Muted.Render("(no output)"))
			} else {
				block.WriteString(out)
			}
		}
		m.consoleBlocks = append(m.consoleBlocks, block.String())
		m.consoleViewport.SetContent(strings.Join(m.consoleBlocks, "\n\n"))
		m.consoleViewport.GotoBottom()
		return m, nil

	case tea.KeyPressMsg:
		return m.handleKey(msg)
	}

	return m, nil
}

func (m *Model) handleKey(msg tea.KeyPressMsg) (tea.Model, tea.Cmd) {
	if msg.String() == "ctrl+c" {
		m.quitting = true
		return m, tea.Quit
	}

	if m.modal != modalNone {
		return m.handleModalKey(msg)
	}

	switch m.screen {
	case screenProfiles:
		return m.handleProfilesKey(msg)
	case screenConnecting:
		if msg.String() == "esc" || msg.String() == "q" {
			if m.connectCancel != nil {
				m.connectCancel()
				m.connectCancel = nil
			}
			m.busy = false
			m.busyText = ""
			m.screen = screenProfiles
			return m, m.setToast(toastInfo, "Connection canceled")
		}
		return m, nil
	case screenWorkspace:
		return m.handleWorkspaceKey(msg)
	}

	return m, nil
}

func (m *Model) handleProfilesKey(msg tea.KeyPressMsg) (tea.Model, tea.Cmd) {
	switch msg.String() {
	case "q":
		m.quitting = true
		return m, tea.Quit
	case "up", "k":
		if m.profileCursor > 0 {
			m.profileCursor--
		}
	case "down", "j":
		if m.profileCursor < len(m.cfg.Servers)-1 {
			m.profileCursor++
		}
	case "n":
		m.initServerForm(nil)
		return m, nil
	case "e":
		if len(m.cfg.Servers) > 0 && m.profileCursor < len(m.cfg.Servers) {
			srv := m.cfg.Servers[m.profileCursor]
			m.initServerForm(&srv)
		}
		return m, nil
	case "d":
		if len(m.cfg.Servers) > 0 && m.profileCursor < len(m.cfg.Servers) {
			srv := m.cfg.Servers[m.profileCursor]
			m.confirm = confirmState{
				title:       "Delete Server Profile",
				description: fmt.Sprintf("Remove %q (%s@%s) from your local config?", srv.Name, srv.User, srv.Address()),
				danger:      true,
				onConfirm: func(m *Model) tea.Cmd {
					m.cfg.DeleteServer(srv.Name)
					if m.profileCursor >= len(m.cfg.Servers) {
						m.profileCursor = max(0, len(m.cfg.Servers)-1)
					}
					if err := config.Save(m.configPath, m.cfg); err != nil {
						return m.setToast(toastError, "Failed to save config: "+err.Error())
					}
					return m.setToast(toastSuccess, fmt.Sprintf("Deleted profile %q", srv.Name))
				},
			}
			m.modal = modalConfirm
		}
		return m, nil
	case "enter":
		if len(m.cfg.Servers) == 0 {
			m.initServerForm(nil)
			return m, nil
		}
		if m.profileCursor < len(m.cfg.Servers) {
			m.persistProfile = true
			return m, m.beginConnect(m.cfg.Servers[m.profileCursor])
		}
	}
	return m, nil
}

func (m *Model) handleWorkspaceKey(msg tea.KeyPressMsg) (tea.Model, tea.Cmd) {
	key := msg.String()

	// Console tab captures typing while its input prompt is focused.
	if m.tab == tabConsole && m.consoleFocused {
		switch key {
		case "esc":
			m.consoleFocused = false
			m.consoleInput.Blur()
			return m, nil
		case "tab":
			return m, m.switchTab(tabServices)
		case "shift+tab":
			return m, m.switchTab(tabSystem)
		case "pgup", "pgdown":
			var cmd tea.Cmd
			m.consoleViewport, cmd = m.consoleViewport.Update(msg)
			return m, cmd
		case "up":
			if len(m.consoleHistory) > 0 {
				if m.consoleHistIdx == -1 {
					m.consoleHistIdx = len(m.consoleHistory) - 1
				} else if m.consoleHistIdx > 0 {
					m.consoleHistIdx--
				}
				m.consoleInput.SetValue(m.consoleHistory[m.consoleHistIdx])
				m.consoleInput.CursorEnd()
			}
			return m, nil
		case "down":
			if len(m.consoleHistory) > 0 && m.consoleHistIdx != -1 {
				if m.consoleHistIdx < len(m.consoleHistory)-1 {
					m.consoleHistIdx++
					m.consoleInput.SetValue(m.consoleHistory[m.consoleHistIdx])
					m.consoleInput.CursorEnd()
				} else {
					m.consoleHistIdx = -1
					m.consoleInput.SetValue("")
				}
			}
			return m, nil
		case "enter":
			raw := strings.TrimSpace(m.consoleInput.Value())
			if raw == "" || m.busy {
				return m, nil
			}
			if raw == "clear" {
				m.consoleBlocks = nil
				m.consoleViewport.SetContent("")
				m.consoleInput.SetValue("")
				return m, nil
			}
			m.consoleHistory = append(m.consoleHistory, raw)
			m.consoleHistIdx = -1
			m.consoleInput.SetValue("")
			m.busy = true
			m.busyText = "Running command..."
			return m, runConsoleCmd(m.ctx, m.dockerSvc, raw)
		default:
			var cmd tea.Cmd
			m.consoleInput, cmd = m.consoleInput.Update(msg)
			return m, cmd
		}
	}

	// Global workspace navigation & shortcuts.
	switch key {
	case "q":
		m.quitting = true
		return m, tea.Quit
	case "?":
		m.modal = modalHelp
		return m, nil
	case "1":
		return m, m.switchTab(tabServices)
	case "2":
		return m, m.switchTab(tabLogs)
	case "3":
		return m, m.switchTab(tabSystem)
	case "4":
		return m, m.switchTab(tabConsole)
	case "tab":
		return m, m.switchTab((m.tab + 1) % 4)
	case "shift+tab":
		return m, m.switchTab((m.tab + 3) % 4)
	case "p":
		return m, m.openProjectModal()
	case "x":
		m.disconnectToProfiles()
		return m, m.setToast(toastInfo, "Disconnected from server")
	}

	switch m.tab {
	case tabServices:
		return m.handleServicesKey(msg)
	case tabLogs:
		return m.handleLogsKey(msg)
	case tabSystem:
		return m.handleSystemKey(msg)
	case tabConsole:
		return m.handleConsoleBlurredKey(msg)
	}
	return m, nil
}

func (m *Model) switchTab(next workspaceTab) tea.Cmd {
	if m.tab == next {
		if next == tabConsole && !m.consoleFocused {
			m.consoleFocused = true
			return m.consoleInput.Focus()
		}
		return nil
	}

	if m.tab == tabLogs {
		m.stopLogStream()
	}
	if m.tab == tabConsole {
		m.consoleFocused = false
		m.consoleInput.Blur()
	}

	m.tab = next
	switch next {
	case tabServices:
		return fetchContainersCmd(m.ctx, m.dockerSvc, m.showAllDocker)
	case tabLogs:
		return m.prepareAndLoadLogs()
	case tabSystem:
		if !m.systemLoaded {
			m.busy = true
			m.busyText = "Collecting VPS metrics..."
			return fetchSystemInfoCmd(m.ctx, m.dockerSvc)
		}
	case tabConsole:
		m.consoleFocused = true
		return m.consoleInput.Focus()
	}
	return nil
}

func (m *Model) handleServicesKey(msg tea.KeyPressMsg) (tea.Model, tea.Cmd) {
	switch msg.String() {
	case "up", "k":
		if m.serviceCursor > 0 {
			m.serviceCursor--
		}
	case "down", "j":
		if m.serviceCursor < len(m.containers)-1 {
			m.serviceCursor++
		}
	case "f", "ctrl+r":
		m.busy = true
		m.busyText = "Refreshing services..."
		return m, fetchContainersCmd(m.ctx, m.dockerSvc, m.showAllDocker)
	case "a":
		m.showAllDocker = !m.showAllDocker
		m.serviceCursor = 0
		m.busy = true
		if m.showAllDocker {
			m.busyText = "Listing all VPS containers..."
		} else {
			m.busyText = "Listing compose project services..."
		}
		return m, fetchContainersCmd(m.ctx, m.dockerSvc, m.showAllDocker)
	case "enter", "l":
		if c, ok := m.selectedContainer(); ok {
			m.logAllCompose = false
			m.logTarget = c.DisplayName()
			m.logTargetIsComp = c.IsCompose
			if !c.IsCompose {
				m.logTarget = c.Name
			}
			return m, m.switchTab(tabLogs)
		}
	case "u":
		if m.busy {
			return m, nil
		}
		c, ok := m.selectedContainer()
		if !ok {
			return m, nil
		}
		m.busy = true
		m.busyText = fmt.Sprintf("Starting %s...", c.DisplayName())
		if c.IsCompose {
			svc := c.Service
			return m, runDockerActionCmd(m.ctx, func(ctx context.Context) (docker.ActionResult, error) {
				return m.dockerSvc.ComposeUpService(ctx, svc)
			})
		}
		name := c.Name
		return m, runDockerActionCmd(m.ctx, func(ctx context.Context) (docker.ActionResult, error) {
			return m.dockerSvc.ContainerStart(ctx, name)
		})
	case "s":
		if m.busy {
			return m, nil
		}
		c, ok := m.selectedContainer()
		if !ok {
			return m, nil
		}
		cmdHint := fmt.Sprintf("docker compose stop %s", c.Service)
		if !c.IsCompose {
			cmdHint = fmt.Sprintf("docker stop %s", c.Name)
		}
		m.confirm = confirmState{
			title:       fmt.Sprintf("Stop %q?", c.DisplayName()),
			description: "This will gracefully stop the selected service/container.",
			commandHint: cmdHint,
			danger:      false,
			onConfirm: func(m *Model) tea.Cmd {
				m.busy = true
				m.busyText = fmt.Sprintf("Stopping %s...", c.DisplayName())
				if c.IsCompose {
					return runDockerActionCmd(m.ctx, func(ctx context.Context) (docker.ActionResult, error) {
						return m.dockerSvc.ComposeStopService(ctx, c.Service)
					})
				}
				return runDockerActionCmd(m.ctx, func(ctx context.Context) (docker.ActionResult, error) {
					return m.dockerSvc.ContainerStop(ctx, c.Name)
				})
			},
		}
		m.modal = modalConfirm
		return m, nil
	case "r":
		if m.busy {
			return m, nil
		}
		c, ok := m.selectedContainer()
		if !ok {
			return m, nil
		}
		m.busy = true
		m.busyText = fmt.Sprintf("Restarting %s...", c.DisplayName())
		if c.IsCompose {
			svc := c.Service
			return m, runDockerActionCmd(m.ctx, func(ctx context.Context) (docker.ActionResult, error) {
				return m.dockerSvc.ComposeRestartService(ctx, svc)
			})
		}
		name := c.Name
		return m, runDockerActionCmd(m.ctx, func(ctx context.Context) (docker.ActionResult, error) {
			return m.dockerSvc.ContainerRestart(ctx, name)
		})

	// Stack-wide Compose operations (Shift + key).
	case "U":
		if m.busy {
			return m, nil
		}
		m.busy = true
		m.busyText = "Starting all compose services..."
		return m, runDockerActionCmd(m.ctx, m.dockerSvc.ComposeUpAll)
	case "S":
		if m.busy {
			return m, nil
		}
		m.confirm = confirmState{
			title:       "Stop ALL Compose Services?",
			description: fmt.Sprintf("Stops every running service in %s (containers are preserved).", m.currentProjectDir()),
			commandHint: "docker compose stop",
			danger:      true,
			onConfirm: func(m *Model) tea.Cmd {
				m.busy = true
				m.busyText = "Stopping all services..."
				return runDockerActionCmd(m.ctx, m.dockerSvc.ComposeStopAll)
			},
		}
		m.modal = modalConfirm
		return m, nil
	case "D":
		if m.busy {
			return m, nil
		}
		m.confirm = confirmState{
			title:       "Bring Down Compose Stack?",
			description: fmt.Sprintf("Stops AND removes all containers and networks in %s.", m.currentProjectDir()),
			commandHint: "docker compose down",
			danger:      true,
			onConfirm: func(m *Model) tea.Cmd {
				m.busy = true
				m.busyText = "Bringing down stack..."
				return runDockerActionCmd(m.ctx, m.dockerSvc.ComposeDown)
			},
		}
		m.modal = modalConfirm
		return m, nil
	case "R":
		if m.busy {
			return m, nil
		}
		m.confirm = confirmState{
			title:       "Restart ALL Compose Services?",
			description: fmt.Sprintf("Restarts every service in %s.", m.currentProjectDir()),
			commandHint: "docker compose restart",
			danger:      false,
			onConfirm: func(m *Model) tea.Cmd {
				m.busy = true
				m.busyText = "Restarting all services..."
				return runDockerActionCmd(m.ctx, m.dockerSvc.ComposeRestartAll)
			},
		}
		m.modal = modalConfirm
		return m, nil
	case "B":
		if m.busy {
			return m, nil
		}
		m.confirm = confirmState{
			title:       "Rebuild & Start Stack?",
			description: fmt.Sprintf("Rebuilds Docker images and recreates services in %s.", m.currentProjectDir()),
			commandHint: "docker compose up -d --build",
			danger:      false,
			onConfirm: func(m *Model) tea.Cmd {
				m.busy = true
				m.busyText = "Building & starting stack..."
				return runDockerActionCmd(m.ctx, m.dockerSvc.ComposeBuildUp)
			},
		}
		m.modal = modalConfirm
		return m, nil
	case "P":
		if m.busy {
			return m, nil
		}
		m.busy = true
		m.busyText = "Pulling latest images..."
		return m, runDockerActionCmd(m.ctx, m.dockerSvc.ComposePull)
	}
	return m, nil
}

func (m *Model) prepareAndLoadLogs() tea.Cmd {
	m.stopLogStream()
	m.logErr = ""

	if !m.logAllCompose && m.logTarget == "" {
		if c, ok := m.selectedContainer(); ok {
			m.logTarget = c.DisplayName()
			m.logTargetIsComp = c.IsCompose
			if !c.IsCompose {
				m.logTarget = c.Name
			}
		} else {
			m.logAllCompose = true
			m.logTargetIsComp = true
		}
	}

	target := m.logTarget
	isCompose := m.logTargetIsComp
	if m.logAllCompose {
		target = ""
		isCompose = true
	}

	m.busy = true
	m.busyText = "Loading logs..."
	return fetchLogsCmd(m.ctx, m.dockerSvc, target, isCompose, 200)
}

func (m *Model) handleLogsKey(msg tea.KeyPressMsg) (tea.Model, tea.Cmd) {
	switch msg.String() {
	case "f":
		if m.logFollow {
			m.stopLogStream()
			return m, m.setToast(toastInfo, "Live log stream paused")
		}
		m.stopLogStream()
		m.logFollow = true
		m.logErr = ""
		m.logLines = nil
		m.logViewport.SetContent(m.styles.Muted.Render("Connecting to live log stream..."))

		target := m.logTarget
		isCompose := m.logTargetIsComp
		if m.logAllCompose {
			target = ""
			isCompose = true
		}

		streamCtx, cancel := context.WithCancel(m.ctx)
		m.logStreamCancel = cancel
		streamID := m.logStreamID
		return m, tea.Batch(
			startLogStreamCmd(streamCtx, m.dockerSvc, streamID, target, isCompose, 100),
			m.setToast(toastInfo, "Live log streaming started"),
		)
	case "r":
		return m, m.prepareAndLoadLogs()
	case "a":
		m.logAllCompose = !m.logAllCompose
		if !m.logAllCompose && m.logTarget == "" {
			if c, ok := m.selectedContainer(); ok {
				m.logTarget = c.DisplayName()
				m.logTargetIsComp = c.IsCompose
				if !c.IsCompose {
					m.logTarget = c.Name
				}
			}
		}
		return m, m.prepareAndLoadLogs()
	case "c":
		m.logLines = nil
		m.logViewport.SetContent("")
		return m, nil
	case "g":
		m.logViewport.GotoTop()
		return m, nil
	case "G":
		m.logViewport.GotoBottom()
		return m, nil
	default:
		var cmd tea.Cmd
		m.logViewport, cmd = m.logViewport.Update(msg)
		return m, cmd
	}
}

func (m *Model) handleSystemKey(msg tea.KeyPressMsg) (tea.Model, tea.Cmd) {
	switch msg.String() {
	case "r", "f":
		if m.busy {
			return m, nil
		}
		m.busy = true
		m.busyText = "Refreshing VPS metrics..."
		return m, fetchSystemInfoCmd(m.ctx, m.dockerSvc)
	}
	return m, nil
}

func (m *Model) handleConsoleBlurredKey(msg tea.KeyPressMsg) (tea.Model, tea.Cmd) {
	switch msg.String() {
	case "i", "enter":
		m.consoleFocused = true
		return m, m.consoleInput.Focus()
	case "c":
		m.consoleBlocks = nil
		m.consoleViewport.SetContent("")
		return m, nil
	default:
		var cmd tea.Cmd
		m.consoleViewport, cmd = m.consoleViewport.Update(msg)
		return m, cmd
	}
}

func (m *Model) openProjectModal() tea.Cmd {
	m.modal = modalProjectDir
	m.projectInput.SetValue(m.currentProjectDir())
	m.projectInput.CursorEnd()
	m.projectFocusList = false
	m.discoverLoading = true
	m.discoveredCursor = 0
	return tea.Batch(m.projectInput.Focus(), discoverProjectsCmd(m.ctx, m.dockerSvc))
}

func (m *Model) handleModalKey(msg tea.KeyPressMsg) (tea.Model, tea.Cmd) {
	switch m.modal {
	case modalHelp:
		if msg.String() == "esc" || msg.String() == "?" || msg.String() == "q" || msg.String() == "enter" {
			m.modal = modalNone
		}
		return m, nil

	case modalConfirm:
		switch msg.String() {
		case "y", "Y", "enter":
			fn := m.confirm.onConfirm
			m.modal = modalNone
			if fn != nil {
				return m, fn(m)
			}
		case "n", "N", "esc":
			m.modal = modalNone
		}
		return m, nil

	case modalProjectDir:
		return m.handleProjectModalKey(msg)

	case modalServerForm:
		return m.handleServerFormKey(msg)
	}
	return m, nil
}

func (m *Model) handleProjectModalKey(msg tea.KeyPressMsg) (tea.Model, tea.Cmd) {
	switch msg.String() {
	case "esc":
		m.modal = modalNone
		m.projectInput.Blur()
		return m, nil
	case "tab":
		if len(m.discoveredProjs) > 0 {
			m.projectFocusList = !m.projectFocusList
			if m.projectFocusList {
				m.projectInput.Blur()
			} else {
				return m, m.projectInput.Focus()
			}
		}
		return m, nil
	case "up", "k":
		if m.projectFocusList && m.discoveredCursor > 0 {
			m.discoveredCursor--
			return m, nil
		}
	case "down", "j":
		if m.projectFocusList && m.discoveredCursor < len(m.discoveredProjs)-1 {
			m.discoveredCursor++
			return m, nil
		}
		if !m.projectFocusList && msg.String() == "down" && len(m.discoveredProjs) > 0 {
			m.projectFocusList = true
			m.projectInput.Blur()
			return m, nil
		}
	case "enter":
		var chosenDir, chosenFile string
		if m.projectFocusList && len(m.discoveredProjs) > 0 && m.discoveredCursor < len(m.discoveredProjs) {
			picked := m.discoveredProjs[m.discoveredCursor]
			chosenDir = picked.Dir
			chosenFile = picked.ComposeFile
		} else {
			typed := strings.TrimSpace(m.projectInput.Value())
			if strings.HasSuffix(typed, ".yml") || strings.HasSuffix(typed, ".yaml") {
				chosenDir = path.Dir(typed)
				chosenFile = path.Base(typed)
			} else {
				chosenDir = typed
				chosenFile = ""
			}
		}
		if chosenDir == "" {
			chosenDir = "~"
		}
		m.modal = modalNone
		m.projectInput.Blur()
		m.dockerSvc.SetProject(chosenDir, chosenFile)
		m.activeProfile.ProjectDir = chosenDir
		m.activeProfile.ComposeFile = chosenFile
		m.showAllDocker = false
		m.serviceCursor = 0

		if m.persistProfile {
			m.cfg.UpsertServer(m.activeProfile.Name, m.activeProfile)
			_ = config.Save(m.configPath, m.cfg)
		}

		label := chosenDir
		if chosenFile != "" {
			label = chosenDir + " (" + chosenFile + ")"
		}
		m.busy = true
		m.busyText = "Loading project services..."
		return m, tea.Batch(
			fetchContainersCmd(m.ctx, m.dockerSvc, false),
			m.setToast(toastSuccess, "Project set to "+label),
		)
	}

	if !m.projectFocusList {
		var cmd tea.Cmd
		m.projectInput, cmd = m.projectInput.Update(msg)
		return m, cmd
	}
	return m, nil
}

func (m *Model) handleServerFormKey(msg tea.KeyPressMsg) (tea.Model, tea.Cmd) {
	switch msg.String() {
	case "esc":
		m.modal = modalNone
		m.formErr = ""
		return m, nil
	case "tab", "down":
		m.formInputs[m.formFocus].Blur()
		m.formFocus = (m.formFocus + 1) % len(m.formInputs)
		return m, m.formInputs[m.formFocus].Focus()
	case "shift+tab", "up":
		m.formInputs[m.formFocus].Blur()
		m.formFocus = (m.formFocus + len(m.formInputs) - 1) % len(m.formInputs)
		return m, m.formInputs[m.formFocus].Focus()
	case "enter":
		// Move to next field unless on last field or submitting with ctrl+s.
		if m.formFocus < len(m.formInputs)-1 {
			m.formInputs[m.formFocus].Blur()
			m.formFocus++
			return m, m.formInputs[m.formFocus].Focus()
		}
		return m.saveServerForm()
	case "ctrl+s":
		return m.saveServerForm()
	default:
		var cmd tea.Cmd
		m.formInputs[m.formFocus], cmd = m.formInputs[m.formFocus].Update(msg)
		return m, cmd
	}
}

func (m *Model) saveServerForm() (tea.Model, tea.Cmd) {
	profile := config.ServerProfile{
		Name:        strings.TrimSpace(m.formInputs[0].Value()),
		Host:        strings.TrimSpace(m.formInputs[1].Value()),
		User:        strings.TrimSpace(m.formInputs[2].Value()),
		PrivateKey:  strings.TrimSpace(m.formInputs[3].Value()),
		ProjectDir:  strings.TrimSpace(m.formInputs[4].Value()),
		ComposeFile: strings.TrimSpace(m.formInputs[5].Value()),
	}

	if err := profile.Validate(); err != nil {
		m.formErr = err.Error()
		return m, nil
	}

	m.cfg.UpsertServer(m.formEditingName, profile)
	if err := config.Save(m.configPath, m.cfg); err != nil {
		m.formErr = "Could not save config: " + err.Error()
		return m, nil
	}

	for i, s := range m.cfg.Servers {
		if strings.EqualFold(s.Name, profile.Name) {
			m.profileCursor = i
			break
		}
	}

	m.modal = modalNone
	m.formErr = ""
	return m, m.setToast(toastSuccess, fmt.Sprintf("Saved server profile %q", profile.Name))
}
