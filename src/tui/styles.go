package tui

import (
	"github.com/f1bonacc1/process-compose/src/config"
	"github.com/gdamore/tcell/v2"
	"github.com/rivo/tview"
)

func (pv *pcView) setStyles(s *config.Styles) {
	pv.styles = s
}

// reversedStyle returns a cell's selected style: its own colors with
// reverse video. Swapping fg/bg (tview's default) is a no-op when both
// are ColorDefault, while reverse still inverts at the terminal.
func reversedStyle(fg, bg tcell.Color) tcell.Style {
	return tcell.StyleDefault.Foreground(fg).Background(bg).Reverse(true)
}

func (pv *pcView) StylesChanged(s *config.Styles) {
	pv.setStyles(s)

	pv.setStatTableStyles(s)
	pv.mainGrid.SetBackgroundColor(s.BgColor())
	pv.mainGrid.SetBordersColor(s.BorderColor())
	pv.setProcTableStyles(s)
	pv.setLogViewStyle(s)
	pv.setTermViewStyle(s)
	pv.setHelpTextStyles(s)
}

func (pv *pcView) setTermViewStyle(s *config.Styles) {
	pv.termView.SetTitleColor(s.Body().SecondaryTextColor.Color())
	pv.termView.SetBorderColor(s.BorderColor())
}

func (pv *pcView) setStatTableStyles(s *config.Styles) {
	pv.statTable.SetBackgroundColor(s.BgColor())
	for r := 0; r < pv.statTable.GetRowCount(); r++ {
		pv.statTable.GetCell(r, 0).SetTextColor(s.Style.StatTable.KeyFgColor.Color())
		pv.statTable.GetCell(r, 1).SetTextColor(s.Style.StatTable.ValueFgColor.Color())
	}
	pv.statTable.GetCell(0, 3).SetTextColor(s.StatTable().LogoColor.Color())
}

func (pv *pcView) setProcTableStyles(s *config.Styles) {
	pv.procTable.SetBackgroundColor(s.BgColor())
	for r := 0; r < pv.procTable.GetRowCount(); r++ {
		for c := 0; c < pv.procTable.GetColumnCount(); c++ {
			if r == 0 {
				pv.procTable.GetCell(r, c).SetTextColor(s.Style.ProcTable.HeaderFgColor.Color())
				continue
			}
			if c == 0 {
				continue
			}
			cell := pv.procTable.GetCell(r, c)
			cell.SetTextColor(s.Style.ProcTable.FgColor.Color())
			cell.SetSelectedStyle(reversedStyle(s.Style.ProcTable.FgColor.Color(), s.BgColor()))
		}
	}
}

func (pv *pcView) setLogViewStyle(s *config.Styles) {
	pv.logsText.SetBorderColor(s.BorderColor())
	pv.logsText.SetTitleColor(s.Body().SecondaryTextColor.Color())
	pv.logsText.SetBackgroundColor(s.BgColor())
	pv.logsText.SetTextColor(s.FgColor())

	pv.logsTextArea.SetBorderColor(s.BorderColor())
	pv.logsTextArea.SetTitleColor(s.Body().SecondaryTextColor.Color())
	pv.logsTextArea.SetBackgroundColor(s.BgColor())
	pv.logsTextArea.SetTextStyle(tcell.StyleDefault.Background(s.BgColor()).Foreground(s.FgColor()))
}

func (pv *pcView) setHelpTextStyles(s *config.Styles) {
	pv.helpFooter.SetBackgroundColor(s.BgColor())
	pv.helpFooter.SetBorderColor(s.BorderColor())
	pv.shortcuts.StylesChanged(s)
	pv.updateHelpTextView()
}

func (pv *pcView) styleForm(f *tview.Form) {
	f.SetBackgroundColor(pv.styles.BgColor())
	f.SetBorderColor(pv.styles.BorderColor())
	f.SetTitleColor(pv.styles.Body().SecondaryTextColor.Color())
	f.SetFieldBackgroundColor(pv.styles.Dialog().FieldBgColor.Color())
	f.SetFieldTextColor(pv.styles.Dialog().FieldFgColor.Color())
	f.SetButtonBackgroundColor(pv.styles.Dialog().ButtonBgColor.Color())
	f.SetButtonTextColor(pv.styles.Dialog().ButtonFgColor.Color())
	f.SetButtonActivatedStyle(tcell.StyleDefault.Background(pv.styles.Dialog().ButtonFocusBgColor.Color()).Foreground(pv.styles.Dialog().ButtonFocusFgColor.Color()))
	f.SetLabelColor(pv.styles.Dialog().LabelFgColor.Color())
}
