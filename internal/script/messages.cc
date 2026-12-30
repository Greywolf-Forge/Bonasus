//go:build bts319 && linux && amd64 && cgo

#include "../session/world_bridge.hpp"
#include "CvDLLInterfaceIFaceBase.h"
#include "CvGameAI.h"
#include "CvUnit.h"
#include "CyPlot.h"
#include "plot_current.hpp"
#include "CyUnit.h"
#include "CvDLLEngineIFaceBase.h"
#include "../session/plot_layers.h"
#include <pybind11/pybind11.h>
#include <pybind11/stl.h>
#include <optional>
#include <thread>

namespace py = pybind11;
namespace {
struct InterfaceOwner {
  void *module, *base;
  std::thread::id thread;
  CvDLLUtilityIFaceBase &utility() const {
    if (std::this_thread::get_id() != thread)
      throw std::runtime_error("Python callback outside game owner");
    x5world::Session s(module, base);
    auto *utility = s.get<CvDLLUtilityIFaceBase *(*)(CvGlobals *)>(
        "_ZN9CvGlobals17getDLLIFaceNonInlEv")(s.gc);
    if (!utility) throw std::runtime_error("Python callback outside a live game");
    return *utility;
  }
  CvDLLInterfaceIFaceBase &view() const {
    auto *view = utility().getInterfaceIFace();
    if (!view)
      throw std::runtime_error("Python message outside a live game interface");
    return *view;
  }
};
const char *asset(const std::optional<std::string> &name) {
  if (!name)
    return nullptr;
  if (name->find(char(0)) != name->npos)
    throw py::value_error("NUL in asset name");
  return name->c_str();
}
CvWString description(const std::wstring &text) {
  if (text.find(wchar_t(0)) != text.npos)
    throw py::value_error("NUL in message description");
  CvWString result;
  result.assign(text.data(), text.size());
  return result;
}
}


void x5_bind_messages(PyObject *loader, void *module, void *base) {
  InterfaceOwner owner{module, base, std::this_thread::get_id()};
  auto target = py::reinterpret_borrow<py::module_>(loader);


  target.attr("_trigger_effect") = py::cpp_function([owner](int id, const NiPoint3 &point) {
    x5abi::SDKScope sdk;
    auto *engine = owner.utility().getEngineIFace();
    if (!engine) throw std::runtime_error("Python effect outside a live engine");
#ifdef X5_ENGINE_TRIGGER
    engine->X5_ENGINE_TRIGGER(id, point, 0.0f);
#else
    engine->TriggerEffect(id, point, 0.0f);
#endif
  });
  target.attr("_just_look_at_point") = py::cpp_function([owner](const NiPoint3 &point) {
    x5abi::SDKScope sdk;
    owner.view().lookAt(point, CAMERALOOKAT_NORMAL, point);
  });


  target.attr("_cheat_enabled") = py::cpp_function([owner]() {
    x5abi::SDKScope sdk;
    auto &utility = owner.utility();
    x5world::Session s(owner.module, owner.base);
    auto &game = s.get<CvGameAI&(*)(CvGlobals*)>("_ZN9CvGlobals7getGameEv")(s.gc);
    if (s.get<bool(*)(const CvGame*)>("_ZNK6CvGame17isGameMultiPlayerEv")(&game) ||
        !s.core().getAdminPassword().empty()) return false;
    return utility.getChtLvl() != 0;
  });

  target.attr("_is_focused") = py::cpp_function([owner]() {
    x5abi::SDKScope sdk;
    return owner.view().isFocused();
  });
  target.attr("_is_focused_widget") = py::cpp_function([owner]() {
    x5abi::SDKScope sdk;
    return owner.view().isFocusedWidget();
  });
  target.attr("_set_world_builder") = py::cpp_function([owner](bool on) {
    x5abi::SDKScope sdk;
    owner.view().setWorldBuilder(on);
  });

  target.attr("_append_landscape_mark") = py::cpp_function([owner](bool area, int x, int y, int style, int layer, py::bytes name, float alpha) {
    x5abi::SDKScope scope;
    auto* engine=owner.utility().getEngineIFace();
    if(!engine) return;
    int live;
    {
      x5abi::HostCallback host;
      live=x5_plot_manager_live(owner.module,owner.base);
    }
    if(live<0) throw std::runtime_error("plot marker outside the live landscape owner");
    if(!live) return;
    std::string key=name;
    if(key.find(char(0))!=std::string::npos) throw py::value_error("NUL in plot color name");
    x5world::Session s(owner.module,owner.base);
    const auto id=s.get<int(*)(const CvGlobals*,const char*,bool)>("_ZNK9CvGlobals20getInfoTypeForStringEPKcb")(s.gc,key.c_str(),false);
    const auto& colors=s.infos<CvColorInfo>("_ZN9CvGlobals12getColorInfoEv");
    if(id<0 || size_t(id)>=colors.size() || !colors[id]) throw py::value_error("unknown plot color "+key);
    auto rgba=s.get<const NiColorA&(*)(const CvColorInfo*)>("_ZNK11CvColorInfo8getColorEv")(colors[id]);
    rgba.a=alpha;
    if(area) engine->fillAreaBorderPlot(x,y,rgba,static_cast<AreaBorderLayers>(layer));
    else engine->addColoredPlot(x,y,rgba,static_cast<PlotStyles>(style),static_cast<PlotLandscapeLayers>(layer));
  });
  target.attr("_clear_landscape_layer") = py::cpp_function([owner](int layer, bool border) {
    x5abi::SDKScope sdk;
    auto *engine = owner.utility().getEngineIFace();
    if (!engine) return;
    if (border) engine->clearAreaBorderPlots(static_cast<AreaBorderLayers>(layer));
    else engine->clearColoredPlots(static_cast<PlotLandscapeLayers>(layer));
  });


  target.attr("_audio_2d_ordinal") = py::cpp_function([owner](std::string name) {
    x5abi::SDKScope sdk;
    return owner.utility().getAudioTagIndex(asset(name), AUDIOTAG_2DSCRIPT);
  });
  target.attr("_audio_3d_ordinal") = py::cpp_function([owner](std::string name) {
    x5abi::SDKScope sdk;
    return owner.utility().getAudioTagIndex(asset(name), AUDIOTAG_3DSCRIPT);
  });
  target.attr("_play_general_sound") = py::cpp_function([owner](std::string name) {
    x5abi::SDKScope sdk;
    owner.view().playGeneralSound(asset(name));
  });


  target.attr("_play_general_sound_at_plot") = py::cpp_function(
      [owner](std::string name, py::handle item) {
        CvPlot *plot = nullptr;
        if (!x5_read_current_plot(item.ptr(), owner.module, owner.base, plot))
          throw py::type_error("playGeneralSoundAtPlot requires a CyPlot");
        x5abi::SDKScope sdk;
        x5world::Session s(owner.module, owner.base);
        const auto point = s.get<NiPoint3 (*)(const CvPlot *)>("_ZNK6CvPlot8getPointEv")(plot);
        owner.view().playGeneralSound(asset(name), point);
      });
  target.attr("_look_at_city_offset") = py::cpp_function([owner](int city) {
    x5abi::SDKScope sdk;
    owner.view().lookAtCityOffset(city);
  });
  target.attr("_select_unit") = py::cpp_function(
      [owner](CyUnit &unit, bool clear, bool toggle, bool sound) {
        x5abi::SDKScope sdk;
        owner.view().selectUnit(unit.getUnit(), clear, toggle, sound);
      });

  target.attr("_select_group") = py::cpp_function(
      [owner](CyUnit &unit, bool shift, bool ctrl, bool alt) {
        x5abi::SDKScope sdk;
        auto *selected = unit.getUnit();
        if (!selected) throw py::value_error("selectGroup requires a live unit");
        owner.view().selectGroup(selected, shift, ctrl, alt);
      });


  target.attr("_interface_plot_unit") = py::cpp_function(
      [owner](CyPlot &plot, int index) -> std::optional<std::pair<int, int>> {
        x5abi::SDKScope sdk;
        auto *unit = owner.view().getInterfacePlotUnit(plot.getPlot(), index);
        if (!unit) return std::nullopt;
        x5world::Session s(owner.module, owner.base);
        auto ref = s.get<IDInfo (*)(const CvUnit *)>("_ZNK6CvUnit9getIDInfoEv")(unit);
        return std::make_pair(int(ref.eOwner), ref.iID);
      });
  target.attr("_city_screen_up") = py::cpp_function([owner]() {
    x5abi::SDKScope sdk;
    return owner.view().isCityScreenUp();
  });
  target.attr("_interface_dirty") = py::cpp_function([owner](int bit, std::optional<bool> change) {
    if(bit<0 || bit>=NUM_INTERFACE_DIRTY_BITS) throw py::value_error("invalid InterfaceDirtyBits member");
    x5abi::SDKScope sdk;
    auto &iface=owner.view();
    auto item=static_cast<InterfaceDirtyBits>(bit);
    if(change)iface.setDirty(item,*change);
    return iface.isDirty(item);
  });
  target.attr("_add_message") = py::cpp_function(
      [owner](int player, bool force, int length, std::wstring text,
              std::optional<std::string> sound, int kind,
              std::optional<std::string> icon, int color, int x, int y,
              bool off, bool on) {
        if (kind < NO_MESSAGE_TYPE || kind >= NUM_INTERFACE_MESSAGE_TYPES)
          throw py::value_error("invalid SDK message type");
        x5abi::SDKScope sdk;
#ifdef X5_EXTERNAL_MESSAGE
        using Message = void (*)(CvDLLInterfaceIFaceBase*, PlayerTypes, bool, int, CvWString, LPCTSTR,
                                 InterfaceMessageTypes, LPCSTR, ColorTypes, int, int, bool, bool);
        auto send=x5world::Session(owner.module,owner.base).get<Message>(
            "_ZN23CvDLLInterfaceIFaceBase10addMessageE11PlayerTypesbi9CvWStringPKc21InterfaceMessageTypesS3_10ColorTypesiibb");
        send(&owner.view(), PlayerTypes(player), force, length,
#else
        owner.view().addMessage(PlayerTypes(player), force, length,
#endif
                                description(text), asset(sound),
                                InterfaceMessageTypes(kind), asset(icon),
                                ColorTypes(color), x, y, off, on);
      });
  target.attr("_add_combat_message") =
      py::cpp_function([owner](int player, std::wstring text) {
        x5abi::SDKScope sdk;
        owner.view().addCombatMessage(PlayerTypes(player), description(text));
      });
}
