//go:build bts319 && linux && amd64 && cgo

#include "world_bridge.hpp"

#include "CvArtFileMgr.h"
#include "graph_sources.h"
using namespace x5world;
static const char *interfacePath(const Session &s, const char *tag) {
  auto &art = s.get<CvArtFileMgr &(*)()>("_ZN12CvArtFileMgr11GetInstanceEv")();
  const auto *info =
      s.get<CvArtInfoInterface *(*)(const CvArtFileMgr *, const char *)>(
          "_ZNK12CvArtFileMgr19getInterfaceArtInfoEPKc")(&art, tag);
  if (!info)
    throw std::runtime_error("missing InterfaceArt");
  return s.get<const char *(*)(const CvAssetInfoBase *)>(
      "_ZNK15CvAssetInfoBase7getPathEv")(info);
}
static const CvMainMenuInfo &selectedMenu(const Session &s, int32_t index) {
  const auto count =
      s.get<int (*)(CvGlobals *)>("_ZN9CvGlobals15getNumMainMenusEv")(s.gc);
  const auto &rows = s.infos<CvMainMenuInfo>("_ZN9CvGlobals12getMainMenusEv");
  if (index < 0 || count <= 0 || static_cast<size_t>(count) != rows.size() ||
      !rows[index < count ? index : 0])
    throw std::runtime_error("invalid active main menu table or profile index");
  return s.get<const CvMainMenuInfo &(*)(CvGlobals *, int)>(
      "_ZN9CvGlobals12getMainMenusEi")(s.gc, index);
}

extern "C" int x5_main_menu_graphic(void *mod, void *base, int32_t index, int graphic,
                                  const char **path, int *slideshow, x5_failure *f) {
  return run(mod, base, f, [&](const Session &s) {
    *slideshow = 0;
    const auto &menu = selectedMenu(s, index);
    using Result = decltype(menu.getScene());
    const char *getter = "_ZNK14CvMainMenuInfo8getSceneB5cxx11Ev";
    if (graphic != X5_MENU_SCENE) {
      getter = "_ZNK14CvMainMenuInfo10getLoadingB5cxx11Ev";
      if (graphic == X5_MENU_NEW_LOADING) {
        const auto &core = s.core();
        if (core.getType() == GAME_SP_NEW &&
            core.getEra() == s.get<int (*)(const CvGlobals *, const char *)>(
                "_ZNK9CvGlobals12getDefineINTEPKc")(s.gc, "STANDARD_ERA")) {
          *slideshow = 1;
          getter = "_ZNK14CvMainMenuInfo19getLoadingSlideshowB5cxx11Ev";
        }
      }
    }
    auto tag = s.get<Result (*)(const CvMainMenuInfo *)>(getter)(&menu);
    if (tag.empty())
      throw std::runtime_error("active main menu lacks its requested graphic");
    *path = interfacePath(s, tag.c_str());
  });
}
extern "C" int x5_main_menu_sound(void *mod, void *base, int32_t index,
                                  char **out, x5_failure *f) {
  return run(mod, base, f, [&](const Session &s) {
    const auto &menu = selectedMenu(s, index);
    const auto value = s.get<std::string (*)(const CvMainMenuInfo *)>(
        "_ZNK14CvMainMenuInfo13getSoundtrackB5cxx11Ev")(&menu);
    if (value.find(char(0)) != std::string::npos)
      throw std::runtime_error("embedded NUL in menu soundtrack ID");
    *out = ::strdup(value.c_str());
    if (!*out)
      throw std::bad_alloc();
  });
}
extern "C" int x5_graph_sources(void *mod, void *base, const char **path,
                                int32_t *white, int32_t *black, x5_failure *f) {
  return run(mod, base, f, [&](const Session &s) {
    *path = interfacePath(s, "POPUPS_BACKGROUND_TRANSPARENT");
    auto find = s.get<int (*)(const CvGlobals *, const char *, bool)>(
        "_ZNK9CvGlobals20getInfoTypeForStringEPKcb");
    *white = find(s.gc, "COLOR_WHITE", true);
    *black = find(s.gc, "COLOR_BLACK", true);
  });
}
extern "C" int x5_interface_graphic(void *mod, void *base, const char *tag,
                                    const char **path, x5_failure *f) {
  return run(mod, base, f,
             [&](const Session &s) { *path = interfacePath(s, tag); });
}

extern "C" int x5_slide_count(void *mod, void *base, int32_t *count, x5_failure *f) {
  return run(mod, base, f, [&](const Session &s) {
    *count=s.get<int (*)(CvGlobals *)>("_ZN9CvGlobals20getNumSlideShowInfosEv")(s.gc);
  });
}
extern "C" int x5_slide_row(void *mod, void *base, int32_t i, const char **path,
                            const char **transition, float *start, x5_failure *f) {
  return run(mod, base, f, [&](const Session &s) {
    auto *row=s.infos<CvSlideShowInfo>("_ZN9CvGlobals16getSlideShowInfoEv").at(i);
    if (!row) throw std::runtime_error("missing SDK slideshow row");
    using Get = const char *(*)(CvSlideShowInfo *);
    *path=s.get<Get>("_ZN15CvSlideShowInfo7getPathEv")(row);
    *transition=s.get<Get>("_ZN15CvSlideShowInfo17getTransitionTypeEv")(row);
    *start=s.get<float (*)(CvSlideShowInfo *)>("_ZN15CvSlideShowInfo12getStartTimeEv")(row);
    if (!*path || !**path || !*transition) throw std::runtime_error("invalid SDK slideshow entry");
  });
}

extern "C" int x5_loading_hint_count(void *mod, void *base, int32_t *count, x5_failure *f) {
  return run(mod,base,f,[&](const Session &s) {
    *count=s.get<int (*)(CvGlobals *)>("_ZN9CvGlobals11getNumHintsEv")(s.gc);
  });
}
extern "C" int x5_loading_hint_key(void *mod, void *base, int32_t index, const x5_wide **key, size_t *len, x5_failure *f) {
  return run(mod,base,f,[&](const Session &s) {
    auto &info=s.get<CvInfoBase &(*)(CvGlobals *,int)>("_ZN9CvGlobals8getHintsEi")(s.gc,index);
    auto text=s.get<const wchar_t *(*)(const CvInfoBase *)>("_ZNK10CvInfoBase14getTextKeyWideEv")(&info);
    if (!text) throw std::runtime_error("missing SDK Hint text key");
    *key=reinterpret_cast<const x5_wide *>(text);
    *len=std::wcslen(text);
  });
}

extern "C" int x5_random_slide_count(void *mod, void *base, int32_t *count, x5_failure *f) {
  return run(mod, base, f, [&](const Session &s) {
    *count = s.get<int (*)(CvGlobals *)>("_ZN9CvGlobals26getNumSlideShowRandomInfosEv")(s.gc);
  });
}
extern "C" int x5_random_slide_path(void *mod, void *base, int32_t i, const char **path, x5_failure *f) {
  return run(mod, base, f, [&](const Session &s) {
    auto *row = s.infos<CvSlideShowRandomInfo>("_ZN9CvGlobals22getSlideShowRandomInfoEv").at(i);
    if (!row) throw std::runtime_error("missing SDK random slideshow row");
    using Get = const char *(*)(CvSlideShowRandomInfo *);
    *path = s.get<Get>("_ZN21CvSlideShowRandomInfo7getPathEv")(row);
    if (!*path || !**path) throw std::runtime_error("missing SDK random slide path");
  });
}
