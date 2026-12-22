package ui

import (
	"gioui.org/layout"
	"gioui.org/op"
	"github.com/beefysalad/kaze-terminal/internal/tabs"
	"image"
)

const sideDocH = 34

type sideDoc struct {
	ID           docID
	Name, Folder string
}
type sideDocHit struct {
	id          docID
	rect, close image.Rectangle
}

func (win *window) sideDocs(id tabs.TabID) []sideDoc {
	var out []sideDoc
	for _, d := range win.docs.list {
		if d.session == id {
			out = append(out, sideDoc{d.id, d.name, d.folder})
		}
	}
	return out
}
func (c *chrome) docLines(gtx layout.Context, h *sideHits, r sideRow, st sideState, x0, x1, y int, closeCall op.CallOp, closeSize image.Point) {
	th := c.sideTheme()
	for _, d := range r.Docs {
		band := image.Rect(x0, y, x1, y+gtx.Dp(sideDocH))
		y = band.Max.Y
		if !band.Overlaps(h.list) {
			continue
		}
		fg, ic := th.Folder, th.Muted
		if st.doc == d.ID {
			fg, ic = th.ActiveFG, th.Accent
		}
		c.rowFill(gtx, band, st.doc == d.ID, st.hoverDoc == d.ID)
		c.icon(gtx, "doc", image.Rect(x0+gtx.Dp(8), band.Min.Y+gtx.Dp(5), x0+gtx.Dp(20), band.Min.Y+gtx.Dp(17)), ic)
		tx := x0 + gtx.Dp(28)
		cl := image.Rectangle{Min: image.Pt(x1-gtx.Dp(8)-closeSize.X, band.Min.Y+gtx.Dp(3))}
		cl.Max = cl.Min.Add(closeSize)
		call, _ := c.fitSide(gtx, d.Name, 12.5, max(0, cl.Min.X-tx-gtx.Dp(4)), fg)
		place(gtx.Ops, call, image.Pt(tx, band.Min.Y+gtx.Dp(2)))
		call, _ = c.fitSide(gtx, shortFolder(d.Folder), 10.5, max(0, x1-gtx.Dp(8)-tx), th.Muted)
		place(gtx.Ops, call, image.Pt(tx, band.Min.Y+gtx.Dp(18)))
		if st.hoverDoc == d.ID {
			place(gtx.Ops, closeCall, cl.Min)
		}
		h.docs = append(h.docs, sideDocHit{d.ID, band.Intersect(h.list), cl.Intersect(h.list)})
	}
}
