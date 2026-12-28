#include <ft2build.h>
#include FT_FREETYPE_H
#include FT_OUTLINE_H
#include FT_MODULE_H

static_assert(FREETYPE_MAJOR == 2 && FREETYPE_MINOR == 15 && FREETYPE_PATCH == 0,
              "Godot 4.8 requires matching FreeType 2.15.0 headers");

struct x5_outline_batch {
    std::vector<x5_outline_glyph> glyphs;
    std::vector<std::vector<uint8_t>> buffers;
};
extern "C" void x5_outlines_drop(x5_outline_batch *b) { delete b; }

extern "C" x5_outline_batch *x5_font_outlines(x5_window *w, const uint8_t *data, size_t length,
        int index, int px, int height, int descent, int features, const uint32_t *codes, size_t count,
        const x5_outline_glyph **rows, int *limit, x5_win_error *failure) {
    std::unique_ptr<x5_outline_batch> batch;
    bool ok = attempt(failure, [&] {
        require(data && length && length <= LONG_MAX && index >= 0 && px > 0 && height > 0 &&
                descent >= 0 && descent < height && codes && count && rows && limit, "invalid glyph batch");
        require(w, "font upload has no actual Window owner");
        *limit = rendering_texture_extent_2d(*w);
        require(*limit > 0 && height <= *limit, "GFont height exceeds backend texture extent");
#define X5_FT(name) auto name = reinterpret_cast<decltype(&::FT_##name)>(font_symbol(*w, "FT_" #name))
        X5_FT(Init_FreeType); X5_FT(Done_FreeType); X5_FT(New_Memory_Face); X5_FT(Done_Face);
        X5_FT(Select_Charmap); X5_FT(Set_Pixel_Sizes); X5_FT(Property_Set); X5_FT(Property_Get);
        X5_FT(Get_Char_Index); X5_FT(Load_Glyph); X5_FT(Outline_Get_CBox); X5_FT(Outline_Embolden);
        X5_FT(Outline_Transform); X5_FT(Outline_Translate); X5_FT(Outline_Get_Bitmap); X5_FT(MulDiv);
#undef X5_FT
        FT_Library lib{};
        require(Init_FreeType(&lib) == 0, "FreeType initialization failed");
        std::unique_ptr<FT_LibraryRec_, decltype(Done_FreeType)> owner(lib, Done_FreeType);
        FT_UInt interpreter = 40, observed{};
        require(!Property_Set(lib, "truetype", "interpreter-version", &interpreter) &&
                !Property_Get(lib, "truetype", "interpreter-version", &observed) && observed == interpreter,
                "FreeType TrueType hinting engine unavailable");
        FT_Face face{};
        require(New_Memory_Face(lib, data, static_cast<FT_Long>(length), index, &face) == 0,
                "cannot open caption font");
        std::unique_ptr<FT_FaceRec_, decltype(Done_Face)> instance(face, Done_Face);
        batch = std::make_unique<x5_outline_batch>();
        if (!FT_IS_SCALABLE(face) || Select_Charmap(face, FT_ENCODING_UNICODE)) {
            *rows = nullptr;
            return;
        }
        require(!Set_Pixel_Sizes(face, 0, px), "cannot set caption pixel size");
        batch->glyphs.resize(count);
        batch->buffers.resize(count);
        const bool bold = features & X5_FONT_EMBOLDEN;
        const bool mono = features & X5_FONT_MONO;
        const bool italic = features & X5_FONT_OBLIQUE;
        FT_Matrix shear{0x10000, static_cast<FT_Fixed>(caption_slant * 65536), 0, 0x10000};
        const FT_Pos strength = bold ? MulDiv(px, 64, 24) : 0;
        std::vector<uint8_t> bits;
        const auto floor_px = [](FT_Pos n) { return static_cast<int>(n < 0 ? -((-n + 63) / 64) : n / 64); };
        auto load = [&](FT_UInt glyph, FT_Int32 flags) {
            require(!Load_Glyph(face, glyph, flags | FT_LOAD_IGNORE_GLOBAL_ADVANCE_WIDTH | FT_LOAD_PEDANTIC),
                    "cannot load hinted GFont glyph");
            return face->glyph;
        };
        for (size_t n = 0; n < count; ++n) {
            const auto id = Get_Char_Index(face, codes[n]);
            auto &out = batch->glyphs[n];
            auto slot = load(id, FT_LOAD_TARGET_MONO);
            if (slot->format != FT_GLYPH_FORMAT_OUTLINE) continue;
            out.mapped = id != 0;
            out.advance = floor_px(slot->metrics.horiAdvance) + (bold ? 1 : 0);
            out.advance_integer = (slot->metrics.horiAdvance % 64) == 0;
            auto bounds = [&](int &left, int &width, bool abc) {
                if (bold || italic) {
                    if (italic) Outline_Transform(&slot->outline, &shear);
                    if (bold) require(!Outline_Embolden(&slot->outline, strength), "cannot embolden GFont outline");
                    FT_BBox box{};
                    Outline_Get_CBox(&slot->outline, &box);
                    left = floor_px(box.xMin);
                    width = abc ? std::max(1, -floor_px(box.xMin - box.xMax))
                                : -floor_px(-box.xMax) - left;
                } else {
                    left = floor_px(slot->metrics.horiBearingX);
                    width = -floor_px(-slot->metrics.horiBearingX - slot->metrics.width) - left;
                }
            };
            bounds(out.left, out.width, true);
            require(out.width >= 0 && out.width <= *limit, "GFont advance cell exceeds texture extent");
            if (!out.width) continue;
            slot = load(id, (mono ? FT_LOAD_TARGET_MONO : FT_LOAD_TARGET_NORMAL) | FT_LOAD_NO_BITMAP);
            require(slot->format == FT_GLYPH_FORMAT_OUTLINE, "missing GFont gray outline");
            bounds(out.gray_left, out.gray_width, false);
            if (!slot->outline.n_contours || !out.gray_width) { out.gray_width = 0; continue; }
            require(out.gray_width > 0 && out.gray_width <= *limit, "invalid gray outline extent");
            auto &gray = batch->buffers[n];
            gray.resize(size_t(out.gray_width) * height);
            Outline_Translate(&slot->outline, -FT_Pos(out.gray_left) * 64, FT_Pos(descent) * 64);
            FT_Bitmap bitmap{};
            bitmap.width = out.gray_width;
            bitmap.rows = height;
            if (mono) {


                bitmap.pitch = ((out.gray_width + 15) / 16) * 2;
                bitmap.pixel_mode = FT_PIXEL_MODE_MONO;
                bitmap.num_grays = 2;
                bits.assign(size_t(bitmap.pitch) * height, 0);
                bitmap.buffer = bits.data();
            } else {
                bitmap.pitch = out.gray_width;
                bitmap.pixel_mode = FT_PIXEL_MODE_GRAY;
                bitmap.num_grays = 256;
                bitmap.buffer = gray.data();
            }
            require(!Outline_Get_Bitmap(lib, &slot->outline, &bitmap), "GFont outline rasterization failed");
            if (mono) {
                for (int y = 0; y < height; ++y) {
                    const auto *row = bits.data() + size_t(y) * bitmap.pitch;
                    auto *dst = gray.data() + size_t(y) * out.gray_width;
                    for (int x = 0; x < out.gray_width; ++x)
                        dst[x] = (row[x / 8] & (0x80 >> (x % 8))) ? 255 : 0;
                }
            }
            out.gray = gray.data();
        }
        *rows = batch->glyphs.data();
    });
    return ok ? batch.release() : nullptr;
}
