package tui

import (
	"testing"

	"github.com/gdamore/tcell/v2"
	"github.com/rivo/tview"
)

// The selected row must use reverse video with the cell's own colors:
// swapping fg/bg is a no-op when both are ColorDefault, and a table-wide
// reverse style would drop state colors (e.g. red for a failed process).
func TestSelectedRowReverseVideo(t *testing.T) {
	tests := []struct {
		name   string
		fg, bg tcell.Color
	}{
		{"default colors", tcell.ColorDefault, tcell.ColorDefault},
		{"error color on explicit bg", tcell.ColorRed, tcell.ColorBlack},
		{"error color on default bg", tcell.ColorRed, tcell.ColorDefault},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			fg, bg, attr := drawSelectedRow(t, tt.fg, tt.bg).Decompose()
			if fg != tt.fg || bg != tt.bg {
				t.Errorf("selected style fg/bg = %v/%v, want %v/%v", fg, bg, tt.fg, tt.bg)
			}
			if attr&tcell.AttrReverse == 0 {
				t.Errorf("selected style attr = %v, want reverse video set", attr)
			}
		})
	}
}

func drawSelectedRow(t *testing.T, fg, bg tcell.Color) tcell.Style {
	t.Helper()
	screen := tcell.NewSimulationScreen("UTF-8")
	if err := screen.Init(); err != nil {
		t.Fatal(err)
	}
	defer screen.Fini()
	screen.SetSize(100, 10)

	table := tview.NewTable().SetSelectable(true, false)
	table.SetCell(0, 0, tview.NewTableCell("hdr").SetSelectable(false))
	setRowValues(table, 1, tableRowValues{
		icon: "✘", iconColor: fg, fgColor: fg, bgColor: bg,
		pid: "1038639", name: "alpha",
	})
	table.Select(1, int(ProcessStateName))
	table.SetRect(0, 0, 100, 10)
	table.Draw(screen)

	for x := 0; x < 100; x++ {
		if str, style, _ := screen.Get(x, 1); str == "a" {
			return style
		}
	}
	t.Fatal("selected row text not drawn")
	return tcell.StyleDefault
}
