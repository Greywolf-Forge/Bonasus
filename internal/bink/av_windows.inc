// SPDX-License-Identifier: MIT

extern "C" {
extern decltype(&avcodec_version) __imp_avcodec_version;
extern decltype(&avformat_version) __imp_avformat_version;
extern decltype(&avutil_version) __imp_avutil_version;
extern decltype(&swresample_version) __imp_swresample_version;
extern decltype(&swscale_version) __imp_swscale_version;
}
void origin(const char *symbol, const char *component, const char *config) {
    const std::string_view name(symbol);
    void *ptr = nullptr;
    if (name == "avcodec_version") ptr = reinterpret_cast<void *>(__imp_avcodec_version);
    if (name == "avformat_version") ptr = reinterpret_cast<void *>(__imp_avformat_version);
    if (name == "avutil_version") ptr = reinterpret_cast<void *>(__imp_avutil_version);
    if (name == "swresample_version") ptr = reinterpret_cast<void *>(__imp_swresample_version);
    if (name == "swscale_version") ptr = reinterpret_cast<void *>(__imp_swscale_version);
    auto module = static_cast<HMODULE>(x5pe::image_base(ptr));
    if (!module || reinterpret_cast<void *>(GetProcAddress(module, symbol)) != ptr)
        mismatch("unavailable imported function");
    auto path = std::filesystem::path(x5pe::module_path(ptr)).u8string();
    if (!x5PortableAVOrigin(component, reinterpret_cast<const char *>(path.c_str()), config))
        mismatch("unexpected PE path, configuration or SHA-256");
}
