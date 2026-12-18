package tui

import (
	"context"
	"errors"
	"fmt"
	"regexp"
	"strconv"
	"time"

	"github.com/f1bonacc1/process-compose/src/app"
	"github.com/f1bonacc1/process-compose/src/types"
	"github.com/gdamore/tcell/v2"
	"github.com/rivo/tview"
	"github.com/rs/zerolog/log"
)

type tableRowValues struct {
	icon      string
	iconColor tcell.Color
	fgColor   tcell.Color
	bgColor   tcell.Color
	pid       string
	name      string
	ns        string
	status    string
	age       string
	mem       string
	cpu       string
	health    string
	restarts  string
	exitCode  string
}

var (
	DetachOnSuccessMessage = "All processes started successfully, detached from TUI"
)

func (pv *pcView) fillTableData() {
	if pv.project == nil {
		return
	}
	runningProcCount := 0
	totalMem := int64(0)
	totalCPU := 0.0
	pv.procStatesMtx.Lock()
	states := pv.procStates
	pv.procStatesMtx.Unlock()
	if states == nil {
		log.Error().Msg("failed to get processes state")
		return
	}
	sorter := pv.getTableSorter()
	err := sortProcessesState(sorter.sortByColumn, sorter.isAsc, states)
	if err != nil {
		log.Err(err).Msg("failed to sort states")
		return
	}
	// Enrich interactive processes with terminal activity time (more accurate than log buffer)
	for i := range states.States {
		s := &states.States[i]
		if pv.isInteractive(s.Name) {
			ptyFile := pv.project.GetProcessPty(s.Name)
			// Drain the PTY regardless of which pane is focused, otherwise an
			// unfocused interactive process blocks once its buffer fills (#508).
			pv.termView.EnsureDraining(ptyFile)
			if t := pv.termView.GetLastActivityTime(ptyFile); !t.IsZero() {
				s.LastActivityTime = &t
			}
			s.MaxLogicalLine = pv.termView.GetMaxLogicalLine(ptyFile)
		}
	}

	// Update activity/silence monitor notifications
	pv.monitor.updateNotifications(states.States)

	// Report watch-triggered restarts, coalesced so a burst stays readable.
	if msg := pv.watchNotifier.observe(states.States, time.Now()); msg != "" {
		pv.attentionMessage(msg, watchMessageDuration, false)
	}

	selectedName := pv.getSelectedProcName()
	showPass := false
	row := 1
	succeeded := true
	for _, state := range states.States {
		if !pv.isNsSelected(state.Namespace) {
			pv.procTable.RemoveRow(row)
			continue
		}
		if state.Status == types.ProcessStateDisabled && pv.hideDisabled.Load() {
			pv.procTable.RemoveRow(row)
			continue
		}
		if !pv.matchProcRegex(state.Name) {
			pv.procTable.RemoveRow(row)
			continue
		}

		succeeded = succeeded && state.IsReady()

		rowVals := pv.getTableRowValues(state)
		setRowValues(pv.procTable, row, rowVals)
		if state.IsRunning {
			runningProcCount += 1
			if state.Mem > 0 {
				totalMem += state.Mem
			}
			if state.CPU > 0 {
				totalCPU += state.CPU
			}
		}
		if state.Name == selectedName && pv.isPassModeNeeded(&state) {
			showPass = true
		}
		row += 1
	}

	// remove unnecessary rows, don't forget the title row (-1)
	if pv.procTable.GetRowCount()-1 > row-1 {
		for i := len(states.States); i < pv.procTable.GetRowCount()-1; i++ {
			pv.procTable.RemoveRow(i)
		}
	}
	if pv.selectedNsChanged.Swap(false) {
		pv.procTable.Select(1, 1)
	} else {
		pv.followSelectedProcess(selectedName)
	}

	if pv.procCountCell != nil {
		nsLbl := ""
		if pv.getSelectedNs() != AllNS {
			nsLbl = " (" + pv.getSelectedNs() + ")"
		}
		pv.procCountCell.SetText(fmt.Sprintf("%d/%d%s", runningProcCount, len(pv.procNames), nsLbl))
	}
	if pv.procMemCpuCell != nil {
		nsLbl := ""
		if pv.getSelectedNs() != AllNS {
			nsLbl = " (" + pv.getSelectedNs() + ")"
		}
		pv.procMemCpuCell.SetText(fmt.Sprintf("%s | %s%s", getStrForMem(totalMem, true), getStrForCPU(totalCPU, true), nsLbl))
	}

	pv.autoAdjustProcTableHeight()
	if showPass {
		pv.commandModeType = commandModePassword
		pv.redrawGrid()
	}

	if succeeded && pv.detachOnSuccess {
		pv.handleShutDown()
		fmt.Println(DetachOnSuccessMessage)
		app.PrintStatesAsTable(states.States)
	}
}

func (pv *pcView) getMaxProcHeight() int {
	_, _, _, gridHeight := pv.mainGrid.GetRect()
	const padding = 7
	_, _, _, helpHeight := pv.helpFooter.GetRect()
	gridHeight = gridHeight - pv.statTable.GetRowCount() - helpHeight - padding
	return gridHeight / 2
}

func setRowValues(procTable *tview.Table, row int, rowVals tableRowValues) {
	sel := reversedStyle(rowVals.fgColor, rowVals.bgColor)
	selIcon := reversedStyle(rowVals.iconColor, rowVals.bgColor)
	procTable.SetCell(row, int(ProcessStateIcon), tview.NewTableCell(rowVals.icon).SetAlign(tview.AlignCenter).SetExpansion(0).SetTextColor(rowVals.iconColor).SetSelectedStyle(selIcon))
	procTable.SetCell(row, int(ProcessStatePid), tview.NewTableCell(rowVals.pid).SetAlign(tview.AlignRight).SetExpansion(0).SetTextColor(rowVals.fgColor).SetSelectedStyle(sel))
	procTable.SetCell(row, int(ProcessStateName), tview.NewTableCell(rowVals.name).SetAlign(tview.AlignLeft).SetExpansion(1).SetTextColor(rowVals.fgColor).SetSelectedStyle(sel))
	procTable.SetCell(row, int(ProcessStateNamespace), tview.NewTableCell(rowVals.ns).SetAlign(tview.AlignLeft).SetExpansion(1).SetTextColor(rowVals.fgColor).SetSelectedStyle(sel))
	procTable.SetCell(row, int(ProcessStateStatus), tview.NewTableCell(rowVals.status).SetAlign(tview.AlignLeft).SetExpansion(1).SetTextColor(rowVals.fgColor).SetSelectedStyle(sel))
	procTable.SetCell(row, int(ProcessStateAge), tview.NewTableCell(rowVals.age).SetAlign(tview.AlignLeft).SetExpansion(1).SetTextColor(rowVals.fgColor).SetSelectedStyle(sel))
	procTable.SetCell(row, int(ProcessStateHealth), tview.NewTableCell(rowVals.health).SetAlign(tview.AlignLeft).SetExpansion(1).SetTextColor(rowVals.fgColor).SetSelectedStyle(sel))
	procTable.SetCell(row, int(ProcessStateMem), tview.NewTableCell(rowVals.mem).SetAlign(tview.AlignLeft).SetExpansion(1).SetTextColor(rowVals.fgColor).SetSelectedStyle(sel))
	procTable.SetCell(row, int(ProcessStateCPU), tview.NewTableCell(rowVals.cpu).SetAlign(tview.AlignLeft).SetExpansion(1).SetTextColor(rowVals.fgColor).SetSelectedStyle(sel))
	procTable.SetCell(row, int(ProcessStateRestarts), tview.NewTableCell(rowVals.restarts).SetAlign(tview.AlignRight).SetExpansion(0).SetTextColor(rowVals.fgColor).SetSelectedStyle(sel))
	procTable.SetCell(row, int(ProcessStateExit), tview.NewTableCell(rowVals.exitCode).SetAlign(tview.AlignRight).SetExpansion(0).SetTextColor(rowVals.fgColor).SetSelectedStyle(sel))
}

func (pv *pcView) onTableSelectionChange(_, _ int) {
	name := pv.getSelectedProcName()
	if len(name) == 0 {
		return
	}

	// Monitor: previous process loses focus, new process gains focus
	if pv.prevSelectedProc != "" && pv.prevSelectedProc != name {
		pv.monitor.onProcessUnfocused(pv.prevSelectedProc, pv.getProcessLastActivity(pv.prevSelectedProc))
	}
	pv.monitor.onProcessFocused(name)
	pv.prevSelectedProc = name

	if pv.commandModeType == commandModeDisabled {
		pv.commandModeType = commandModeOff
	}
	pv.logsText.resetSearch()
	pv.updateHelpTextView()
	pv.logsText.SetTitle(name)
	pv.showLog(name)

	// Update terminal view for interactive processes
	if pv.isInteractive(name) {
		pty := pv.project.GetProcessPty(name)
		pv.termView.SetPty(pty)
		pv.termView.SetTitle(name)
		pv.redrawGrid()
	} else if pv.currentProcInteractive {
		// Was previously interactive, now not - redraw to show logs
		pv.termView.Stop()
		pv.redrawGrid()
	}

	pv.showPassIfNeeded()
}

func (pv *pcView) showPassIfNeeded() {
	state, err := pv.getSelectedProcState()
	if err != nil {
		return
	}
	if pv.isPassModeNeeded(state) {
		pv.commandModeType = commandModePassword
		pv.redrawGrid()
	}
}

func (pv *pcView) isPassModeNeeded(state *types.ProcessState) bool {
	return state.IsRunning &&
		state.IsElevated &&
		!state.PasswordProvided &&
		pv.commandModeType == commandModeOff &&
		!pv.project.IsRemote()
}

func (pv *pcView) getSelectedProcState() (*types.ProcessState, error) {
	name := pv.getSelectedProcName()
	if len(name) == 0 {
		return nil, errors.New("no process selected")
	}
	return pv.project.GetProcessState(name)
}

func (pv *pcView) createProcTable() *tview.Table {
	table := tview.NewTable().SetBorders(false).SetSelectable(true, false)
	pv.procColumns = map[ColumnID]string{
		ProcessStateIcon:      "●",
		ProcessStatePid:       "PID(P)",
		ProcessStateName:      "NAME(N)",
		ProcessStateNamespace: "NAMESPACE(C)",
		ProcessStateStatus:    "STATUS(S)",
		ProcessStateAge:       "AGE(A)",
		ProcessStateHealth:    "HEALTH(H)",
		ProcessStateMem:       "MEM(M)",
		ProcessStateCPU:       "CPU(U)",
		ProcessStateRestarts:  "RESTARTS(R)",
		ProcessStateExit:      "EXIT CODE(E)",
	}

	table.Select(1, 1).SetFixed(1, 0).SetInputCapture(func(event *tcell.EventKey) *tcell.EventKey {
		switch event.Key() {
		case tcell.KeyRune:
			if event.Rune() == 'S' {
				pv.setTableSorter(ProcessStateStatus)
			} else if event.Rune() == 'N' {
				pv.setTableSorter(ProcessStateName)
			} else if event.Rune() == 'C' {
				pv.setTableSorter(ProcessStateNamespace)
			} else if event.Rune() == 'A' {
				pv.setTableSorter(ProcessStateAge)
			} else if event.Rune() == 'H' {
				pv.setTableSorter(ProcessStateHealth)
			} else if event.Rune() == 'M' {
				pv.setTableSorter(ProcessStateMem)
			} else if event.Rune() == 'U' {
				pv.setTableSorter(ProcessStateCPU)
			} else if event.Rune() == 'R' {
				pv.setTableSorter(ProcessStateRestarts)
			} else if event.Rune() == 'E' {
				pv.setTableSorter(ProcessStateExit)
			} else if event.Rune() == 'P' {
				pv.setTableSorter(ProcessStatePid)
			}
		}
		return event
	})
	for i := 0; i < len(pv.procColumns); i++ {
		expansion := 10
		align := tview.AlignLeft
		switch ColumnID(i) {
		case
			ProcessStatePid:
			expansion = 1
		case
			ProcessStateIcon:
			expansion = 1
			align = tview.AlignCenter
		case
			ProcessStateRestarts,
			ProcessStateExit:
			align = tview.AlignRight
		}

		table.SetCell(0, i, tview.NewTableCell(pv.procColumns[ColumnID(i)]).
			SetSelectable(false).SetExpansion(expansion).SetAlign(align))
	}
	table.SetSelectionChangedFunc(pv.onTableSelectionChange)
	return table
}

func (pv *pcView) updateTable(ctx context.Context) {
	pv.appView.QueueUpdateDraw(func() { //nolint:contextcheck // tview callback doesn't accept context
		pv.fillTableData()
		pv.selectFirstEnabledProcess()
	})
	ticker := time.NewTicker(pv.refreshRate)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			log.Debug().Msg("Table monitoring canceled")
			return
		case <-ticker.C:
			pv.appView.QueueUpdateDraw(func() { //nolint:contextcheck // tview callback doesn't accept context
				pv.fillTableData()
			})
		}
	}
}

func (pv *pcView) refreshTableState() {
	states, err := pv.project.GetProcessesState()
	if err != nil {
		log.Err(err).Msg("failed to get processes state")
		return
	}
	pv.procStatesMtx.Lock()
	pv.procStates = states
	pv.procStatesMtx.Unlock()
}

func (pv *pcView) updateProcStates(ctx context.Context) {
	pv.refreshTableState()
	ticker := time.NewTicker(pv.refreshRate)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			log.Debug().Msg("Table monitoring canceled")
			return
		case <-ticker.C:
			pv.refreshTableState()
		}
	}
}

func (pv *pcView) setTableSorter(sortBy ColumnID) {
	pv.sortMtx.Lock()
	defer pv.sortMtx.Unlock()
	prevSortColumn := ProcessStateUndefined
	if pv.stateSorter.sortByColumn == sortBy {
		pv.stateSorter.isAsc = !pv.stateSorter.isAsc
	} else {
		prevSortColumn = pv.stateSorter.sortByColumn
		pv.stateSorter.sortByColumn = sortBy
		pv.stateSorter.isAsc = true
	}
	pv.saveTuiState()
	order := "[pink]↓[-:-:-]"
	if !pv.stateSorter.isAsc {
		order = "[pink]↑[-:-:-]"
	}
	pv.procTable.GetCell(0, int(sortBy)).SetText(pv.procColumns[sortBy] + order)
	if prevSortColumn != ProcessStateUndefined {
		pv.procTable.GetCell(0, int(prevSortColumn)).SetText(pv.procColumns[prevSortColumn])
	}
}

func (pv *pcView) setProcRegex(reg *regexp.Regexp) {
	pv.procRegexMtx.Lock()
	defer pv.procRegexMtx.Unlock()
	pv.procRegex = reg
}

func (pv *pcView) matchProcRegex(procName string) bool {
	pv.procRegexMtx.Lock()
	defer pv.procRegexMtx.Unlock()
	if pv.procRegex != nil {
		return pv.procRegex.MatchString(procName)
	}
	// if no search string is present, match everything
	return true
}

func (pv *pcView) resetProcessSearch() {
	pv.setProcRegex(nil)
	go pv.appView.QueueUpdateDraw(func() {
		name := pv.getSelectedProcName()
		pv.fillTableData()
		pv.selectTableProcess(name)
	})
}

func (pv *pcView) searchProcess(search string) error {
	if search == "" {
		pv.setProcRegex(nil)
		return nil
	}
	searchRegexString := search
	searchRegexString = regexp.QuoteMeta(searchRegexString)
	searchRegexString = "(?i)" + searchRegexString
	searchRegex, err := regexp.Compile(searchRegexString)
	if err != nil {
		return err
	}

	pv.setProcRegex(searchRegex)
	go pv.appView.QueueUpdateDraw(func() {
		pv.fillTableData()
		pv.procTable.Select(1, 1)
	})
	return nil
}

func (pv *pcView) getTableSorter() StateSorter {
	pv.sortMtx.Lock()
	defer pv.sortMtx.Unlock()
	return pv.stateSorter
}

func (pv *pcView) getIconForState(state types.ProcessState) (string, tcell.Color) {
	switch state.Status {
	case types.ProcessStateRunning,
		types.ProcessStateLaunching,
		types.ProcessStateLaunched:
		if state.Health == types.ProcessHealthNotReady {
			return "●", pv.styles.ProcTable().FgWarning.Color()
		}
		if state.IsElevated {
			return "▲", pv.styles.ProcTable().FgWarning.Color()
		}
		return "●", pv.styles.ProcTable().FgColor.Color()
	case types.ProcessStatePending,
		types.ProcessStateQueued,
		types.ProcessStateRestarting,
		types.ProcessStateScheduled,
		types.ProcessStateWatching:
		return "●", pv.styles.ProcTable().FgPending.Color()
	case types.ProcessStateCompleted:
		if state.IsExitCodeSuccess() {
			return "●", pv.styles.ProcTable().FgCompleted.Color()
		}
		return "✘", pv.styles.ProcTable().FgError.Color()
	case types.ProcessStateError:
		return "✘", pv.styles.ProcTable().FgError.Color()
	case types.ProcessStateDisabled,
		types.ProcessStateForeground:
		return "◯", pv.styles.ProcTable().FgPending.Color()
	case types.ProcessStateSkipped:
		return "●", pv.styles.ProcTable().FgWarning.Color()
	default:
		return "●", pv.styles.ProcTable().FgColor.Color()
	}
}

func byteCountIEC(b int64) string {
	const mib = 1024 * 1024
	if b < mib {
		return fmt.Sprintf("%.1f MiB", float64(b)/float64(mib))

	}
	const unit = 1024
	div, exp := int64(1024), 0
	for n := b / unit; n >= unit; n /= unit {
		div *= unit
		exp++
	}
	return fmt.Sprintf("%.1f %ciB",
		float64(b)/float64(div), "KMGTPE"[exp])
}

func getStrForMem(mem int64, running bool) string {
	if !running {
		return types.PlaceHolderValue
	}
	if mem < 0 {
		return "unknown"
	}
	if mem == 0 {
		return types.PlaceHolderValue
	}
	return byteCountIEC(mem)
}

func getStrForCPU(cpu float64, running bool) string {
	if !running {
		return types.PlaceHolderValue
	}
	if cpu < 0 {
		return "unknown"
	}
	return fmt.Sprintf("%.1f%%", cpu)
}

func getStrForRestarts(restarts int) string {
	if restarts == 0 {
		return types.PlaceHolderValue
	}
	return strconv.Itoa(restarts)
}

func getStrForExitCode(state types.ProcessState) string {
	// running no exit info yet
	if state.IsRunning && state.ExitCode == 0 {
		return types.PlaceHolderValue
	}
	// disabled foreground or pending state
	if state.Status == types.ProcessStateDisabled ||
		state.Status == types.ProcessStatePending ||
		state.Status == types.ProcessStateQueued ||
		state.Status == types.ProcessStateForeground {
		return types.PlaceHolderValue
	}
	return strconv.Itoa(state.ExitCode)
}

func (pv *pcView) getTableRowValues(state types.ProcessState) tableRowValues {
	icon, color := pv.getIconForState(state)

	// Override icon if process has a monitor notification
	if hasNotif, monType := pv.monitor.getNotification(state.Name); hasNotif {
		switch monType {
		case types.MonitorForActivity:
			icon = "◆"
			color = pv.styles.ProcTable().FgWarning.Color()
		case types.MonitorForSilence:
			icon = "◇"
			color = pv.styles.ProcTable().FgWarning.Color()
		}
	}

	return tableRowValues{
		icon:      icon,
		iconColor: color,
		fgColor:   color,
		bgColor:   pv.styles.BgColor(),
		pid:       strconv.Itoa(state.Pid),
		name:      state.Name,
		ns:        state.Namespace.String(),
		status:    types.DisplayProcessStatus(state),
		age:       state.SystemTime,
		health:    state.Health,
		mem:       getStrForMem(state.Mem, state.IsRunning),
		cpu:       getStrForCPU(state.CPU, state.IsRunning),
		restarts:  getStrForRestarts(state.Restarts),
		exitCode:  getStrForExitCode(state),
	}
}

// getProcessLastActivity returns the best-available last activity time for a process.
// For interactive processes, it checks the terminal view first (more accurate for PTY output).
func (pv *pcView) getProcessLastActivity(name string) time.Time {
	// Try terminal view for interactive processes
	if pv.isInteractive(name) {
		ptyFile := pv.project.GetProcessPty(name)
		if t := pv.termView.GetLastActivityTime(ptyFile); !t.IsZero() {
			return t
		}
	}
	// Fall back to cached process state
	pv.procStatesMtx.Lock()
	states := pv.procStates
	pv.procStatesMtx.Unlock()
	if states != nil {
		for _, s := range states.States {
			if s.Name == name && s.LastActivityTime != nil {
				return *s.LastActivityTime
			}
		}
	}
	return time.Time{}
}

func (pv *pcView) getSelectedProcName() string {
	if pv.procTable == nil {
		return ""
	}
	row, _ := pv.procTable.GetSelection()
	if row > 0 {
		return pv.procTable.GetCell(row, int(ProcessStateName)).Text
	}
	return ""
}

func (pv *pcView) selectTableProcess(name string) {
	if row, ok := pv.getProcRow(name); ok {
		pv.procTable.Select(row, 1)
	}
}

// followSelectedProcess moves the cursor to the row now holding name, after a
// refresh reordered the table, so that actions keep targeting the process the
// user picked. The selected process does not change, so the selection-changed
// callback, which would reset the log view, is not fired.
func (pv *pcView) followSelectedProcess(name string) {
	if name == "" || pv.getSelectedProcName() == name {
		return
	}
	if row, ok := pv.getProcRow(name); ok {
		pv.procTable.SetSelectionChangedFunc(nil)
		pv.procTable.Select(row, 1)
		pv.procTable.SetSelectionChangedFunc(pv.onTableSelectionChange)
	}
}

func (pv *pcView) getProcRow(name string) (int, bool) {
	for i := 1; i < pv.procTable.GetRowCount(); i++ {
		if pv.procTable.GetCell(i, int(ProcessStateName)).Text == name {
			return i, true
		}
	}
	return 0, false
}

func (pv *pcView) selectFirstEnabledProcess() {
	for i := 1; i < pv.procTable.GetRowCount(); i++ {
		status := pv.procTable.GetCell(i, int(ProcessStateStatus)).Text
		if status != types.ProcessStateDisabled && status != types.ProcessStateForeground {
			pv.procTable.Select(i, 1)
			return
		}
	}
}

func (pv *pcView) handleProcessStopped(name string) {
	ctx, cancel := context.WithCancel(context.Background())
	pv.showAutoProgress(ctx, time.Second*1)
	err := pv.project.StopProcess(name)
	cancel()
	if err != nil {
		log.Error().Err(err).Msg("Failed to stop process")
	}
}
