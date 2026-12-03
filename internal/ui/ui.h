// Thin C layer over GTK4 + gtk4-layer-shell. Go owns all drawing logic;
// C only creates one layer-shell surface per monitor and forwards draw
// callbacks to Go (goDraw) and timer ticks (goTick).
#pragma once

#include <cairo.h>

typedef struct {
	int layer;          // 0 background, 1 bottom, 2 top, 3 overlay
	int margin_top;
	int margin_right;
	int interval_ms;
} swaystat_opts;

// Initialises GTK; returns 0 on success. Must precede everything else.
int swaystat_init(void);

// The desktop's UI font (GtkSettings:gtk-font-name), e.g. "Kanit 11".
// The caller frees the result with g_free.
char *swaystat_system_font(void);

// Runs the GTK main loop; returns the exit status.
int swaystat_run(swaystat_opts opts);

// Asks every widget to recompute its size and redraw.
void swaystat_queue_redraw(void);

// Implemented in Go (see ui.go).
extern void goDraw(cairo_t *cr, int monitor, int width, int height);
extern void goMeasure(int monitor, int *width, int *height);
extern void goTick(void);
extern int goMonitorEnabled(char *connector);
