// SPDX-License-Identifier: MIT


#define VK_NO_PROTOTYPES
#include <vulkan/vulkan_core.h>

namespace {
uint64_t source_driver_resource(x5_window &w, void *device, const char *constant) {
    x5_window::Value cls(w), name(w), present(w), key(w), rid(w), index(w), result(w);
    mesh_string(w, cls, "RenderingDevice");
    mesh_string(w, name, constant);
    const GDExtensionConstVariantPtr names[]{cls.data, name.data};
    w.run(w.service("ClassDB"), "class_has_integer_constant", names, 2, present);
    require(w.type(present.data) == GDEXTENSION_VARIANT_TYPE_BOOL && w.boolean(present.data),
            "RenderingDevice driver resource constant unavailable");
    w.run(w.service("ClassDB"), "class_get_integer_constant", names, 2, key);
    require(w.type(key.data) == GDEXTENSION_VARIANT_TYPE_INT,
            "RenderingDevice driver resource key is not integer");


    GDExtensionCallError constructed{};
    w.symbol<GDExtensionInterfaceVariantConstruct>("variant_construct")(
        GDEXTENSION_VARIANT_TYPE_RID, rid.data, nullptr, 0, &constructed);
    rid.live = constructed.error == GDEXTENSION_CALL_OK;
    require(rid.live && w.type(rid.data) == GDEXTENSION_VARIANT_TYPE_RID,
            "cannot construct the driver resource's empty RID");
    int64_t zero = 0;
    w.integer(index.data, &zero);
    index.live = true;
    const GDExtensionConstVariantPtr args[]{key.data, rid.data, index.data};
    w.run(device, "get_driver_resource", args, 3, result);
    require(w.type(result.data) == GDEXTENSION_VARIANT_TYPE_INT,
            "RenderingDevice driver handle is not integer");

    const auto bits = static_cast<uint64_t>(int_result(w, result));
    require(bits != 0, "RenderingDevice returned no actual Vulkan handle");
    return bits;
}
}

extern "C" int x5_window_source_vulkan_limits_v1(
    x5_window *w, x5_source_vulkan_limits *out, x5_win_error *error) {
    if (out)
        *out = {};
    return attempt(error, [&] {
        require(w && w->instance && out, "missing source Vulkan owner/result");
        const auto identity = renderer_identity(*w);
        require(w->rendering_backend == X5_RENDERER_FORWARD_PLUS &&
                    identity.backend == X5_RENDERER_FORWARD_PLUS,
                "source Vulkan query requires actual Forward+ Vulkan");
        x5_window::Value thread(*w), device(*w);
        w->run(w->service("RenderingServer"), "is_on_render_thread", nullptr, 0, thread);
        require(w->type(thread.data) == GDEXTENSION_VARIANT_TYPE_BOOL && w->boolean(thread.data),
                "source Vulkan query requires the renderer owner thread");
        w->run(w->service("RenderingServer"), "get_rendering_device", nullptr, 0, device);
        auto *actual = as_object(*w, device);
        require(actual != nullptr, "source Vulkan query has no MAIN RenderingDevice");
        const auto instance_bits = source_driver_resource(*w, actual, "DRIVER_RESOURCE_TOPMOST_OBJECT");
        const auto physical_bits = source_driver_resource(*w, actual, "DRIVER_RESOURCE_PHYSICAL_DEVICE");
        static_assert(sizeof(uintptr_t) == sizeof(uint64_t));
        const auto instance = reinterpret_cast<VkInstance>(static_cast<uintptr_t>(instance_bits));
        const auto physical = reinterpret_cast<VkPhysicalDevice>(static_cast<uintptr_t>(physical_bits));

        auto close_loader = [](void *handle) noexcept { close_library(handle); };
        std::unique_ptr<void, decltype(close_loader)> loader(
            open_vulkan(), close_loader);
        require(loader != nullptr, "source Vulkan loader is unavailable");
        const auto get_instance_proc = reinterpret_cast<PFN_vkGetInstanceProcAddr>(
            library_symbol(loader.get(), "vkGetInstanceProcAddr"));
        require(get_instance_proc != nullptr, "source Vulkan instance proc lookup is unavailable");
        const auto get_properties = reinterpret_cast<PFN_vkGetPhysicalDeviceProperties>(
            get_instance_proc(instance, "vkGetPhysicalDeviceProperties"));
        require(get_properties != nullptr, "source Vulkan physical-device query is unavailable");
        VkPhysicalDeviceProperties properties{};
        get_properties(physical, &properties);
        const auto &v = properties.limits;
        x5_source_vulkan_limits observed{};
        observed.api_version = properties.apiVersion;
        observed.driver_version = properties.driverVersion;
        observed.vendor_id = properties.vendorID;
        observed.device_id = properties.deviceID;
        observed.device_type = static_cast<uint32_t>(properties.deviceType);
        observed.per_stage_sampled_images = v.maxPerStageDescriptorSampledImages;
        observed.descriptor_set_sampled_images = v.maxDescriptorSetSampledImages;
        observed.per_stage_samplers = v.maxPerStageDescriptorSamplers;
        observed.descriptor_set_samplers = v.maxDescriptorSetSamplers;
        observed.per_stage_uniform_buffers = v.maxPerStageDescriptorUniformBuffers;
        observed.descriptor_set_uniform_buffers = v.maxDescriptorSetUniformBuffers;
        observed.per_stage_storage_buffers = v.maxPerStageDescriptorStorageBuffers;
        observed.descriptor_set_storage_buffers = v.maxDescriptorSetStorageBuffers;
        observed.per_stage_storage_images = v.maxPerStageDescriptorStorageImages;
        observed.descriptor_set_storage_images = v.maxDescriptorSetStorageImages;
        observed.bound_descriptor_sets = v.maxBoundDescriptorSets;
        observed.push_constants_bytes = v.maxPushConstantsSize;
        observed.uniform_buffer_bytes = v.maxUniformBufferRange;
        observed.per_stage_resources = v.maxPerStageResources;
        observed.fragment_output_attachments = v.maxFragmentOutputAttachments;
        observed.color_attachments = v.maxColorAttachments;
        observed.fragment_combined_output_resources = v.maxFragmentCombinedOutputResources;
        *out = observed;
    });
}
