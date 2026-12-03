#include <gtk/gtk.h>
#include <gtk4-layer-shell.h>

#include "ui.h"
#include "_cgo_export.h"

typedef struct {
	GtkWidget *window;
	GtkWidget *area;
	int index;
} surface;

static swaystat_opts g_opts;
static GPtrArray *g_surfaces; // of surface*
static GMainLoop *g_loop;

static const char *CSS =
	"window.swaystat, window.swaystat > * { background: transparent; box-shadow: none; }";

static void draw_cb(GtkDrawingArea *area, cairo_t *cr, int w, int h, gpointer data) {
	(void)area;
	goDraw(cr, GPOINTER_TO_INT(data), w, h);
}

// Clicks fall through to the desktop: empty input region.
static void on_realize(GtkWidget *window, gpointer data) {
	(void)data;
	GdkSurface *s = gtk_native_get_surface(GTK_NATIVE(window));
	cairo_region_t *empty = cairo_region_create();
	gdk_surface_set_input_region(s, empty);
	cairo_region_destroy(empty);
}

static void resize_surface(surface *s) {
	int w = 0, h = 0;
	goMeasure(s->index, &w, &h);
	if (w < 1) w = 1;
	if (h < 1) h = 1;
	gtk_widget_set_size_request(s->area, w, h);
}

static void destroy_surfaces(void) {
	if (!g_surfaces) return;
	for (guint i = 0; i < g_surfaces->len; i++) {
		surface *s = g_ptr_array_index(g_surfaces, i);
		gtk_window_destroy(GTK_WINDOW(s->window));
		g_free(s);
	}
	g_ptr_array_set_size(g_surfaces, 0);
}

static void build_surfaces(void) {
	destroy_surfaces();
	GListModel *monitors = gdk_display_get_monitors(gdk_display_get_default());
	guint n = g_list_model_get_n_items(monitors);
	for (guint i = 0; i < n; i++) {
		GdkMonitor *mon = g_list_model_get_item(monitors, i);
		const char *conn = gdk_monitor_get_connector(mon);
		if (!goMonitorEnabled((char *)(conn ? conn : ""))) {
			g_object_unref(mon);
			continue;
		}

		surface *s = g_new0(surface, 1);
		s->index = (int)i;
		s->window = gtk_window_new();
		gtk_widget_add_css_class(s->window, "swaystat");
		gtk_window_set_decorated(GTK_WINDOW(s->window), FALSE);

		gtk_layer_init_for_window(GTK_WINDOW(s->window));
		gtk_layer_set_namespace(GTK_WINDOW(s->window), "swaystat");
		gtk_layer_set_layer(GTK_WINDOW(s->window), (GtkLayerShellLayer)g_opts.layer);
		gtk_layer_set_monitor(GTK_WINDOW(s->window), mon);
		gtk_layer_set_anchor(GTK_WINDOW(s->window), GTK_LAYER_SHELL_EDGE_TOP, TRUE);
		gtk_layer_set_anchor(GTK_WINDOW(s->window), GTK_LAYER_SHELL_EDGE_RIGHT, TRUE);
		gtk_layer_set_margin(GTK_WINDOW(s->window), GTK_LAYER_SHELL_EDGE_TOP, g_opts.margin_top);
		gtk_layer_set_margin(GTK_WINDOW(s->window), GTK_LAYER_SHELL_EDGE_RIGHT, g_opts.margin_right);
		gtk_layer_set_exclusive_zone(GTK_WINDOW(s->window), -1);
		gtk_layer_set_keyboard_mode(GTK_WINDOW(s->window), GTK_LAYER_SHELL_KEYBOARD_MODE_NONE);

		s->area = gtk_drawing_area_new();
		gtk_drawing_area_set_draw_func(GTK_DRAWING_AREA(s->area), draw_cb, GINT_TO_POINTER(s->index), NULL);
		gtk_window_set_child(GTK_WINDOW(s->window), s->area);
		g_signal_connect(s->window, "realize", G_CALLBACK(on_realize), NULL);

		resize_surface(s);
		gtk_window_present(GTK_WINDOW(s->window));
		g_ptr_array_add(g_surfaces, s);
		g_object_unref(mon);
	}
}

static void on_monitors_changed(GListModel *list, guint pos, guint removed, guint added, gpointer data) {
	(void)list; (void)pos; (void)removed; (void)added; (void)data;
	build_surfaces();
}

void swaystat_queue_redraw(void) {
	if (!g_surfaces) return;
	for (guint i = 0; i < g_surfaces->len; i++) {
		surface *s = g_ptr_array_index(g_surfaces, i);
		resize_surface(s);
		gtk_widget_queue_draw(s->area);
	}
}

static gboolean on_tick(gpointer data) {
	(void)data;
	goTick();
	swaystat_queue_redraw();
	return G_SOURCE_CONTINUE;
}

int swaystat_init(void) {
	// The panel is tiny and redrawn a few times a minute: software rendering
	// avoids a GPU context (and Vulkan warnings on old Intel iGPUs).
	g_setenv("GSK_RENDERER", "cairo", FALSE);
	if (!gtk_init_check()) {
		g_printerr("swaystat: cannot open the display (is this a Wayland session?)\n");
		return 1;
	}
	if (!gtk_layer_is_supported()) {
		g_printerr("swaystat: the compositor does not support wlr-layer-shell\n");
		return 1;
	}
	GtkCssProvider *css = gtk_css_provider_new();
	gtk_css_provider_load_from_string(css, CSS);
	// Above GTK_STYLE_PROVIDER_PRIORITY_USER so a global ~/.config/gtk-4.0/gtk.css
	// cannot paint the window background.
	gtk_style_context_add_provider_for_display(gdk_display_get_default(),
		GTK_STYLE_PROVIDER(css), GTK_STYLE_PROVIDER_PRIORITY_USER + 1);
	return 0;
}

char *swaystat_system_font(void) {
	char *name = NULL;
	g_object_get(gtk_settings_get_default(), "gtk-font-name", &name, NULL);
	return name;
}

int swaystat_run(swaystat_opts opts) {
	g_opts = opts;
	g_surfaces = g_ptr_array_new();
	build_surfaces();
	g_signal_connect(gdk_display_get_monitors(gdk_display_get_default()), "items-changed",
		G_CALLBACK(on_monitors_changed), NULL);

	g_timeout_add(opts.interval_ms, on_tick, NULL);
	g_loop = g_main_loop_new(NULL, FALSE);
	g_main_loop_run(g_loop);
	return 0;
}
