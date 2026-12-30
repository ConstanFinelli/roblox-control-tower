package agentrunner

import (
	"bufio"
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"log"
	"os/exec"
	"strings"
	"sync"
	"time"

	"roblox-control-tower/backend/internal/db"
	"roblox-control-tower/backend/internal/models"
)

const (
	maxOutputLogBytes = 128 * 1024
	defaultTimeout    = 20 * time.Minute
)

// Runner executes queued agent tasks using the local official `agy` CLI.
type Runner struct {
	store    *db.Store
	agyBin   string
	onUpdate func(projectID string)

	mu      sync.Mutex
	active  map[int64]context.CancelFunc  // taskID -> cancel
	projRun map[string]int64              // projectID -> active taskID
}

// New creates a Runner backed by store and optional WebSocket notification callback.
func New(store *db.Store, agyBin string, onUpdate func(projectID string)) *Runner {
	bin := strings.TrimSpace(agyBin)
	if bin == "" {
		if found, err := exec.LookPath("agy"); err == nil {
			bin = found
		}
	}
	return &Runner{
		store:    store,
		agyBin:   bin,
		onUpdate: onUpdate,
		active:   make(map[int64]context.CancelFunc),
		projRun:  make(map[string]int64),
	}
}

// CLIStatus inspects local `agy` availability, Remote Control daemon state, and account quota usage.
func (r *Runner) CLIStatus(ctx context.Context) models.AgentsCLIStatusResponse {
	resp := models.AgentsCLIStatusResponse{
		Installed:           r.agyBin != "",
		BinaryPath:          r.agyBin,
		RemoteControlStatus: "unknown",
		Quota:               []models.CLIQuotaEntry{},
	}
	if r.agyBin == "" {
		return resp
	}

	rcCtx, rcCancel := context.WithTimeout(ctx, 6*time.Second)
	rcOut, _ := runSimple(rcCtx, r.agyBin, "remote-control", "status")
	rcCancel()
	resp.RemoteControlRaw = strings.TrimSpace(rcOut)
	resp.RemoteControlStatus = parseRemoteControlStatus(resp.RemoteControlRaw)

	uCtx, uCancel := context.WithTimeout(ctx, 8*time.Second)
	uOut, uErr := runSimple(uCtx, r.agyBin, "usage")
	uCancel()
	if uErr != nil {
		resp.QuotaError = uErr.Error()
	} else {
		resp.Quota = parseUsageOutput(uOut)
	}
	return resp
}

// ControlRemote starts or stops the official `agy remote-control` daemon.
func (r *Runner) ControlRemote(ctx context.Context, action string) (models.AgentsCLIStatusResponse, error) {
	if r.agyBin == "" {
		return models.AgentsCLIStatusResponse{}, errors.New("no se encontró el binario `agy` en PATH")
	}
	action = strings.ToLower(strings.TrimSpace(action))
	if action != "start" && action != "stop" {
		return models.AgentsCLIStatusResponse{}, errors.New("action debe ser 'start' o 'stop'")
	}

	cmdCtx, cancel := context.WithTimeout(ctx, 15*time.Second)
	defer cancel()
	if out, err := runSimple(cmdCtx, r.agyBin, "remote-control", action); err != nil {
		return r.CLIStatus(ctx), fmt.Errorf("agy remote-control %s falló: %w (%s)", action, err, strings.TrimSpace(out))
	}
	return r.CLIStatus(ctx), nil
}

// EnqueueAndRun validates, persists, and launches an `agy --print` task for a project.
func (r *Runner) EnqueueAndRun(parentCtx context.Context, proj models.ProjectSummary, req models.CreateAgentTaskRequest) (models.AgentTask, error) {
	if r.agyBin == "" {
		return models.AgentTask{}, errors.New("no se encontró el CLI `agy` instalado en esta máquina")
	}
	skill := strings.TrimSpace(req.Skill)
	promptText := strings.TrimSpace(req.Prompt)
	if skill == "" && promptText == "" {
		return models.AgentTask{}, errors.New("indicá una skill o instrucciones para el agente")
	}
	fullPrompt := promptText
	if skill != "" {
		if !strings.HasPrefix(skill, "/") {
			skill = "/" + skill
		}
		if fullPrompt == "" {
			fullPrompt = skill
		} else if !strings.HasPrefix(fullPrompt, skill) {
			fullPrompt = skill + " " + fullPrompt
		}
	}

	mode := strings.ToLower(strings.TrimSpace(req.Mode))
	if mode == "" {
		mode = "plan"
	}
	if mode != "plan" && mode != "accept-edits" && mode != "auto" {
		return models.AgentTask{}, fmt.Errorf("modo inválido: %q (usá plan, accept-edits o auto)", mode)
	}
	modelName := strings.TrimSpace(req.Model)

	r.mu.Lock()
	if existingTaskID, busy := r.projRun[proj.ID]; busy {
		r.mu.Unlock()
		return models.AgentTask{}, fmt.Errorf("el proyecto %s ya tiene la tarea #%d en ejecución", proj.ID, existingTaskID)
	}
	r.mu.Unlock()

	now := time.Now().UTC()
	run, err := r.store.UpsertAgentHeartbeat(models.AgentHeartbeatRequest{
		ProjectID: proj.ID,
		AgentRole: "agy-cli",
		Skill:     skill,
		Iteration: maxInt(1, proj.State.Iteration),
		Status:    "running",
		Summary:   truncate(fullPrompt, 120),
	})
	if err != nil {
		return models.AgentTask{}, err
	}

	task, err := r.store.CreateAgentTask(models.AgentTask{
		ProjectID: proj.ID,
		Skill:     skill,
		Prompt:    fullPrompt,
		Mode:      mode,
		Model:     modelName,
		Sandbox:   req.Sandbox,
		Status:    "running",
		RunID:     run.ID,
		StartedAt: &now,
	})
	if err != nil {
		_, _ = r.store.FinishAgentRun(run.ID, "failed", err.Error())
		return models.AgentTask{}, err
	}

	taskCtx, cancel := context.WithTimeout(parentCtx, defaultTimeout)
	r.mu.Lock()
	r.active[task.ID] = cancel
	r.projRun[proj.ID] = task.ID
	r.mu.Unlock()

	r.notify(proj.ID)

	go r.execute(taskCtx, cancel, task, proj.LocalPath)
	return task, nil
}

// Cancel requests cancellation of a running task by ID.
func (r *Runner) Cancel(taskID int64) error {
	r.mu.Lock()
	cancel, ok := r.active[taskID]
	r.mu.Unlock()
	if !ok {
		return errors.New("la tarea no está en ejecución")
	}
	cancel()
	return nil
}

func (r *Runner) execute(ctx context.Context, cancel context.CancelFunc, task models.AgentTask, workDir string) {
	defer func() {
		cancel()
		r.mu.Lock()
		delete(r.active, task.ID)
		if r.projRun[task.ProjectID] == task.ID {
			delete(r.projRun, task.ProjectID)
		}
		r.mu.Unlock()
	}()

	args := []string{
		"--print", task.Prompt,
		"--output-format", "text",
		"--print-timeout", "20m",
		"--mode", task.Mode,
	}
	if task.Sandbox {
		args = append(args, "--sandbox")
	}
	if task.Model != "" {
		args = append(args, "--model", task.Model)
	}

	cmd := exec.CommandContext(ctx, r.agyBin, args...)
	cmd.Dir = workDir

	stdout, err := cmd.StdoutPipe()
	if err != nil {
		r.finishTask(task, "failed", -1, err.Error(), "")
		return
	}
	stderr, err := cmd.StderrPipe()
	if err != nil {
		r.finishTask(task, "failed", -1, err.Error(), "")
		return
	}
	if errors.Is(ctx.Err(), context.Canceled) {
		r.finishTask(task, "cancelled", -1, "Cancelado por el usuario", "")
		return
	}
	if err := cmd.Start(); err != nil {
		if errors.Is(ctx.Err(), context.Canceled) {
			r.finishTask(task, "cancelled", -1, "Cancelado por el usuario", "")
			return
		}
		r.finishTask(task, "failed", -1, "no se pudo iniciar agy: "+err.Error(), "")
		return
	}

	var logMu sync.Mutex
	var logBuf bytes.Buffer
	appendLine := func(line string) {
		logMu.Lock()
		logBuf.WriteString(line)
		logBuf.WriteByte('\n')
		if logBuf.Len() > maxOutputLogBytes {
			trimmed := append([]byte("...[truncado]...\n"), logBuf.Bytes()[logBuf.Len()-maxOutputLogBytes:]...)
			logBuf.Reset()
			logBuf.Write(trimmed)
		}
		logMu.Unlock()
	}

	var wg sync.WaitGroup
	streamReader := func(rdr io.Reader) {
		defer wg.Done()
		sc := bufio.NewScanner(rdr)
		sc.Buffer(make([]byte, 64*1024), 1024*1024)
		for sc.Scan() {
			appendLine(sc.Text())
		}
	}
	wg.Add(2)
	go streamReader(stdout)
	go streamReader(stderr)

	// Periodic flush so the web UI sees streaming logs & keeps heartbeat fresh.
	doneFlush := make(chan struct{})
	go func() {
		ticker := time.NewTicker(1500 * time.Millisecond)
		defer ticker.Stop()
		for {
			select {
			case <-doneFlush:
				return
			case <-ticker.C:
				logMu.Lock()
				snap := logBuf.String()
				logMu.Unlock()
				task.OutputLog = snap
				_ = r.store.UpdateAgentTask(task)
				if task.RunID > 0 {
					_, _ = r.store.UpsertAgentHeartbeat(models.AgentHeartbeatRequest{
						RunID:     task.RunID,
						ProjectID: task.ProjectID,
						Status:    "running",
					})
				}
				r.notify(task.ProjectID)
			}
		}
	}()

	wg.Wait()
	waitErr := cmd.Wait()
	close(doneFlush)

	logMu.Lock()
	finalLog := logBuf.String()
	logMu.Unlock()

	if errors.Is(ctx.Err(), context.Canceled) {
		r.finishTask(task, "cancelled", -1, "Cancelado por el usuario", finalLog)
		return
	}
	if errors.Is(ctx.Err(), context.DeadlineExceeded) {
		r.finishTask(task, "failed", -1, "Tiempo máximo agotado (20 min)", finalLog)
		return
	}
	if waitErr != nil {
		exitCode := -1
		var exitErr *exec.ExitError
		if errors.As(waitErr, &exitErr) {
			exitCode = exitErr.ExitCode()
		}
		r.finishTask(task, "failed", exitCode, waitErr.Error(), finalLog)
		return
	}
	r.finishTask(task, "completed", 0, "", finalLog)
}

func (r *Runner) finishTask(task models.AgentTask, status string, exitCode int, errMsg, outputLog string) {
	now := time.Now().UTC()
	task.Status = status
	task.ExitCode = exitCode
	task.ErrorMsg = errMsg
	task.OutputLog = outputLog
	task.FinishedAt = &now
	if err := r.store.UpdateAgentTask(task); err != nil {
		log.Printf("[agentrunner] update task #%d failed: %v", task.ID, err)
	}
	if task.RunID > 0 {
		runStatus := "completed"
		summary := "Tarea finalizada OK"
		if status == "failed" || status == "cancelled" {
			runStatus = "failed"
			summary = errMsg
			if summary == "" {
				summary = "Tarea " + status
			}
		}
		_, _ = r.store.FinishAgentRun(task.RunID, runStatus, truncate(summary, 160))
	}
	r.notify(task.ProjectID)
}

func (r *Runner) notify(projectID string) {
	if r.onUpdate != nil {
		r.onUpdate(projectID)
	}
}

func runSimple(ctx context.Context, bin string, args ...string) (string, error) {
	cmd := exec.CommandContext(ctx, bin, args...)
	out, err := cmd.CombinedOutput()
	return string(out), err
}

func parseRemoteControlStatus(raw string) string {
	lower := strings.ToLower(raw)
	switch {
	case strings.Contains(lower, "not running"), strings.Contains(lower, "stopped"):
		return "stopped"
	case strings.Contains(lower, "running"):
		return "running"
	default:
		return "unknown"
	}
}

func parseUsageOutput(raw string) []models.CLIQuotaEntry {
	out := make([]models.CLIQuotaEntry, 0)
	for _, line := range strings.Split(strings.ReplaceAll(raw, "\r\n", "\n"), "\n") {
		line = strings.TrimSpace(line)
		if line == "" {
			continue
		}
		parts := strings.Split(line, "\t")
		if len(parts) < 3 {
			continue
		}
		entry := models.CLIQuotaEntry{
			Group:     strings.TrimSpace(parts[0]),
			LimitName: strings.TrimSpace(parts[1]),
			Remaining: strings.TrimSpace(parts[2]),
		}
		if len(parts) >= 4 {
			entry.ResetAt = strings.TrimSpace(parts[3])
		}
		out = append(out, entry)
	}
	return out
}

func truncate(s string, maxRunes int) string {
	runes := []rune(s)
	if len(runes) <= maxRunes {
		return s
	}
	return string(runes[:maxRunes]) + "…"
}

func maxInt(a, b int) int {
	if a > b {
		return a
	}
	return b
}
