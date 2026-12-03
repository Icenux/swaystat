// Package ui bridges Go drawing code to a GTK4 + gtk4-layer-shell surface
// (one per monitor). All layout and painting happens in Go via Canvas;
// the C side (ui.c) only owns windows, monitors and the main loop.
package ui

/*
#cgo pkg-config: gtk4-layer-shell-0 gtk4 pangocairo
#include <stdlib.h>
#include <pango/pangocairo.h>
#include "ui.h"
*/
import "C"

import (
	"errors"
	"math"
	"unsafe"
)

// Layer is the wlr-layer-shell layer the widget lives on.
type Layer int

const (
	LayerBackground Layer = iota
	LayerBottom
	LayerTop
	LayerOverlay
)

// Options configure the surfaces.
type Options struct {
	Layer       Layer
	MarginTop   int
	MarginRight int
	IntervalMS  int
	// Outputs limits the panel to these connectors; empty = all monitors.
	Outputs []string
}

// Handler supplies the content. All methods run on the GTK main thread.
type Handler interface {
	// Size returns the surface size wanted for the given monitor.
	Size(monitor int) (w, h int)
	// Draw paints the surface.
	Draw(c *Canvas, monitor, w, h int)
	// Tick is called every Options.IntervalMS before redrawing.
	Tick()
}

var (
	handler Handler
	outputs []string
)

// Init opens the display. It must be called before NewFont or Run.
func Init() bool { return C.swaystat_init() == 0 }

// SystemFont is the desktop's UI font, e.g. "Kanit 11" ("" if unset).
func SystemFont() string {
	cs := C.swaystat_system_font()
	if cs == nil {
		return ""
	}
	defer C.g_free(C.gpointer(cs))
	return C.GoString(cs)
}

// Run blocks in the GTK main loop.
func Run(opts Options, h Handler) int {
	handler = h
	outputs = opts.Outputs
	return int(C.swaystat_run(C.swaystat_opts{
		layer:        C.int(opts.Layer),
		margin_top:   C.int(opts.MarginTop),
		margin_right: C.int(opts.MarginRight),
		interval_ms:  C.int(opts.IntervalMS),
	}))
}

//export goDraw
func goDraw(cr *C.cairo_t, monitor, w, h C.int) {
	handler.Draw(&Canvas{cr: cr}, int(monitor), int(w), int(h))
}

//export goMeasure
func goMeasure(monitor C.int, w, h *C.int) {
	ww, hh := handler.Size(int(monitor))
	*w, *h = C.int(ww), C.int(hh)
}

//export goTick
func goTick() { handler.Tick() }

//export goMonitorEnabled
func goMonitorEnabled(connector *C.char) C.int {
	if len(outputs) == 0 {
		return 1
	}
	name := C.GoString(connector)
	for _, o := range outputs {
		if o == name {
			return 1
		}
	}
	return 0
}

// Color is straight (non-premultiplied) RGBA, 0..1.
type Color struct{ R, G, B, A float64 }

// Hex parses "#rrggbb" or "#rrggbbaa".
func Hex(s string) Color {
	var v [4]uint8
	v[3] = 255
	n := (len(s) - 1) / 2
	for i := 0; i < n && i < 4; i++ {
		v[i] = hexByte(s[1+2*i], s[2+2*i])
	}
	return Color{float64(v[0]) / 255, float64(v[1]) / 255, float64(v[2]) / 255, float64(v[3]) / 255}
}

func hexByte(a, b byte) uint8 { return hexNib(a)<<4 | hexNib(b) }

func hexNib(c byte) uint8 {
	switch {
	case c >= '0' && c <= '9':
		return c - '0'
	case c >= 'a' && c <= 'f':
		return c - 'a' + 10
	case c >= 'A' && c <= 'F':
		return c - 'A' + 10
	}
	return 0
}

// Canvas wraps a cairo context for one draw call.
type Canvas struct{ cr *C.cairo_t }

func (c *Canvas) setColor(col Color) {
	C.cairo_set_source_rgba(c.cr, C.double(col.R), C.double(col.G), C.double(col.B), C.double(col.A))
}

// RoundedRect fills a rectangle with radius r.
func (c *Canvas) RoundedRect(x, y, w, h, r float64, col Color) {
	r = math.Min(r, math.Min(w, h)/2)
	cr := c.cr
	C.cairo_new_sub_path(cr)
	C.cairo_arc(cr, C.double(x+w-r), C.double(y+r), C.double(r), C.double(-math.Pi/2), 0)
	C.cairo_arc(cr, C.double(x+w-r), C.double(y+h-r), C.double(r), 0, C.double(math.Pi/2))
	C.cairo_arc(cr, C.double(x+r), C.double(y+h-r), C.double(r), C.double(math.Pi/2), C.double(math.Pi))
	C.cairo_arc(cr, C.double(x+r), C.double(y+r), C.double(r), C.double(math.Pi), C.double(3*math.Pi/2))
	C.cairo_close_path(cr)
	c.setColor(col)
	C.cairo_fill(cr)
}

// Rect fills an axis-aligned rectangle.
func (c *Canvas) Rect(x, y, w, h float64, col Color) {
	C.cairo_rectangle(c.cr, C.double(x), C.double(y), C.double(w), C.double(h))
	c.setColor(col)
	C.cairo_fill(c.cr)
}

// Text draws a single line with its baseline at y.
func (c *Canvas) Text(f *Font, x, baseline float64, s string, col Color) {
	layout := C.pango_cairo_create_layout(c.cr)
	defer C.g_object_unref(C.gpointer(layout))
	C.pango_layout_set_font_description(layout, f.desc)
	cs := C.CString(s)
	defer C.free(unsafe.Pointer(cs))
	C.pango_layout_set_text(layout, cs, -1)
	top := baseline - float64(C.pango_layout_get_baseline(layout))/C.PANGO_SCALE
	C.cairo_move_to(c.cr, C.double(x), C.double(top))
	c.setColor(col)
	C.pango_cairo_show_layout(c.cr, layout)
}

// Font is a Pango font description plus a measuring context.
type Font struct {
	desc *C.PangoFontDescription
	ctx  *C.PangoContext
}

// NewFont parses a Pango font string such as "Kanit 10".
func NewFont(spec string) *Font {
	cs := C.CString(spec)
	defer C.free(unsafe.Pointer(cs))
	return &Font{
		desc: C.pango_font_description_from_string(cs),
		ctx:  C.pango_font_map_create_context(C.pango_cairo_font_map_get_default()),
	}
}

// Size is the font size in pixels (points are converted at 96 dpi).
func (f *Font) Size() float64 {
	s := float64(C.pango_font_description_get_size(f.desc)) / C.PANGO_SCALE
	if C.pango_font_description_get_size_is_absolute(f.desc) == 0 {
		s = s * 96 / 72
	}
	return s
}

// Measure returns the logical width and height of s in pixels.
func (f *Font) Measure(s string) (w, h float64) {
	layout := C.pango_layout_new(f.ctx)
	defer C.g_object_unref(C.gpointer(layout))
	C.pango_layout_set_font_description(layout, f.desc)
	cs := C.CString(s)
	defer C.free(unsafe.Pointer(cs))
	C.pango_layout_set_text(layout, cs, -1)
	var pw, ph C.int
	C.pango_layout_get_pixel_size(layout, &pw, &ph)
	return float64(pw), float64(ph)
}

// RenderPNG paints h into a transparent PNG of the handler's size, scaled
// by scale (2 for HiDPI). It needs no display.
func RenderPNG(h Handler, scale float64, path string) error {
	w, hh := h.Size(0)
	surf := C.cairo_image_surface_create(C.CAIRO_FORMAT_ARGB32, C.int(float64(w)*scale), C.int(float64(hh)*scale))
	defer C.cairo_surface_destroy(surf)
	cr := C.cairo_create(surf)
	C.cairo_scale(cr, C.double(scale), C.double(scale))
	h.Draw(&Canvas{cr: cr}, 0, w, hh)
	C.cairo_destroy(cr)
	cs := C.CString(path)
	defer C.free(unsafe.Pointer(cs))
	if C.cairo_surface_write_to_png(surf, cs) != C.CAIRO_STATUS_SUCCESS {
		return errors.New("cannot write " + path)
	}
	return nil
}
