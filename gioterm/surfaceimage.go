//go:build (cgo && unix) || js

package gioterm

import (
	"image"

	"github.com/0magnet/gio/gpu/glimage"
	"github.com/0magnet/gio/op"
	"github.com/0magnet/gio/op/clip"
	"github.com/0magnet/gio/op/paint"

	"github.com/0magnet/progterm/glterm"
)

// surfaceImagePaint paints a program's image over its surface
// (TabSurface.ImageSet), within area, the terminal's part of the window,
// which starts at top. A glimage.Drawer is drawn on the GPU; other kinds
// are left out.
func surfaceImagePaint(ops *op.Ops, r image.Rectangle, img any, area image.Point, top int) {
	d, ok := img.(glimage.Drawer)
	r = r.Intersect(image.Rectangle{Max: area})
	if !ok || r.Empty() {
		return
	}
	off := op.Offset(r.Min.Add(image.Pt(0, top))).Push(ops)
	cl := clip.Rect(image.Rectangle{Max: r.Size()}).Push(ops)
	glimage.ImageOp(r.Size(), d).Add(ops)
	paint.PaintOp{}.Add(ops)
	cl.Pop()
	off.Pop()
}

// surfaceDrawnFrame is a terminal's surface frame as drawn into the canvas.
type surfaceDrawnFrame struct {
	term  *glterm.Terminal
	frame uint64
}
