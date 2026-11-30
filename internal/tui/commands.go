package tui

import (
	"context"
	"time"

	tea "charm.land/bubbletea/v2"
	"github.com/Yisusocanto/gosh/internal/config"
	"github.com/Yisusocanto/gosh/internal/docker"
	"github.com/Yisusocanto/gosh/internal/sshclient"
)

func connectCmd(ctx context.Context, profile config.ServerProfile) tea.Cmd {
	return func() tea.Msg {
		dialCtx, cancel := context.WithTimeout(ctx, 15*time.Second)
		defer cancel()

		client, err := sshclient.Connect(dialCtx, profile)
		return connectResultMsg{
			profile: profile,
			client:  client,
			err:     err,
		}
	}
}

func fetchContainersCmd(ctx context.Context, svc *docker.Service, showAll bool) tea.Cmd {
	return func() tea.Msg {
		reqCtx, cancel := context.WithTimeout(ctx, 20*time.Second)
		defer cancel()

		var (
			items []docker.Container
			err   error
		)
		if showAll {
			items, err = svc.ListAllContainers(reqCtx)
		} else {
			items, err = svc.ListComposeServices(reqCtx)
		}
		return containersLoadedMsg{
			containers: items,
			showAll:    showAll,
			err:        err,
		}
	}
}

func runDockerActionCmd(ctx context.Context, fn func(context.Context) (docker.ActionResult, error)) tea.Cmd {
	return func() tea.Msg {
		actionCtx, cancel := context.WithTimeout(ctx, 5*time.Minute)
		defer cancel()

		res, err := fn(actionCtx)
		return dockerActionDoneMsg{result: res, err: err}
	}
}

func fetchLogsCmd(ctx context.Context, svc *docker.Service, target string, isCompose bool, tail int) tea.Cmd {
	return func() tea.Msg {
		reqCtx, cancel := context.WithTimeout(ctx, 20*time.Second)
		defer cancel()

		content, err := svc.FetchLogs(reqCtx, target, isCompose, tail)
		return logsLoadedMsg{
			target:  target,
			content: content,
			err:     err,
		}
	}
}

func startLogStreamCmd(ctx context.Context, svc *docker.Service, streamID int, target string, isCompose bool, tail int) tea.Cmd {
	return func() tea.Msg {
		lines := make(chan string, 256)
		done := make(chan error, 1)

		go func() {
			defer close(lines)
			err := svc.StreamLogs(ctx, target, isCompose, tail, func(line string) {
				select {
				case lines <- line:
				case <-ctx.Done():
				}
			})
			done <- err
			close(done)
		}()

		return logStreamStartedMsg{
			streamID: streamID,
			lines:    lines,
			done:     done,
		}
	}
}

func waitNextLogLineCmd(streamID int, lines <-chan string, done <-chan error) tea.Cmd {
	return func() tea.Msg {
		line, ok := <-lines
		if ok {
			return logStreamLineMsg{
				streamID: streamID,
				line:     line,
			}
		}
		var err error
		if done != nil {
			err = <-done
		}
		return logStreamEndedMsg{
			streamID: streamID,
			err:      err,
		}
	}
}

func fetchSystemInfoCmd(ctx context.Context, svc *docker.Service) tea.Cmd {
	return func() tea.Msg {
		reqCtx, cancel := context.WithTimeout(ctx, 20*time.Second)
		defer cancel()

		info, err := svc.SystemStats(reqCtx)
		return systemInfoLoadedMsg{info: info, err: err}
	}
}

func discoverProjectsCmd(ctx context.Context, svc *docker.Service) tea.Cmd {
	return func() tea.Msg {
		reqCtx, cancel := context.WithTimeout(ctx, 15*time.Second)
		defer cancel()

		projects, err := svc.DiscoverProjects(reqCtx)
		return projectsDiscoveredMsg{projects: projects, err: err}
	}
}

func runConsoleCmd(ctx context.Context, svc *docker.Service, rawCmd string) tea.Cmd {
	return func() tea.Msg {
		reqCtx, cancel := context.WithTimeout(ctx, 2*time.Minute)
		defer cancel()

		res, err := svc.RunInProject(reqCtx, rawCmd)
		return consoleResultMsg{
			command: rawCmd,
			result:  res,
			err:     err,
		}
	}
}

func clearToastAfterCmd(id int, d time.Duration) tea.Cmd {
	return tea.Tick(d, func(time.Time) tea.Msg {
		return clearToastMsg{id: id}
	})
}

func autoRefreshTickCmd() tea.Cmd {
	return tea.Tick(15*time.Second, func(t time.Time) tea.Msg {
		return autoRefreshTickMsg{at: t}
	})
}
