// SPDX-License-Identifier: MIT


namespace {
void vulkan_samples(x5_window &w, int &maximum, std::vector<int> &color, std::vector<int> &depth) {
    require(w.instance && renderer_identity(w).backend == X5_RENDERER_FORWARD_PLUS,
            "sample census requires the active Vulkan renderer");
    x5_window::Value thread(w), device(w);
    auto *server = w.service("RenderingServer");
    w.run(server, "is_on_render_thread", nullptr, 0, thread);
    require(w.type(thread.data) == GDEXTENSION_VARIANT_TYPE_BOOL && w.boolean(thread.data),
            "sample census requires the renderer owner thread");
    w.run(server, "get_rendering_device", nullptr, 0, device);
    auto *actual = as_object(w, device);
    require(actual, "sample census has no MAIN RenderingDevice");
    const auto instance = reinterpret_cast<VkInstance>(static_cast<uintptr_t>(
        source_driver_resource(w, actual, "DRIVER_RESOURCE_TOPMOST_OBJECT")));
    const auto physical = reinterpret_cast<VkPhysicalDevice>(static_cast<uintptr_t>(
        source_driver_resource(w, actual, "DRIVER_RESOURCE_PHYSICAL_DEVICE")));

    auto close_loader = [](void *p) noexcept { close_library(p); };
    std::unique_ptr<void, decltype(close_loader)> loader(
        open_vulkan(), close_loader);
    require(loader != nullptr, "sample census requires the Vulkan loader");
    const auto get = reinterpret_cast<PFN_vkGetInstanceProcAddr>(library_symbol(loader.get(), "vkGetInstanceProcAddr"));
    require(get, "sample census has no Vulkan procedure lookup");
    const auto properties = reinterpret_cast<PFN_vkGetPhysicalDeviceProperties>(
        get(instance, "vkGetPhysicalDeviceProperties"));
    const auto query = reinterpret_cast<PFN_vkGetPhysicalDeviceImageFormatProperties>(
        get(instance, "vkGetPhysicalDeviceImageFormatProperties"));
    require(properties && query, "sample census has no Vulkan physical-device queries");
    VkPhysicalDeviceProperties props{};
    properties(physical, &props);
    const auto &limits = props.limits;
    auto read = [&](VkFormat format, VkImageUsageFlags usage, VkSampleCountFlags supported,
                    std::vector<int> &rows) {
        VkImageFormatProperties image{};
        const auto result = query(physical, format, VK_IMAGE_TYPE_2D, VK_IMAGE_TILING_OPTIMAL,
                                  usage, 0, &image);
        if (result == VK_ERROR_FORMAT_NOT_SUPPORTED)
            return;
        require(result == VK_SUCCESS && image.sampleCounts, "Vulkan sample-count query failed");
        for (unsigned n = VK_SAMPLE_COUNT_64_BIT; n; n >>= 1)
            if (n & supported & image.sampleCounts)
                rows.push_back(static_cast<int>(n));
    };
    read(VK_FORMAT_R8G8B8A8_UNORM, VK_IMAGE_USAGE_COLOR_ATTACHMENT_BIT,
         limits.framebufferColorSampleCounts, color);
    read(VK_FORMAT_D24_UNORM_S8_UINT, VK_IMAGE_USAGE_DEPTH_STENCIL_ATTACHMENT_BIT,
         limits.framebufferDepthSampleCounts & limits.framebufferStencilSampleCounts, depth);
    maximum = color.empty() || depth.empty() ? 0 : std::min(color.front(), depth.front());
}
}
