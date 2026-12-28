namespace {
struct DrawCounter { uint64_t *value; x5_window *before = nullptr; };
void frame_draw_call(void *opaque, const GDExtensionConstVariantPtr *, GDExtensionInt count,
                     GDExtensionVariantPtr, GDExtensionCallError *error) noexcept {
    error->error = GDEXTENSION_CALL_ERROR_INVALID_ARGUMENT;
    if (count != 0) return;
    auto &counter = *static_cast<DrawCounter *>(opaque);
    ++*counter.value;
    if (counter.before && counter.before->before_draw_listener) {
        auto &w = *counter.before;
        x5_go_window_before_draw(w.before_draw_listener, w.draws_begun, w.draws_completed);
    }
    error->error = GDEXTENSION_CALL_OK;
}
}
extern "C" int x5_window_draw_progress_v1(x5_window *w, uint64_t *begun,
                                          uint64_t *completed, x5_win_error *error) {
    return attempt(error, [&] {
        if (!w->observing_draws) {
            auto server = w->service("RenderingServer");
            connect_signal(*w, server, "frame_pre_draw", DrawCounter{&w->draws_begun, w}, frame_draw_call);
            connect_signal(*w, server, "frame_post_draw", DrawCounter{&w->draws_completed}, frame_draw_call);
            w->observing_draws = true;
        }
        *begun = w->draws_begun;
        *completed = w->draws_completed;
    });
}

extern "C" int x5_window_before_draw_v1(x5_window *w, uintptr_t listener, x5_win_error *error) {


    return attempt(error, [&] { w->before_draw_listener = listener; });
}



extern "C" int x5_window_on_render_thread_v1(x5_window *w, int *on_render_thread,
                                             x5_win_error *error) {
    return attempt(error, [&] {
        require(on_render_thread != nullptr, "missing renderer thread observation");
        x5_window::Value out(*w);
        w->run(w->service("RenderingServer"), "is_on_render_thread", nullptr, 0, out);
        require(w->type(out.data) == GDEXTENSION_VARIANT_TYPE_BOOL,
                "renderer thread observation is not boolean");
        *on_render_thread = w->boolean(out.data) ? 1 : 0;
    });
}
