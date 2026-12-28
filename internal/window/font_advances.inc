#include <climits>



extern "C" int x5_font_advances(x5_window *w, const uint8_t *data, size_t length,
                                 int index, int pixels, const uint32_t *code, size_t count,
                                 int32_t *advances, x5_win_error *fail) {
    return attempt(fail, [&] {
        require(data && length && length <= LONG_MAX && index >= 0 && pixels > 0 &&
                    (!count || (code && advances)), "invalid font advance request");
        using Handle = void *;
        auto symbol = [&](const char *name) {
            auto ptr = library_symbol(w->library, name);
            require(ptr, name);
            return ptr;
        };
        auto init = reinterpret_cast<int (*)(Handle *)>(symbol("FT_Init_FreeType"));
        auto close = reinterpret_cast<int (*)(Handle)>(symbol("FT_Done_FreeType"));
        auto open = reinterpret_cast<int (*)(Handle, const uint8_t *, long, long, Handle *)>(
            symbol("FT_New_Memory_Face"));
        auto drop = reinterpret_cast<int (*)(Handle)>(symbol("FT_Done_Face"));
        auto size = reinterpret_cast<int (*)(Handle, unsigned, unsigned)>(symbol("FT_Set_Pixel_Sizes"));
        auto unicode = reinterpret_cast<int (*)(Handle, unsigned)>(symbol("FT_Select_Charmap"));
        auto get = reinterpret_cast<unsigned (*)(Handle, unsigned long)>(symbol("FT_Get_Char_Index"));
        auto advance = reinterpret_cast<int (*)(Handle, unsigned, int32_t, long *)>(symbol("FT_Get_Advance"));
        Handle lib{}, face{};
        require(init(&lib) == 0 && lib, "FreeType initialization failed");
        std::unique_ptr<void, decltype(close)> owner(lib, close);
        require(open(lib, data, static_cast<long>(length), index, &face) == 0 && face, "invalid font face");
        std::unique_ptr<void, decltype(drop)> instance(face, drop);
        require(unicode(face, 0x756e6963) == 0 && size(face, 0, pixels) == 0, "invalid Unicode font size");
        for (size_t i=0; i<count; ++i) {
            const auto glyph = get(face, code[i]);
            if (!glyph) { advances[i] = -1; continue; }
            long step{};
            require(advance(face, glyph, 2 << 16  , &step) == 0 &&
                    step >= 0 && step % 65536 == 0 && step / 65536 <= INT32_MAX,
                    "invalid hinted font advance");
            advances[i] = static_cast<int32_t>(step / 65536);
        }
    });
}
