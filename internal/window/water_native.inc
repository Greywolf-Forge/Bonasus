// SPDX-License-Identifier: MIT




extern "C" x5_unit_mesh *x5_water_region_mesh_v1(x5_unit_program *program, void *instance, x5_unit_mesh *peer,
        const float *xyz, const float *uv, const float *mouth, size_t n,
        const int32_t *indices, size_t count, x5_win_error *error) {
    std::unique_ptr<x5_unit_mesh> result;
    if (!attempt(error, [&] {
        require(instance && peer && program && program->shader && x5_unit_program_same(program, peer) &&
                peer->program_kind == X5_SPATIAL_PROGRAM_NONE && !peer->data->immutable && peer->materials.empty() &&
                peer->shaderCode == program->code, "incompatible canonical Water material");
        require(n && n <= INT32_MAX && count && count <= INT32_MAX, "invalid Water geometry size");
        auto &w = program->w;
        const int profile = source_display_instance_profile(w, instance, nullptr);
        require(peer->source_display_profile == profile, "Water regions use different output profiles");
        source_display_material_shader(w, as_object(w, peer->material), *program->shader);
        result = std::make_unique<x5_unit_mesh>(w, n);
        upload_mesh(*result->data, xyz, uv, mouth, nullptr, nullptr, nullptr, nullptr, n, indices, count);
        result->shaderCode = program->code;
        result->shader = program->shader;
        result->source_display_profile = profile;
        result->source_display_domain = peer->source_display_domain;
        copy_material(result->material, peer->material);
        result->shared_water = peer->shared_water = true;
        attach_mesh_material(*result, instance);
        mesh_bounds(*result->data, xyz, n);
    })) return nullptr;
    return result.release();
}

struct x5_water_target {
    x5_window *owner;
    std::unique_ptr<x5_texture> image;
    uint64_t window = 0, group = 0;
    explicit x5_water_target(x5_window &w) : owner(&w) {}
};
namespace {
void water_window_rid(x5_window &w, x5_window::Value &out) {
    x5_window::Value loop(w), scene(w), viewport(w);
    w.run(w.service("Engine"), "get_main_loop", nullptr, 0, loop);
    w.run(as_object(w, loop), "get_current_scene", nullptr, 0, scene);
    w.run(as_object(w, scene), "get_viewport", nullptr, 0, viewport);
    private_scene_viewport_rid(w, as_object(w, viewport), out);
}
bool water_method(x5_window &w, const char *method) {
    x5_window::Value name(w), result(w);
    mesh_string(w, name, method);
    const GDExtensionConstVariantPtr args[]{name.data};
    w.run(w.service("RenderingServer"), "has_method", args, 1, result);
    require(w.type(result.data) == GDEXTENSION_VARIANT_TYPE_BOOL, "Water method observation is not BOOL");
    return w.boolean(result.data);
}
uint64_t water_state_rid(x5_window &w, x5_window::Value &state, const char *key) {
    x5_window::Value value(w);
    private_scene_frame_key(w, state, key, value);
    return private_scene_rid_id(w, value);
}
void water_group_state(x5_window &w, x5_water_target &target,
                       x5_water_target_state_v1 &out) {
    require(target.owner == &w && target.image && target.group, "Water target has an unfinished allocation");
    x5_window::Value window(w), group(w), image(w), state(w);
    water_window_rid(w, window);
    require(private_scene_rid_id(w, window) == target.window, "Water target lost its actual Window");
    private_scene_rid(w, group, target.group);
    const GDExtensionConstVariantPtr args[]{group.data};
    w.run(w.service("RenderingServer"), "source_display_group_get_state", args, 1, state);
    require(w.type(state.data) == GDEXTENSION_VARIANT_TYPE_DICTIONARY, "Water target state is not Dictionary");
    w.run(as_object(w, target.image->object), "get_rid", nullptr, 0, image);
    out.window = water_state_rid(w, state, "window_viewport");
    out.image = water_state_rid(w, state, "image");
    out.group = target.group;
    out.camera = water_state_rid(w, state, "camera");
    const auto width = private_scene_frame_int(w, state, "width");
    const auto height = private_scene_frame_int(w, state, "height");
    require(width > 0 && height > 0 && width <= UINT32_MAX && height <= UINT32_MAX,
            "Water target has invalid physical dimensions");
    out.width = static_cast<uint32_t>(width);
    out.height = static_cast<uint32_t>(height);
    out.ready = private_scene_frame_bool(w, state, "ready");
    out.selected = private_scene_frame_bool(w, state, "selected");
    require(out.window == target.window && out.image &&
            out.image == private_scene_rid_id(w, image) && out.camera,
            "Water group differs from its independently owned image or Window");
}
}

extern "C" int x5_water_capabilities(x5_window *w, x5_water_capabilities_v1 *out, x5_win_error *failure) {
    if (out) *out = {};
    return attempt(failure, [&] {
        require(w && w->instance && out, "Water probe has no live Window or result");
        const auto identity = renderer_identity(*w);
        require(identity.backend == w->rendering_backend, "Water probe changed renderer owner");
        x5_window::Value thread(*w);
        w->run(w->service("RenderingServer"), "is_on_render_thread", nullptr, 0, thread);
        require(w->type(thread.data) == GDEXTENSION_VARIANT_TYPE_BOOL && w->boolean(thread.data),
                "Water probe requires the actual renderer owner thread");
        if (identity.backend == X5_RENDERER_COMPATIBILITY) {

            GLint limit = 0;
            glGetIntegerv(GL_MAX_TEXTURE_SIZE, &limit);
            require(limit > 0, "Water probe has no physical GL texture limit");
            out->max_texture_size = static_cast<uint32_t>(limit);
            return;
        }
        require(identity.backend == X5_RENDERER_FORWARD_PLUS, "Water probe has an unsupported actual backend");
        x5_window::Value device(*w);
        w->run(w->service("RenderingServer"), "get_rendering_device", nullptr, 0, device);
        auto *actual = as_object(*w, device);
        const auto instance = reinterpret_cast<VkInstance>(static_cast<uintptr_t>(
                source_driver_resource(*w, actual, "DRIVER_RESOURCE_TOPMOST_OBJECT")));
        const auto physical = reinterpret_cast<VkPhysicalDevice>(static_cast<uintptr_t>(
                source_driver_resource(*w, actual, "DRIVER_RESOURCE_PHYSICAL_DEVICE")));
        auto close_loader = [](void *p) noexcept { close_library(p); };
        std::unique_ptr<void, decltype(close_loader)> loader(
                open_vulkan(), close_loader);
        require(loader != nullptr, "Water physical-device loader is unavailable");
        const auto get = reinterpret_cast<PFN_vkGetInstanceProcAddr>(library_symbol(loader.get(), "vkGetInstanceProcAddr"));
        require(get, "Water device procedure lookup is unavailable");
        const auto properties = reinterpret_cast<PFN_vkGetPhysicalDeviceProperties>(
                get(instance, "vkGetPhysicalDeviceProperties"));
        const auto format = reinterpret_cast<PFN_vkGetPhysicalDeviceFormatProperties>(
                get(instance, "vkGetPhysicalDeviceFormatProperties"));
        const auto image_format = reinterpret_cast<PFN_vkGetPhysicalDeviceImageFormatProperties>(
                get(instance, "vkGetPhysicalDeviceImageFormatProperties"));
        require(properties && format && image_format, "Water physical format queries are unavailable");
        VkPhysicalDeviceProperties limits{};
        properties(physical, &limits);
        out->max_texture_size = std::min(limits.limits.maxImageDimension2D,
                std::min(limits.limits.maxFramebufferWidth, limits.limits.maxFramebufferHeight));
        require(out->max_texture_size, "Water physical device has no image/framebuffer extent");
        VkFormatProperties srgb{}, unorm{};
        format(physical, VK_FORMAT_R8G8B8A8_SRGB, &srgb);
        format(physical, VK_FORMAT_R8G8B8A8_UNORM, &unorm);
        constexpr VkFormatFeatureFlags sampled = VK_FORMAT_FEATURE_SAMPLED_IMAGE_BIT |
                VK_FORMAT_FEATURE_SAMPLED_IMAGE_FILTER_LINEAR_BIT;
        constexpr VkFormatFeatureFlags rendered = VK_FORMAT_FEATURE_COLOR_ATTACHMENT_BIT |
                VK_FORMAT_FEATURE_COLOR_ATTACHMENT_BLEND_BIT | sampled;
        out->srgb_sampler_read = (srgb.optimalTilingFeatures & sampled) == sampled;
        bool cubes = limits.limits.maxImageDimensionCube > 0;
        for (const auto kind : {VK_FORMAT_BC1_RGBA_UNORM_BLOCK, VK_FORMAT_BC2_UNORM_BLOCK,
                               VK_FORMAT_BC3_UNORM_BLOCK}) {
            VkImageFormatProperties support{};
            const auto result = image_format(physical, kind, VK_IMAGE_TYPE_2D, VK_IMAGE_TILING_OPTIMAL,
                    VK_IMAGE_USAGE_SAMPLED_BIT, VK_IMAGE_CREATE_CUBE_COMPATIBLE_BIT, &support);
            cubes = cubes && result == VK_SUCCESS && support.maxArrayLayers >= 6;
        }
        out->cubemap = cubes;


        if ((unorm.optimalTilingFeatures & rendered) == rendered &&
                water_method(*w, "texture_2d_get_source_display_format")) {
            x5_window::Value native_format(*w);
            w->run(w->service("RenderingServer"), "texture_2d_get_source_display_format", nullptr, 0, native_format);
            out->explicit_gamma_output = int_result(*w, native_format) == 5;
        }



        if (!out->explicit_gamma_output || !out->srgb_sampler_read) return;
        for (const char *method : {
                "source_display_group_get_normal_provenance", "source_material_get_normal_binding",
                "source_render_window_set_normal_callback", "source_render_window_cleanup_normal_frame",
                "source_display_group_begin_normal_scoped", "source_display_group_draw_normal_scoped",
                "source_display_group_end_scoped", "source_display_group_create", "source_display_group_free",
                "source_display_group_get_state", "source_display_group_bind_instance", "source_display_group_has_instance"}) {
            if (!water_method(*w, method)) return;
        }
        uint32_t extent = out->max_texture_size;
        for (const auto kind : {VK_FORMAT_R8G8B8A8_UNORM, VK_FORMAT_R16G16B16A16_SFLOAT}) {
            const bool public_image = kind == VK_FORMAT_R8G8B8A8_UNORM;
            VkFormatProperties features{};
            format(physical, kind, &features);
            if ((features.optimalTilingFeatures & rendered) != rendered) return;
            VkImageFormatProperties support{};
            const VkImageUsageFlags use = VK_IMAGE_USAGE_SAMPLED_BIT | VK_IMAGE_USAGE_COLOR_ATTACHMENT_BIT |
                    VK_IMAGE_USAGE_TRANSFER_SRC_BIT | (public_image ? VK_IMAGE_USAGE_TRANSFER_DST_BIT : 0);
            const VkImageCreateFlags flags = public_image ? VK_IMAGE_CREATE_MUTABLE_FORMAT_BIT : 0;
            const auto result = image_format(physical, kind, VK_IMAGE_TYPE_2D, VK_IMAGE_TILING_OPTIMAL, use, flags, &support);
            if (result == VK_ERROR_FORMAT_NOT_SUPPORTED) return;
            require(result == VK_SUCCESS, "Water target format query failed");
            if (!(support.sampleCounts & VK_SAMPLE_COUNT_1_BIT) || !support.maxMipLevels || !support.maxArrayLayers) return;
            extent = std::min(extent, std::min(support.maxExtent.width, support.maxExtent.height));
        }
        out->max_texture_size = extent;
        out->scene_color_pair = extent > 0;


        out->clip_planes = limits.limits.maxVertexOutputComponents > 0 &&
                limits.limits.maxFragmentInputComponents > 0;
    });
}

extern "C" int x5_water_target_create(x5_window *w, uint32_t side, x5_water_target **out, x5_win_error *failure) {
    if (out) *out = nullptr;
    return attempt(failure, [&] {
        require(w && w->instance && out && side > 0 && side <= INT32_MAX, "invalid Water target constructor");
        auto *target = new x5_water_target(*w);
        *out = target;
        x5_window::Value window(*w), format(*w), factory(*w), width(*w), height(*w), attachment(*w);
        water_window_rid(*w, window);
        target->window = private_scene_rid_id(*w, window);
        w->run(w->service("RenderingServer"), "texture_2d_get_source_display_format", nullptr, 0, format);
        require(int_result(*w, format) == 5, "Water requires an actual RGBA8 source-display image");
        instantiate_resource(*w, "ImageTexture", factory);
        int64_t extent = side;
        w->integer(width.data, &extent); width.live = true;
        w->integer(height.data, &extent); height.live = true;
        private_scene_bool(*w, attachment, true);
        const GDExtensionConstVariantPtr create[]{width.data, height.data, format.data, attachment.data};
        target->image = std::make_unique<x5_texture>(*w);
        w->run(as_object(*w, factory), "create_empty", create, 4, target->image->object);
        auto *image = as_object(*w, target->image->object);
        x5_window::Value observed_format(*w), observed_width(*w), observed_height(*w), rid(*w), group(*w);
        w->run(image, "get_format", nullptr, 0, observed_format);
        w->run(image, "get_width", nullptr, 0, observed_width);
        w->run(image, "get_height", nullptr, 0, observed_height);
        require(int_result(*w, observed_format) == 5 && int_result(*w, observed_width) == side &&
                int_result(*w, observed_height) == side, "Water image changed its physical format or extent");
        target->image->observed_image_format = 5;
        w->run(image, "get_rid", nullptr, 0, rid);
        require(private_scene_rid_id(*w, rid), "Water image has no actual RID");
        const GDExtensionConstVariantPtr bind[]{rid.data, window.data};
        w->run(w->service("RenderingServer"), "source_display_group_create", bind, 2, group);
        target->group = private_scene_rid_id(*w, group);
        require(target->group, "Water image has no actual render-target group");
        x5_water_target_state_v1 state{};
        water_group_state(*w, *target, state);
        require(state.ready && !state.selected, "Water constructor did not leave a ready idle group");
    });
}
extern "C" int x5_water_target_observe(x5_window *w, x5_water_target *target,
                                      x5_water_target_state_v1 *out, x5_win_error *failure) {
    if (out) *out = {};
    return attempt(failure, [&] {
        require(w && w->instance && target && out, "missing Water target observation owner");
        water_group_state(*w, *target, *out);
    });
}
extern "C" x5_texture *x5_water_target_texture(x5_water_target *target) {
    return target ? target->image.get() : nullptr;
}
extern "C" int x5_water_target_drop(x5_window *w, x5_water_target *target, int *freed, x5_win_error *failure) {
    if (freed) *freed = 0;
    return attempt(failure, [&] {
        require(w && w->instance && target && target->owner == w && freed, "foreign Water target retirement");
        if (target->group) {
            x5_window::Value group(*w), result(*w);
            private_scene_rid(*w, group, target->group);
            const GDExtensionConstVariantPtr args[]{group.data};
            w->run(w->service("RenderingServer"), "source_display_group_free", args, 1, result);
            require(w->type(result.data) == GDEXTENSION_VARIANT_TYPE_BOOL && w->boolean(result.data),
                    "Water target group remains live during retirement");
            target->group = 0;
        }
        target->image.reset();
        delete target;
        *freed = 1;
    });
}




extern "C" int x5_water_read_consumer_v1(x5_window *w, void *instance, void *material,
        x5_water_target *mirror, x5_water_target *below, x5_water_consumer_v1 *out, x5_win_error *failure) {
    return attempt(failure, [&] {
        require(w && w->instance && instance && material && out, "missing Water surface");
        x5_water_consumer_v1 live{};
        live.instance = w->object_id(instance);
        live.material = w->object_id(material);
        x5_window::Value surface(*w), active(*w), rid(*w), mesh(*w), shader(*w);
        mesh_int(*w, surface, 0);
        const GDExtensionConstVariantPtr index[]{surface.data};
        w->run(instance, "get_active_material", index, 1, active);
        live.active = w->object_id(as_object(*w, active));
        w->run(material, "get_rid", nullptr, 0, rid);
        live.material_rid = private_scene_rid_id(*w, rid);
        w->run(instance, "get_mesh", nullptr, 0, mesh);
        live.mesh = w->object_id(as_object(*w, mesh));
        w->run(material, "get_shader", nullptr, 0, shader);
        live.shader = w->object_id(as_object(*w, shader));
        x5_water_target *targets[]{mirror, below};
        const char *names[]{"water_mirror", "water_below"};
        for (size_t i = 0; i < 2; ++i) {
            auto *target = targets[i];
            require(target && target->owner == w && target->image && &target->image->object.owner == w,
                    "missing or foreign Water target image");
            live.expected[i] = w->object_id(as_object(*w, target->image->object));
            const GDExtensionConstVariantPtr args[]{bridge_field_key(*w, names[i])};
            x5_window::Value texture(*w);
            w->run(material, "get_shader_parameter", args, 1, texture);
            if (w->type(texture.data) != GDEXTENSION_VARIANT_TYPE_NIL)
                live.sampled[i] = w->object_id(as_object(*w, texture));
        }
        *out = live;
    });
}
