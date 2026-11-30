package tui

import (
	"fmt"
	"strings"

	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"
)

// View renders the entire full-screen Bubble Tea v2 interface.
func (m *Model) View() tea.View {
	if m.quitting {
		return tea.NewView("")
	}

	var body string

	switch m.modal {
	case modalConfirm:
		body = m.renderCentered(m.viewConfirmModal())
	case modalProjectDir:
		body = m.renderCentered(m.viewProjectModal())
	case modalServerForm:
		body = m.renderCentered(m.viewServerFormModal())
	case modalHelp:
		body = m.renderCentered(m.viewHelpModal())
	default:
		switch m.screen {
		case screenProfiles:
			body = m.viewProfilesScreen()
		case screenConnecting:
			body = m.viewConnectingScreen()
		case screenWorkspace:
			body = m.viewWorkspaceScreen()
		}
	}

	v := tea.NewView(body)
	v.AltScreen = true
	v.WindowTitle = "gosh — SSH & Docker Control Deck"
	return v
}

func (m *Model) renderCentered(content string) string {
	return lipgloss.Place(m.width, m.height, lipgloss.Center, lipgloss.Center, content)
}

func (m *Model) viewProfilesScreen() string {
	cardW := min(76, max(48, m.width-8))

	logo := lipgloss.JoinHorizontal(
		lipgloss.Center,
		m.styles.BrandBadge.Render("◆ GOSH"),
		"  ",
		m.styles.Bold.Render("SSH & Docker Compose Control Deck"),
	)
	sub := m.styles.Subtle.Render(fmt.Sprintf("v%s  ·  Config: %s", m.version, truncate(m.configPath, cardW-22)))

	var listSection string
	if len(m.cfg.Servers) == 0 {
		emptyBox := lipgloss.NewStyle().
			Border(lipgloss.RoundedBorder()).
			BorderForeground(colorBorder).
			Padding(1, 2).
			Width(cardW - 6).
			Render(strings.Join([]string{
				m.styles.Bold.Render("Welcome to gosh!"),
				"",
				m.styles.Subtle.Render("No VPS profiles configured yet."),
				m.styles.Subtle.Render("Press ") + m.styles.FooterKey.Render("n") + m.styles.Subtle.Render(" (or Enter) to add your first SSH server."),
			}, "\n"))
		listSection = emptyBox
	} else {
		var rows []string
		for i, srv := range m.cfg.Servers {
			pointer := "  "
			rowStyle := m.styles.RowNormal
			if i == m.profileCursor {
				pointer = lipgloss.NewStyle().Foreground(colorPrimary).Bold(true).Render("▸ ")
				rowStyle = m.styles.RowSelected
			}

			defTag := ""
			if strings.EqualFold(srv.Name, m.cfg.DefaultServer) {
				defTag = " " + lipgloss.NewStyle().Foreground(colorSuccess).Render("[default]")
			}

			line1 := pointer + m.styles.Bold.Render(srv.Name) + defTag + "  " +
				m.styles.Subtle.Render(fmt.Sprintf("%s@%s", srv.User, srv.Address()))
			line2 := "    " + m.styles.Muted.Render("📁 "+srv.EffectiveProjectDir())
			if srv.PrivateKey != "" {
				line2 += m.styles.Muted.Render("   🔑 " + srv.PrivateKey)
			} else {
				line2 += m.styles.Muted.Render("   🔑 ssh-agent")
			}

			entry := rowStyle.Width(cardW - 6).Render(line1 + "\n" + line2)
			rows = append(rows, entry)
		}
		listSection = strings.Join(rows, "\n\n")
	}

	var errBanner string
	if m.connectErr != "" {
		errBanner = "\n\n" + lipgloss.NewStyle().
			Border(lipgloss.RoundedBorder()).
			BorderForeground(colorDanger).
			Foreground(colorDanger).
			Padding(0, 1).
			Width(cardW-6).
			Render("✕ "+m.connectErr)
	}

	var toastLine string
	if m.toast.text != "" {
		toastLine = "\n\n" + m.renderToast()
	}

	footer := joinKeyHints(
		renderKeyHint(m.styles, "enter", "connect"),
		renderKeyHint(m.styles, "n", "new server"),
		renderKeyHint(m.styles, "e", "edit"),
		renderKeyHint(m.styles, "d", "delete"),
		renderKeyHint(m.styles, "q", "quit"),
	)

	content := strings.Join([]string{
		logo,
		sub,
		"",
		listSection + errBanner + toastLine,
		"",
		footer,
	}, "\n")

	card := m.styles.ModalBox.Width(cardW).Render(content)
	return m.renderCentered(card)
}

func (m *Model) viewConnectingScreen() string {
	cardW := min(60, max(40, m.width-10))
	lines := []string{
		m.styles.BrandBadge.Render("◆ GOSH") + "  " + m.styles.Bold.Render("Establishing SSH Tunnel"),
		"",
		fmt.Sprintf("%s Connecting to %s...", m.spinner.View(), m.styles.Bold.Render(fmt.Sprintf("%s@%s", m.connectingTo.User, m.connectingTo.Address()))),
		m.styles.Muted.Render("Project path: " + m.connectingTo.EffectiveProjectDir()),
		"",
		renderKeyHint(m.styles, "esc", "cancel"),
	}
	return m.renderCentered(m.styles.ModalBox.Width(cardW).Render(strings.Join(lines, "\n")))
}

func (m *Model) viewWorkspaceScreen() string {
	outerW := max(60, m.width-2)
	bodyH := max(10, m.height-9)

	header := m.viewHeader(outerW)
	tabs := m.viewTabs(outerW)

	var mainPanel string
	switch m.tab {
	case tabServices:
		mainPanel = m.viewServicesTab(outerW, bodyH)
	case tabLogs:
		mainPanel = m.viewLogsTab(outerW, bodyH)
	case tabSystem:
		mainPanel = m.viewSystemTab(outerW, bodyH)
	case tabConsole:
		mainPanel = m.viewConsoleTab(outerW, bodyH)
	}

	bottomBar := m.viewBottomBar(outerW)

	return lipgloss.NewStyle().Padding(0, 1).Render(
		strings.Join([]string{header, "", tabs, mainPanel, bottomBar}, "\n"),
	)
}

func (m *Model) viewHeader(width int) string {
	pathLabel := m.currentProjectDir()
	if cf := m.currentComposeFile(); cf != "" {
		pathLabel += " (" + cf + ")"
	}

	left := lipgloss.JoinHorizontal(
		lipgloss.Center,
		m.styles.BrandBadge.Render("◆ GOSH"),
		" ",
		m.styles.ServerBadge.Render(fmt.Sprintf("%s (%s@%s)", m.activeProfile.Name, m.activeProfile.User, m.activeProfile.Address())),
		" ",
		m.styles.PathBadge.Render("📁 "+truncate(pathLabel, max(20, width/3))),
	)

	var right string
	if m.busy {
		right = m.styles.StatusBusy.Render(m.spinner.View() + " " + m.busyText)
	} else {
		right = m.styles.StatusOnline.Render("● ONLINE")
	}

	gap := max(1, width-lipgloss.Width(left)-lipgloss.Width(right))
	return left + strings.Repeat(" ", gap) + right
}

func (m *Model) viewTabs(width int) string {
	labels := []string{"1 Services", "2 Logs", "3 System", "4 Console"}
	var rendered []string
	for i, lbl := range labels {
		if workspaceTab(i) == m.tab {
			rendered = append(rendered, m.styles.TabActive.Render(lbl))
		} else {
			rendered = append(rendered, m.styles.TabInactive.Render(lbl))
		}
	}
	left := strings.Join(rendered, " ")

	var right string
	switch m.tab {
	case tabServices:
		if m.showAllDocker {
			right = m.styles.PillInfo.Render("Scope: All VPS Containers")
		} else {
			right = m.styles.PillInfo.Render("Scope: Compose Project")
		}
	case tabLogs:
		if m.logFollow {
			right = m.styles.PillRunning.Render("● LIVE STREAMING")
		} else {
			right = m.styles.Subtle.Render("Snapshot (200 lines)")
		}
	case tabSystem:
		right = m.styles.Subtle.Render("VPS Health & Docker Stats")
	case tabConsole:
		if m.consoleFocused {
			right = m.styles.PillRunning.Render("● INPUT ACTIVE (Esc for shortcuts)")
		} else {
			right = m.styles.Subtle.Render("Press i or Enter to type")
		}
	}

	gap := max(1, width-lipgloss.Width(left)-lipgloss.Width(right))
	return left + strings.Repeat(" ", gap) + right
}

func (m *Model) viewServicesTab(width, height int) string {
	innerW := max(50, width-4)

	// Count status summary.
	var running, stopped, restarting int
	for _, c := range m.containers {
		switch c.State {
		case "running":
			running++
		case "restarting":
			restarting++
		default:
			stopped++
		}
	}

	summaryLeft := strings.Join([]string{
		m.styles.PillRunning.Render(fmt.Sprintf("● %d Running", running)),
		m.styles.PillStopped.Render(fmt.Sprintf("○ %d Stopped", stopped)),
		m.styles.PillRestarting.Render(fmt.Sprintf("↻ %d Restarting", restarting)),
	}, "   ")

	summaryRight := ""
	if !m.lastRefreshAt.IsZero() {
		summaryRight = m.styles.Muted.Render("Updated " + m.lastRefreshAt.Format("15:04:05"))
	}
	sumGap := max(1, innerW-lipgloss.Width(summaryLeft)-lipgloss.Width(summaryRight))
	summaryBar := summaryLeft + strings.Repeat(" ", sumGap) + summaryRight

	// Table area.
	var tableBody string
	if m.servicesErr != "" {
		tableBody = "\n" + m.styles.ToastError.Render("✕ "+m.servicesErr) + "\n\n" +
			m.styles.Subtle.Render("Tips: Press ") + m.styles.FooterKey.Render("p") +
			m.styles.Subtle.Render(" to pick/auto-discover your Docker Compose project folder, or ") +
			m.styles.FooterKey.Render("a") + m.styles.Subtle.Render(" to list all containers on this VPS.")
	} else if len(m.containers) == 0 {
		if m.busy {
			tableBody = "\n" + m.styles.Subtle.Render(m.spinner.View()+" Loading containers...")
		} else {
			tip1 := m.styles.Subtle.Render("• Press ") + m.styles.FooterKey.Render("U") + m.styles.Subtle.Render(" (Shift+U) to start the Compose stack (`docker compose up -d`)")
			tip2 := m.styles.Subtle.Render("• Press ") + m.styles.FooterKey.Render("p") + m.styles.Subtle.Render(" to change or auto-discover the project folder on your VPS")
			tip3 := m.styles.Subtle.Render("• Press ") + m.styles.FooterKey.Render("a") + m.styles.Subtle.Render(" to inspect all Docker containers on the server")
			tableBody = strings.Join([]string{
				"",
				m.styles.Bold.Render("No containers found in this view."),
				"",
				tip1,
				tip2,
				tip3,
			}, "\n")
		}
	} else {
		// Responsive column widths.
		colStatus := 13
		colName := max(14, innerW*22/100)
		colImage := max(16, innerW*26/100)
		colUptime := max(16, innerW*20/100)
		colPorts := max(10, innerW-colStatus-colName-colImage-colUptime-6)

		headerRow := m.styles.TableHeader.Width(innerW).Render(
			"  " +
				padRight("STATUS", colStatus) + " " +
				padRight("SERVICE", colName) + " " +
				padRight("IMAGE", colImage) + " " +
				padRight("UPTIME / STATE", colUptime) + " " +
				truncate("PORTS", colPorts),
		)

		maxRows := max(3, height-10)
		startIdx := 0
		if m.serviceCursor >= maxRows {
			startIdx = m.serviceCursor - maxRows + 1
		}
		endIdx := min(len(m.containers), startIdx+maxRows)

		var rows []string
		rows = append(rows, headerRow)
		for i := startIdx; i < endIdx; i++ {
			c := m.containers[i]
			pointer := "  "
			style := m.styles.RowNormal
			if i == m.serviceCursor {
				pointer = lipgloss.NewStyle().Foreground(colorPrimary).Bold(true).Render("▸ ")
				style = m.styles.RowSelected
			}

			portsText := c.Ports
			if portsText == "" {
				portsText = "—"
			}

			line := pointer +
				padRight(renderStatusPill(m.styles, c), colStatus) + " " +
				padRight(truncate(c.DisplayName(), colName), colName) + " " +
				padRight(truncate(c.Image, colImage), colImage) + " " +
				padRight(truncate(c.Status, colUptime), colUptime) + " " +
				truncate(portsText, colPorts)

			rows = append(rows, style.Width(innerW).Render(line))
		}
		tableBody = strings.Join(rows, "\n")
	}

	// Selected service inspector card.
	var inspector string
	if c, ok := m.selectedContainer(); ok {
		health := "n/a"
		if c.Health != "" {
			health = c.Health
		}
		infoLine := fmt.Sprintf(
			"%s %s   %s %s   %s %s   %s %s",
			m.styles.Muted.Render("Container:"), m.styles.Bold.Render(c.Name),
			m.styles.Muted.Render("ID:"), m.styles.Subtle.Render(c.ID),
			m.styles.Muted.Render("Health:"), m.styles.Subtle.Render(health),
			m.styles.Muted.Render("Ports:"), m.styles.Subtle.Render(truncate(c.Ports, 34)),
		)
		actionLine := joinKeyHints(
			renderKeyHint(m.styles, "u", "start"),
			renderKeyHint(m.styles, "s", "stop"),
			renderKeyHint(m.styles, "r", "restart"),
			renderKeyHint(m.styles, "l/enter", "logs"),
			renderKeyHint(m.styles, "U", "up all"),
			renderKeyHint(m.styles, "S", "stop all"),
			renderKeyHint(m.styles, "D", "down stack"),
			renderKeyHint(m.styles, "B", "build & up"),
		)
		inspector = m.styles.Card.Width(innerW).Render(infoLine + "\n" + actionLine)
	} else {
		actionLine := joinKeyHints(
			renderKeyHint(m.styles, "U", "up all"),
			renderKeyHint(m.styles, "P", "pull"),
			renderKeyHint(m.styles, "B", "build & up"),
			renderKeyHint(m.styles, "p", "change project path"),
			renderKeyHint(m.styles, "a", "toggle all containers"),
		)
		inspector = m.styles.Card.Width(innerW).Render(actionLine)
	}

	panelContent := summaryBar + "\n\n" + tableBody
	// Keep inspector anchored cleanly near bottom of panel.
	usedLines := strings.Count(panelContent, "\n") + 1
	inspLines := strings.Count(inspector, "\n") + 1
	padLines := max(1, height-2-usedLines-inspLines)

	full := panelContent + strings.Repeat("\n", padLines) + inspector
	return m.styles.Panel.Width(width).Height(height).Render(full)
}

func (m *Model) viewLogsTab(width, height int) string {
	innerW := max(50, width-4)

	targetLabel := "All Compose Services"
	if !m.logAllCompose && m.logTarget != "" {
		targetLabel = "Service: " + m.logTarget
	}

	left := m.styles.CardTitle.Render("Logs — " + targetLabel)
	scrollPct := fmt.Sprintf("%3.0f%%", m.logViewport.ScrollPercent()*100)
	right := m.styles.Muted.Render(fmt.Sprintf("%d lines · %s", len(m.logLines), scrollPct))
	gap := max(1, innerW-lipgloss.Width(left)-lipgloss.Width(right))
	topRow := left + strings.Repeat(" ", gap) + right

	var content string
	if m.logErr != "" {
		content = "\n" + m.styles.ToastError.Render("✕ "+m.logErr)
	} else {
		content = m.logViewport.View()
	}

	divider := lipgloss.NewStyle().Foreground(colorBorder).Render(strings.Repeat("─", innerW))
	return m.styles.Panel.Width(width).Height(height).Render(topRow + "\n" + divider + "\n" + content)
}

func (m *Model) viewSystemTab(width, height int) string {
	innerW := max(50, width-4)

	if m.systemErr != "" {
		return m.styles.Panel.Width(width).Height(height).Render(
			m.styles.ToastError.Render("✕ Could not fetch system metrics: "+m.systemErr) +
				"\n\n" + m.styles.Subtle.Render("Press r to retry."),
		)
	}
	if !m.systemLoaded {
		return m.styles.Panel.Width(width).Height(height).Render(
			"\n" + m.styles.Subtle.Render(m.spinner.View()+" Collecting VPS host & Docker metrics..."),
		)
	}

	info := m.systemInfo
	halfW := max(26, (innerW-3)/2)

	hostCard := m.styles.Card.Width(halfW).Render(strings.Join([]string{
		m.styles.CardTitle.Render("VPS Host Overview"),
		"",
		fmt.Sprintf("%s %s", m.styles.Muted.Render("Hostname: "), m.styles.Bold.Render(info.Hostname)),
		fmt.Sprintf("%s %s", m.styles.Muted.Render("OS:       "), truncate(info.OS, halfW-14)),
		fmt.Sprintf("%s %s", m.styles.Muted.Render("Uptime:   "), info.Uptime),
		fmt.Sprintf("%s %d cores  (load: %s)", m.styles.Muted.Render("CPU:      "), info.CPUCores, info.LoadAvg),
		fmt.Sprintf("%s %s", m.styles.Muted.Render("Docker:   "), info.DockerVersion),
	}, "\n"))

	barW := max(12, halfW-18)
	memDetail := fmt.Sprintf("%d / %d MB", info.MemUsedMB, info.MemTotalMB)
	diskDetail := fmt.Sprintf("%s / %s", info.DiskUsed, info.DiskTotal)
	resCard := m.styles.Card.Width(innerW - halfW - 2).Render(strings.Join([]string{
		m.styles.CardTitle.Render("Resource Utilization"),
		"",
		m.styles.Bold.Render("Memory (RAM)") + "  " + m.styles.Muted.Render(memDetail),
		renderProgressBar(info.MemPercent, barW),
		"",
		m.styles.Bold.Render("Root Disk (/)") + "  " + m.styles.Muted.Render(diskDetail),
		renderProgressBar(info.DiskPercent, barW),
	}, "\n"))

	topCards := lipgloss.JoinHorizontal(lipgloss.Top, hostCard, "  ", resCard)

	// Container resource stats table.
	var statsSection strings.Builder
	statsSection.WriteString("\n" + m.styles.CardTitle.Render("Live Container Resource Usage") + "\n")
	if len(info.Stats) == 0 {
		statsSection.WriteString(m.styles.Muted.Render("No running containers reporting stats."))
	} else {
		cName := max(16, innerW*30/100)
		cCPU := 10
		cMem := max(20, innerW*28/100)
		cNet := max(16, innerW*20/100)
		cPID := max(6, innerW-cName-cCPU-cMem-cNet-4)

		hdr := m.styles.TableHeader.Width(innerW).Render(
			padRight("CONTAINER", cName) + " " +
				padRight("CPU %", cCPU) + " " +
				padRight("MEMORY", cMem) + " " +
				padRight("NET I/O", cNet) + " " +
				truncate("PIDS", cPID),
		)
		statsSection.WriteString(hdr + "\n")
		maxStatRows := max(3, height-14)
		for i, st := range info.Stats {
			if i >= maxStatRows {
				break
			}
			line := padRight(truncate(st.Name, cName), cName) + " " +
				padRight(st.CPUPerc, cCPU) + " " +
				padRight(truncate(st.MemUsage+" ("+st.MemPerc+")", cMem), cMem) + " " +
				padRight(truncate(st.NetIO, cNet), cNet) + " " +
				truncate(st.PIDs, cPID)
			statsSection.WriteString(m.styles.RowNormal.Render(line) + "\n")
		}
	}

	return m.styles.Panel.Width(width).Height(height).Render(topCards + "\n" + statsSection.String())
}

func (m *Model) viewConsoleTab(width, height int) string {
	innerW := max(50, width-4)

	header := m.styles.CardTitle.Render("Quick Console") + "  " +
		m.styles.Muted.Render("Working directory: "+m.currentProjectDir())
	divider := lipgloss.NewStyle().Foreground(colorBorder).Render(strings.Repeat("─", innerW))

	var output string
	if len(m.consoleBlocks) == 0 {
		output = strings.Join([]string{
			m.styles.Muted.Render("Type any remote shell command below (e.g. `git status`, `git pull`, `ls -la`, `df -h`) and press Enter."),
			m.styles.Muted.Render("Commands always execute inside your active project directory."),
		}, "\n")
	} else {
		output = m.consoleViewport.View()
	}

	promptStyle := m.styles.InputBlurred
	if m.consoleFocused {
		promptStyle = m.styles.InputFocused
	}
	promptBox := promptStyle.Width(innerW).Render(m.consoleInput.View())

	// Ensure prompt sits neatly at bottom of panel.
	outLines := strings.Count(output, "\n") + 1
	targetOutH := max(4, height-7)
	var paddedOut string
	if len(m.consoleBlocks) == 0 && outLines < targetOutH {
		paddedOut = output + strings.Repeat("\n", targetOutH-outLines)
	} else {
		paddedOut = output
	}

	return m.styles.Panel.Width(width).Height(height).Render(
		header + "\n" + divider + "\n" + paddedOut + "\n" + promptBox,
	)
}

func (m *Model) viewBottomBar(width int) string {
	var hints string
	switch m.tab {
	case tabServices:
		hints = joinKeyHints(
			renderKeyHint(m.styles, "↑/↓", "select"),
			renderKeyHint(m.styles, "u/s/r", "start/stop/restart"),
			renderKeyHint(m.styles, "U/S/D", "all up/stop/down"),
			renderKeyHint(m.styles, "l", "logs"),
			renderKeyHint(m.styles, "p", "project dir"),
			renderKeyHint(m.styles, "a", "all/compose"),
			renderKeyHint(m.styles, "?", "help"),
			renderKeyHint(m.styles, "x", "servers"),
			renderKeyHint(m.styles, "q", "quit"),
		)
	case tabLogs:
		hints = joinKeyHints(
			renderKeyHint(m.styles, "f", "toggle live follow"),
			renderKeyHint(m.styles, "a", "service/all"),
			renderKeyHint(m.styles, "r", "refresh"),
			renderKeyHint(m.styles, "c", "clear"),
			renderKeyHint(m.styles, "g/G", "top/bottom"),
			renderKeyHint(m.styles, "↑/↓/PgUp/PgDn", "scroll"),
			renderKeyHint(m.styles, "?", "help"),
		)
	case tabSystem:
		hints = joinKeyHints(
			renderKeyHint(m.styles, "r", "refresh metrics"),
			renderKeyHint(m.styles, "p", "project dir"),
			renderKeyHint(m.styles, "1-4/tab", "switch tab"),
			renderKeyHint(m.styles, "?", "help"),
			renderKeyHint(m.styles, "q", "quit"),
		)
	case tabConsole:
		hints = joinKeyHints(
			renderKeyHint(m.styles, "enter", "run"),
			renderKeyHint(m.styles, "↑/↓", "history"),
			renderKeyHint(m.styles, "PgUp/PgDn", "scroll"),
			renderKeyHint(m.styles, "esc", "unfocus"),
			renderKeyHint(m.styles, "tab", "next tab"),
			renderKeyHint(m.styles, "clear", "clear output"),
		)
	}

	toast := m.renderToast()
	if toast == "" {
		return "\n" + hints
	}
	return toast + "\n" + hints
}

func (m *Model) renderToast() string {
	if m.toast.text == "" {
		return ""
	}
	switch m.toast.kind {
	case toastSuccess:
		return m.styles.ToastSuccess.Render("✓ " + m.toast.text)
	case toastError:
		return m.styles.ToastError.Render("✕ " + m.toast.text)
	default:
		return m.styles.ToastInfo.Render("ℹ " + m.toast.text)
	}
}

func (m *Model) viewConfirmModal() string {
	boxW := min(62, max(42, m.width-12))
	box := m.styles.ModalBox
	titleStyle := m.styles.ModalTitle
	if m.confirm.danger {
		box = m.styles.ModalDangerBox
		titleStyle = m.styles.PillDanger
	}

	var lines []string
	lines = append(lines, titleStyle.Render(m.confirm.title))
	lines = append(lines, "")
	lines = append(lines, m.styles.Subtle.Render(m.confirm.description))
	if m.confirm.commandHint != "" {
		lines = append(lines, "")
		lines = append(lines, m.styles.ServerBadge.Render("$ "+m.confirm.commandHint))
	}
	lines = append(lines, "")
	lines = append(lines, joinKeyHints(
		renderKeyHint(m.styles, "y / enter", "confirm"),
		renderKeyHint(m.styles, "n / esc", "cancel"),
	))

	return box.Width(boxW).Render(strings.Join(lines, "\n"))
}

func (m *Model) viewProjectModal() string {
	boxW := min(88, max(54, m.width-8))

	inputStyle := m.styles.InputFocused
	if m.projectFocusList {
		inputStyle = m.styles.InputBlurred
	}

	var discoveredSection string
	if m.discoverLoading {
		discoveredSection = m.styles.Subtle.Render(m.spinner.View() + " Scanning VPS for Docker Compose projects & active stacks...")
	} else if len(m.discoveredProjs) == 0 {
		discoveredSection = m.styles.Muted.Render("No compose files auto-discovered under ~, /srv, or /opt. Type any path above.")
	} else {
		maxShow := 8
		startIdx := 0
		if m.discoveredCursor >= maxShow {
			startIdx = m.discoveredCursor - maxShow + 1
		}
		endIdx := min(len(m.discoveredProjs), startIdx+maxShow)

		var rows []string
		for i := startIdx; i < endIdx; i++ {
			proj := m.discoveredProjs[i]
			prefix := "  "
			style := m.styles.Subtle
			if m.projectFocusList && i == m.discoveredCursor {
				prefix = lipgloss.NewStyle().Foreground(colorPrimary).Bold(true).Render("▸ ")
				style = m.styles.RowSelected
			}

			fileTag := ""
			if proj.ComposeFile != "" {
				fileTag = "  " + m.styles.PillInfo.Render(proj.ComposeFile)
			}
			activeTag := ""
			if proj.Active {
				statusText := "● active"
				if proj.Status != "" {
					statusText = "● " + proj.Status
				}
				activeTag = "  " + m.styles.PillRunning.Render(statusText)
			}

			dirText := truncate(proj.Dir, max(20, boxW-38))
			line := prefix + "📁 " + dirText + fileTag + activeTag
			rows = append(rows, style.Width(boxW-8).Render(line))
		}
		discoveredSection = strings.Join(rows, "\n")
	}

	content := strings.Join([]string{
		m.styles.ModalTitle.Render("Select Remote Compose Project"),
		m.styles.Subtle.Render("Type a folder (or full .yml path) or pick a discovered project below."),
		"",
		m.styles.InputLabel.Render("Project Path"),
		inputStyle.Width(boxW - 6).Render(m.projectInput.View()),
		"",
		m.styles.InputLabel.Render("Discovered Compose Files & Active Stacks on VPS"),
		discoveredSection,
		"",
		joinKeyHints(
			renderKeyHint(m.styles, "enter", "apply & save"),
			renderKeyHint(m.styles, "tab / ↓", "toggle input/list"),
			renderKeyHint(m.styles, "esc", "cancel"),
		),
	}, "\n")

	return m.styles.ModalBox.Width(boxW).Render(content)
}

func (m *Model) viewServerFormModal() string {
	boxW := min(68, max(48, m.width-10))
	title := "Add New VPS Profile"
	if m.formEditingName != "" {
		title = fmt.Sprintf("Edit VPS Profile — %s", m.formEditingName)
	}

	labels := []string{
		"Profile Name *",
		"Host / IP[:port] *",
		"SSH Username *",
		"Private Key (filename in ~/.ssh or full path; blank for ssh-agent)",
		"Remote Project Directory (Docker Compose folder)",
		"Compose File (optional, e.g. docker-compose.prod.yml)",
	}

	var fields []string
	for i, lbl := range labels {
		boxStyle := m.styles.InputBlurred
		if i == m.formFocus {
			boxStyle = m.styles.InputFocused
		}
		fields = append(fields, m.styles.InputLabel.Render(lbl)+"\n"+boxStyle.Width(boxW-6).Render(m.formInputs[i].View()))
	}

	var errLine string
	if m.formErr != "" {
		errLine = "\n" + m.styles.ToastError.Render("✕ "+m.formErr)
	}

	content := strings.Join([]string{
		m.styles.ModalTitle.Render(title),
		"",
		strings.Join(fields, "\n") + errLine,
		"",
		joinKeyHints(
			renderKeyHint(m.styles, "tab / ↑↓", "next field"),
			renderKeyHint(m.styles, "ctrl+s / enter", "save"),
			renderKeyHint(m.styles, "esc", "cancel"),
		),
	}, "\n")

	return m.styles.ModalBox.Width(boxW).Render(content)
}

func (m *Model) viewHelpModal() string {
	boxW := min(76, max(54, m.width-10))
	colW := (boxW - 10) / 2

	leftCol := lipgloss.NewStyle().Width(colW).Render(strings.Join([]string{
		m.styles.CardTitle.Render("Navigation & Global"),
		renderKeyHint(m.styles, "1 - 4", "Switch tabs directly"),
		renderKeyHint(m.styles, "tab", "Next / previous tab"),
		renderKeyHint(m.styles, "p", "Change / discover project dir"),
		renderKeyHint(m.styles, "x", "Disconnect to server picker"),
		renderKeyHint(m.styles, "?", "Toggle this help dialog"),
		renderKeyHint(m.styles, "q / ctrl+c", "Quit cleanly"),
		"",
		m.styles.CardTitle.Render("Logs & Console"),
		renderKeyHint(m.styles, "f", "Toggle live log follow (-f)"),
		renderKeyHint(m.styles, "a", "Toggle single service / all logs"),
		renderKeyHint(m.styles, "g / G", "Jump to top / bottom of logs"),
		renderKeyHint(m.styles, "c", "Clear logs or console view"),
	}, "\n"))

	rightCol := lipgloss.NewStyle().Width(colW).Render(strings.Join([]string{
		m.styles.CardTitle.Render("Single Service Actions"),
		renderKeyHint(m.styles, "u", "Start / up selected service"),
		renderKeyHint(m.styles, "s", "Stop selected service"),
		renderKeyHint(m.styles, "r", "Restart selected service"),
		renderKeyHint(m.styles, "l / enter", "Open logs for selected"),
		renderKeyHint(m.styles, "a", "Toggle Compose / All VPS"),
		"",
		m.styles.CardTitle.Render("Stack-Wide Compose Actions"),
		renderKeyHint(m.styles, "U", "Up ALL services (up -d)"),
		renderKeyHint(m.styles, "S", "Stop ALL services"),
		renderKeyHint(m.styles, "R", "Restart ALL services"),
		renderKeyHint(m.styles, "D", "Down stack (compose down)"),
		renderKeyHint(m.styles, "B", "Rebuild & up (--build)"),
		renderKeyHint(m.styles, "P", "Pull latest images"),
	}, "\n"))

	body := strings.Join([]string{
		m.styles.ModalTitle.Render("Keyboard Shortcuts"),
		"",
		lipgloss.JoinHorizontal(lipgloss.Top, leftCol, "    ", rightCol),
		"",
		renderKeyHint(m.styles, "esc / ?", "close"),
	}, "\n")

	return m.styles.ModalBox.Width(boxW).Render(body)
}
