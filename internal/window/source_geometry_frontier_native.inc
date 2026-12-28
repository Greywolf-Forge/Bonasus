// SPDX-License-Identifier: MIT

#include "source_geometry_frontier_native.h"

namespace {
void geometry_frontier_text(x5_window &w, x5_window::Value &dictionary,
        const char *key, char *&out, size_t &size) {
    const std::string text = source_frame_string(w, dictionary, key);
    std::unique_ptr<char[]> copy(text.empty() ? nullptr : new char[text.size()]);
    if (!text.empty()) std::copy(text.begin(), text.end(), copy.get());
    size = text.size();
    out = copy.release();
}
void geometry_frontier_snapshot(x5_window &w, x5_window::Value &value, x5_geometry_frontier_v1 &out) {
    source_frame_version(w, value);
    out.armed = private_scene_frame_bool(w, value, "armed");
    out.known = private_scene_frame_bool(w, value, "known");
    out.complete = private_scene_frame_bool(w, value, "complete");
    out.window = private_image_group_field(w, value, "window");
    out.token = private_scene_frame_int(w, value, "token");
    out.consumer_viewport = private_image_group_field(w, value, "consumer_viewport");
    out.camera = private_image_group_field(w, value, "camera");
    geometry_frontier_text(w, value, "error", out.message, out.message_bytes);
    x5_window::Value entries(w);
    private_scene_frame_key(w, value, "instances", entries);
    const size_t count = source_provenance_array_size(w, entries, sizeof(x5_geometry_frontier_instance_v1));
    require(count <= X5_GEOMETRY_FRONTIER_INSTANCES, "geometry frontier exceeds its R6 selector bound");
    if (!out.armed) {
        require(!out.known && !out.complete && count == 0 && out.message_bytes != 0,
                "malformed geometry frontier refusal");
        return;
    }
    out.recording_serial = private_scene_frame_int(w, value, "recording_serial");
    out.command_frame = private_scene_frame_int(w, value, "command_frame");
    out.consumer_render_target = private_image_group_field(w, value, "consumer_render_target");
    out.scenario = private_image_group_field(w, value, "scenario");
    out.raster_frame = source_provenance_bits(w, value, "raster_frame");
    out.render_pass = source_provenance_bits(w, value, "render_pass");
    out.visible_layers = source_provenance_u32(w, value, "visible_layers");
    out.cull_complete = private_scene_frame_bool(w, value, "cull_complete");
    out.renderer_complete = private_scene_frame_bool(w, value, "renderer_complete");
    out.camera_closed = private_scene_frame_bool(w, value, "camera_closed");
    out.viewport_closed = private_scene_frame_bool(w, value, "viewport_closed");
    out.physical_recording_only = private_scene_frame_bool(w, value, "physical_recording_only");
    require(count != 0, "armed geometry frontier lost its selectors");
    out.instances = new x5_geometry_frontier_instance_v1[count]{};
    out.instance_count = count;
    for (size_t i = 0; i < count; ++i) {
        x5_window::Value row(w), draws(w);
        source_provenance_row(w, entries, i, row);
        auto &entry = out.instances[i];
        entry.instance = private_image_group_field(w, row, "instance");
        entry.object_id = source_provenance_bits(w, row, "object_id");
        entry.cull_seen = private_scene_frame_bool(w, row, "cull_seen");
        entry.cull_admitted = private_scene_frame_bool(w, row, "cull_admitted");
        const std::string status = source_frame_string(w, row, "status");
        require(status == "unknown" || status == "culled" || status == "submitted",
                "unknown geometry frontier status");
        entry.status = status == "culled" ? 1 : (status == "submitted" ? 2 : 0);
        geometry_frontier_text(w, row, "reason", entry.reason, entry.reason_bytes);
        private_scene_frame_key(w, row, "draws", draws);
        entry.draw_count = source_provenance_array_size(w, draws, sizeof(x5_geometry_frontier_draw_v1));
        require(entry.draw_count <= X5_GEOMETRY_FRONTIER_DRAWS, "geometry frontier exceeds its R6 draw bound");
        for (size_t j = 0; j < entry.draw_count; ++j) {
            x5_window::Value draw(w);
            source_provenance_row(w, draws, j, draw);
            auto &d = entry.draws[j];
            d.command_index = private_scene_frame_int(w, draw, "command_index");
            d.draw_index = source_provenance_index(w, draw, "draw_index");
            d.surface_index = private_scene_frame_int(w, draw, "surface_index");
            d.color_pass = source_provenance_literal(w, draw, "pass", "color");
            d.color_pass_flags = source_provenance_u32(w, draw, "color_pass_flags");
            d.framebuffer = private_image_group_field(w, draw, "framebuffer");
            d.pipeline = private_image_group_field(w, draw, "pipeline");
            d.pipeline_driver = source_provenance_bits(w, draw, "pipeline_driver");
            d.shader = private_image_group_field(w, draw, "shader");
            d.uniform_set = private_image_group_field(w, draw, "uniform_set");
            d.uniform_set_driver = source_provenance_bits(w, draw, "uniform_set_driver");
            d.indirect = private_scene_frame_bool(w, draw, "indirect");
            d.instance_count = source_provenance_u32(w, draw, "instance_count");
            d.repeat = source_provenance_u32(w, draw, "repeat");
        }
    }
}
void geometry_frontier_method(x5_window &w, void *server, const char *method) {
    x5_window::Value name(w), found(w);
    mesh_string(w, name, method);
    const GDExtensionConstVariantPtr args[]{name.data};
    w.run(server, "has_method", args, 1, found);
    require(source_display_boolean(w, found), "provider lacks the R6 geometry frontier method");
}
}

extern "C" void x5_source_geometry_frontier_dispose(x5_geometry_frontier_v1 *out) {
    if (!out) return;
    for (size_t i = 0; i < out->instance_count; ++i) delete[] out->instances[i].reason;
    delete[] out->instances;
    delete[] out->message;
    *out = {};
}
extern "C" int x5_source_geometry_frontier_arm_v1(x5_window *w, int64_t token, uint64_t viewport,
        void *camera, const uint64_t *objects, size_t count,
        x5_geometry_frontier_v1 *out, x5_win_error *error) {
    if (out) *out = {};
    return attempt(error, [&] {
        require(w && out && token > 0 && viewport && camera && objects &&
                count > 0 && count <= X5_GEOMETRY_FRONTIER_INSTANCES,
                "missing geometry frontier arm operands");
        void *server = w->service("RenderingServer");
        geometry_frontier_method(*w, server, "source_render_window_arm_geometry_frontier");
        geometry_frontier_method(*w, server, "source_render_window_get_geometry_frontier");
        x5_window::Value window(*w), tok(*w), port(*w), camera_rid(*w), list(*w), result(*w), owner(*w), root(*w);
        private_image_window(*w, window);
        mesh_int(*w, tok, token);
        private_scene_rid(*w, port, viewport);
        w->run(camera, "get_window", nullptr, 0, owner);
        require(as_object(*w, owner) == presentation_root(*w, root), "geometry camera belongs to another Window");
        w->run(camera, "get_camera_rid", nullptr, 0, camera_rid);
        require(private_scene_rid_id(*w, camera_rid) != 0, "geometry camera has no actual RID");
        packed(*w, GDEXTENSION_VARIANT_TYPE_ARRAY, static_cast<int>(count), list);
        auto resolve = w->symbol<GDExtensionInterfaceObjectGetInstanceFromId>("object_get_instance_from_id");
        std::vector<uint64_t> seen;
        for (size_t i = 0; i < count; ++i) {
            require(objects[i] && std::find(seen.begin(), seen.end(), objects[i]) == seen.end(),
                    "geometry selectors repeat an ObjectID");
            void *instance = resolve(objects[i]);
            require(instance, "geometry selector retired before arming");
            x5_window::Value row(*w), rid(*w), identity(*w), node_window(*w), node_root(*w);
            packed(*w, GDEXTENSION_VARIANT_TYPE_DICTIONARY, 0, row);
            w->run(instance, "get_instance_id", nullptr, 0, identity);
            require(w->type(identity.data) == GDEXTENSION_VARIANT_TYPE_INT &&
                    uint64_t(int_result(*w, identity)) == objects[i], "geometry selector ObjectID changed");
            w->run(instance, "get_window", nullptr, 0, node_window);
            require(as_object(*w, node_window) == presentation_root(*w, node_root), "geometry selector belongs to another Window");
            w->run(instance, "get_instance", nullptr, 0, rid);
            require(private_scene_rid_id(*w, rid) != 0, "geometry selector has no actual instance RID");
            source_draw_key(*w, row, "instance", rid);
            source_draw_key(*w, row, "object_id", identity);
            mesh_slot(*w, list, static_cast<int>(i), row);
            seen.push_back(objects[i]);
        }
        const GDExtensionConstVariantPtr args[]{window.data, tok.data, port.data, camera_rid.data, list.data};
        out->called = 1;
        w->run(server, "source_render_window_arm_geometry_frontier", args, 5, result);
        geometry_frontier_snapshot(*w, result, *out);
    });
}
extern "C" int x5_source_geometry_frontier_query_v1(x5_window *w, int64_t token, uint64_t viewport,
        uint64_t camera, x5_geometry_frontier_v1 *out, x5_win_error *error) {
    if (out) *out = {};
    return attempt(error, [&] {
        require(w && out && token > 0 && viewport && camera, "missing geometry frontier query operands");
        x5_window::Value window(*w), tok(*w), port(*w), cam(*w), result(*w);
        private_image_window(*w, window);
        mesh_int(*w, tok, token);
        private_scene_rid(*w, port, viewport);
        private_scene_rid(*w, cam, camera);
        const GDExtensionConstVariantPtr args[]{window.data, tok.data, port.data, cam.data};
        out->called = 1;
        w->run(w->service("RenderingServer"), "source_render_window_get_geometry_frontier", args, 4, result);
        geometry_frontier_snapshot(*w, result, *out);
    });
}
