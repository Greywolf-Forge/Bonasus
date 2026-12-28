// SPDX-License-Identifier: MIT

extern "C" x5_texture *x5_texture_cube_v1(x5_window *w, uint32_t size,
        int32_t format, int32_t mipmaps, size_t span,
        const uint8_t *px, const uint8_t *nx, const uint8_t *py, const uint8_t *ny,
        const uint8_t *pz, const uint8_t *nz, x5_win_error *failure) {
    std::unique_ptr<x5_texture> texture;
    const auto ok = attempt(failure, [&] {
        require(w && size && span, "missing cubemap dimensions or owner");
        const uint8_t *faces[]{px, nx, py, ny, pz, nz};
        x5_window::Value images(*w);
        packed(*w, GDEXTENSION_VARIANT_TYPE_ARRAY, 6, images);
        for (int i = 0; i < 6; ++i) {
            x5_window::Value image(*w), width(*w), height(*w), actual(*w);
            instantiate_resource(*w, "Image", image);
            set_image_data(*w, image, faces[i], span, size, size, format, mipmaps != 0);
            auto *ptr = as_object(*w, image);
            w->run(ptr, "get_width", nullptr, 0, width);
            w->run(ptr, "get_height", nullptr, 0, height);
            w->run(ptr, "get_format", nullptr, 0, actual);
            require(int_result(*w, width) == size && int_result(*w, height) == size &&
                    int_result(*w, actual) == format, "rejected cubemap face layout");
            mesh_slot(*w, images, i, image);
        }
        texture = std::make_unique<x5_texture>(*w);
        instantiate_resource(*w, "Cubemap", texture->object);
        auto *cube = as_object(*w, texture->object);
        const GDExtensionConstVariantPtr args[]{images.data};
        x5_window::Value result(*w), layers(*w);
        w->run(cube, "create_from_images", args, 1, result);
        require(int_result(*w, result) == 0, "Godot rejected cubemap images");
        w->run(cube, "get_layers", nullptr, 0, layers);
        require(int_result(*w, layers) == 6, "incomplete native cubemap");
        x5_window::Value observed(*w);
        w->run(cube, "get_format", nullptr, 0, observed);
        require(int_result(*w, observed) == format, "native cubemap changed the face format");
        texture->observed_image_format = static_cast<int32_t>(int_result(*w, observed));
    });
    return ok ? texture.release() : nullptr;
}
