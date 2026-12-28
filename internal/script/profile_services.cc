//go:build bts319 && linux && amd64 && cgo

#include "profile_services.h"
#include "../gamecore/environment.hpp"
#include <cstdlib>
#include <cstring>
#include <iterator>
#include <memory>
#include <pybind11/pybind11.h>
#include <stdexcept>
#include <thread>

namespace py = pybind11;

void x5_publish_profile_readers(PyObject *target, PyObject *bootstrap,
                                uintptr_t token) {
  const auto thread = std::this_thread::get_id();
  const auto read = [thread, token, bootstrap](int op,
                                               int64_t index) -> py::object {
    if (std::this_thread::get_id() != thread)
      throw std::runtime_error("profile read off owner thread");
    x5_profile_result result{};
    {
      x5abi::HostCallback host;
      x5_go_profile_read(token, op, index, &result);
    }
    std::unique_ptr<char, decltype(&std::free)> value(result.value, std::free),
        failure(result.failure, std::free);
    if (failure)
      throw std::runtime_error(failure.get());
    switch (result.kind) {
    case X5_PROFILE_NONE:
      return py::none();
    case X5_PROFILE_INTEGER:
      return py::int_(result.n);
    case X5_PROFILE_BOOL:
      return py::bool_(result.n != 0);
    case X5_PROFILE_BYTES:

      if (op == X5_MUSIC_PATH_GET && value &&
          std::memchr(value.get(), 0, static_cast<size_t>(result.n)))
        throw py::value_error("getMusicPath: unsupported PFL narrow text encoding");
      return py::reinterpret_borrow<py::module_>(bootstrap).attr("_NarrowText")(
          py::bytes(value.get() ? value.get() : "",
                    static_cast<size_t>(result.n)));
    case X5_PROFILE_TEXT:
      return py::str(value.get());
    default:
      throw std::runtime_error("invalid profile result");
    }
  };
  auto mod = py::reinterpret_borrow<py::module_>(target);
  auto cls = mod.attr("CyUserProfile");
  auto method = [&](const char *name, int op) {
    cls.attr(name) = py::cpp_function(
        [read, op](py::object) { return read(op, 0); }, py::is_method(cls));
  };
  auto indexed = [&](const char *name, int op) {
    cls.attr(name) = py::cpp_function(
        [read, op](py::object, int64_t i) { return read(op, i); },
        py::is_method(cls));
  };
  auto global = [&](const char *name, int op) {
    mod.attr(name) = py::cpp_function([read, op] { return read(op, 0); });
  };
  const auto change = [thread, token](int op, int index, int value, const std::string &name) {
    if (std::this_thread::get_id() != thread)
      throw std::runtime_error("profile change off owner thread");
    char *failure = nullptr;
    {
      x5abi::HostCallback host;
      x5_go_profile_change(token, op, index, value, const_cast<char*>(name.data()), name.size(), &failure);
    }
    std::unique_ptr<char, decltype(&std::free)> error(failure, std::free);
    if (error) throw std::runtime_error(error.get());
  };
  auto setting = [&](const char* name, int op) {
    cls.attr(name) = py::cpp_function(
        [change,op](py::object, int value) { change(op,0,value,{}); }, py::is_method(cls));
  };
  cls.attr("setUseVoice") = py::cpp_function(
      [change](py::object, bool value) { change(X5_SET_VOICE,0,value,{}); },py::is_method(cls));
  if (py::hasattr(cls,"getResolution")) {
    method("getResolution",X5_RESOLUTION_GET);
    cls.attr("setResolution") = py::cpp_function([read](py::object, py::object value) {
      if (PyBool_Check(value.ptr())) throw py::type_error("resolution ordinal rejects bool");
      auto index = py::reinterpret_steal<py::object>(PyNumber_Index(value.ptr()));
      if (!index) throw py::error_already_set();
      return read(X5_RESOLUTION_SET, index.cast<int32_t>());
    }, py::is_method(cls));
  } else if (py::hasattr(cls,"setResolution")) {
    py::delattr(cls,"setResolution");
  }
  method("getSpeakerConfig", X5_SPEAKER_CURRENT);
  method("getMusicPath", X5_MUSIC_PATH_GET);
  cls.attr("setSpeakerConfig") = py::cpp_function(
      [change,bootstrap](py::object, py::object text) {
        const bool carrier = py::isinstance(text, py::reinterpret_borrow<py::module_>(bootstrap).attr("_NarrowText"));
        if (carrier) text = text.attr("encode")("latin_1");
        const bool narrow = py::isinstance<py::bytes>(text);
        change(X5_SET_SPEAKER, 0, narrow, text.cast<std::string>());
      }, py::is_method(cls));
  method("getMainMenu", X5_MAIN_MENU_GET);
  setting("setMainMenu", X5_MAIN_MENU_SET);
  method("getGraphicsLevel", X5_GRAPHICS_LEVEL_GET);
  setting("setGraphicsLevel", X5_GRAPHICS_LEVEL_SET);
  method("getAntiAliasing", X5_ANTI_ALIASING_GET);
  setting("setAntiAliasing", X5_ANTI_ALIASING_SET);
  method("getRenderQualityLevel", X5_RENDER_QUALITY_GET);
  setting("setRenderQualityLevel", X5_RENDER_QUALITY_SET);
  method("getMovieQualityLevel", X5_MOVIE_QUALITY_GET);
  setting("setMovieQualityLevel", X5_MOVIE_QUALITY_SET);
  method("getGlobeViewRenderLevel", X5_GLOBE_QUALITY_GET);
  setting("setGlobeViewRenderLevel", X5_GLOBE_QUALITY_SET);
  method("getBonasusColonizationWater", X5_BONASUS_WATER_GET);
  setting("setBonasusColonizationWater", X5_BONASUS_WATER_SET);
  method("getBonasusFogOfWarStyle", X5_BONASUS_FOG_GET);
  setting("setBonasusFogOfWarStyle", X5_BONASUS_FOG_SET);
  method("getBonasusVSync", X5_BONASUS_VSYNC_GET);
  setting("setBonasusVSync", X5_BONASUS_VSYNC_SET);
  method("getBonasusFrameLimit", X5_BONASUS_LIMIT_GET);
  setting("setBonasusFrameLimit", X5_BONASUS_LIMIT_SET);
  setting("resetOptions", X5_PROFILE_RESET);
  setting("setCaptureDevice",X5_SET_CAPTURE_DEVICE);
  setting("setPlaybackDevice",X5_SET_PLAYBACK_DEVICE);
  setting("setCaptureVolume",X5_SET_CAPTURE_VOLUME);
  setting("setPlaybackVolume",X5_SET_PLAYBACK_VOLUME);
  method("getCaptureDeviceIndex",X5_VOICE_CAPTURE_DEVICE);
  method("getPlaybackDeviceIndex",X5_VOICE_PLAYBACK_DEVICE);
  method("getCaptureVolume",X5_VOICE_CAPTURE_VOLUME);
  method("getPlaybackVolume",X5_VOICE_PLAYBACK_VOLUME);
  cls.attr("setGraphicOption") = py::cpp_function(
      [change](py::object, int index, bool checked) { change(X5_PROFILE_SET_GRAPHIC, index, checked, {}); }, py::is_method(cls));
  cls.attr("writeToFile") = py::cpp_function(
      [change](py::object, const std::string &name) { change(X5_PROFILE_SAVE, 0, false, name); }, py::is_method(cls));
  const char *channels[] = {"Master", "Music", "SoundEffects", "Speech", "Ambience", "Interface"};
  for (int bus = 0; bus < static_cast<int>(std::size(channels)); ++bus) {
    const std::string label = channels[bus];
    cls.attr(("get" + label + "Volume").c_str()) = py::cpp_function(
        [read, bus](py::object) { return read(X5_PROFILE_VOLUME, bus); }, py::is_method(cls));
    cls.attr(("set" + label + "Volume").c_str()) = py::cpp_function(
        [change, bus](py::object, int value) { change(X5_PROFILE_SET_VOLUME, bus, value, {}); }, py::is_method(cls));
    cls.attr(("is" + label + "NoSound").c_str()) = py::cpp_function(
        [read, bus](py::object) { return read(X5_PROFILE_MUTED, bus); }, py::is_method(cls));
  }

  for (const int bus : {0, 1, 2, 3, 4, 5}) {
    cls.attr((std::string("set") + channels[bus] + "NoSound").c_str()) = py::cpp_function(
        [change, bus](py::object, bool checked) { change(X5_PROFILE_MUTE, bus, checked, {}); }, py::is_method(cls));
  }
  method("loadProfileFileNames", X5_LIST_LOAD);
  method("getNumProfileFiles", X5_LIST_COUNT);
  method("useVoice", X5_EFFECTIVE_VOICE);
  method("wasClockJustTurnedOn", X5_CLOCK_LATCH);
  indexed("setClockJustTurnedOn", X5_CLOCK_LATCH_SET);
  method("getGrid", X5_PROFILE_GRID);
  method("getYields", X5_PROFILE_YIELDS);
  method("getMap", X5_PROFILE_MAP);
  method("getScores", X5_PROFILE_SCORES);
  method("isClockOn", X5_CLOCK_GET);
  indexed("setClockOn", X5_CLOCK_SET);
  method("is24Hours", X5_HOURS24_GET);
  indexed("set24Hours", X5_HOURS24_SET);
  indexed("getProfileFileName", X5_LIST_NAME);
  indexed("getPlayerOption", X5_PROFILE_PLAYER_OPTION);
  indexed("getGraphicOption", X5_PROFILE_GRAPHIC_OPTION);
  indexed("getSpeakerConfigFromList", X5_SPEAKER_NAME);
  mod.attr("setNoIntroMovie") = py::cpp_function([read](bool skip) { read(X5_APP_SET_NO_INTRO, skip); });
  global("getClockText", X5_CLOCK_TEXT);
  global("getAlarmHourLeft", X5_ALARM_HOURS);
  global("getAlarmMinLeft", X5_ALARM_MINUTES);
  global("isAlarmOn", X5_ALARM_ENABLED);
  mod.attr("toggleAlarm") = py::cpp_function([change](bool on, int hours, int minutes) {
    if (on) {
      change(X5_ALARM_ARM, hours, minutes, {});
    } else {
      change(X5_ALARM_CLEAR, 0, 0, {});
    }
  });
}
