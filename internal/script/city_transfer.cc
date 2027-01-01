//go:build bts319 && linux && amd64 && cgo

#include "bridge.h"
#include "../session/world_bridge.hpp"
#include "CyCity.h"
#include <pybind11/pybind11.h>
#include <type_traits>
#include <vector>

namespace py = pybind11;
namespace {


static_assert(std::is_trivially_copy_assignable_v<CyCity>);

template<class F> int checked(x5_python_failure *failure, F f) noexcept {
    try {
        if (!PyGILState_Check()) throw std::runtime_error("city event outside interpreter owner");
        x5abi::SDKScope scope;
        f();
        return 1;
    } catch (const std::exception& e) {
        std::snprintf(failure->message, sizeof(failure->message), "%s", e.what());
    } catch (...) {
        std::snprintf(failure->message, sizeof(failure->message), "unknown city handle failure");
    }
    return 0;
}

template<class City>
CvCity *target(City& city) {


    if constexpr (std::is_default_constructible_v<City>) return city.getCity();
    else return city.x5CityTarget();
}

template<class City>
void detach(const py::type& type, const std::vector<py::object>& wrappers) {
    if constexpr (std::is_default_constructible_v<City>) {
        const auto empty = type();
        auto& none = empty.cast<City&>();
        if (none.getCity() != nullptr) throw py::value_error("default CyCity must be empty");
        for (auto& obj : wrappers) obj.cast<City&>() = none;
    } else {
        for (auto& obj : wrappers) obj.cast<City&>().x5DetachCity();
    }
}

CyCity& live(py::handle object) {
    auto& wrapper = object.cast<CyCity&>();
    if (!target(wrapper)) throw py::value_error("empty city in SDK ownership event");
    return wrapper;
}
}

extern "C" int x5_python_city_event_v1(void *module, void *base, void *args,
                                       x5_city_event *out, x5_python_failure *failure) {
    *out = {};
    return checked(failure, [&] {
        auto *outer = static_cast<PyObject*>(args);
        if (!outer || !PyTuple_Check(outer) || PyTuple_GET_SIZE(outer) != 1) return;
        auto *event = PyTuple_GET_ITEM(outer, 0);
        if (!PyTuple_Check(event) || PyTuple_GET_SIZE(event) == 0) return;
        auto *tag = PyTuple_GET_ITEM(event, 0);
        if (!PyUnicode_Check(tag) && !PyBytes_Check(tag)) return;
        const auto key = py::handle(tag).cast<std::string>();
        if (key == "cityLost") out->event = X5_CITY_LOST;
        else if (key == "cityAcquired") out->event = X5_CITY_ACQUIRED;
        else if (key == "cityBuilt") out->event = X5_CITY_FOUNDED;
        else {
            if (key == "BeginGameTurn" || key == "GameStart" || key == "GameEnd" ||
                key == "OnLoad" || key == "OnUnInit") out->event = X5_CITY_RESET;
            return;
        }
        const int index = out->event == X5_CITY_ACQUIRED ? 3 : 1;
        if (PyTuple_GET_SIZE(event) <= index) throw py::value_error("incomplete SDK city event");
        auto *item = PyTuple_GET_ITEM(event, index);
        const auto *city = live(py::handle(item)).getCity();
        x5world::Session sdk(module, base);
        out->x = sdk.get<int(*)(const CvCity*)>("_ZNK6CvCity4getXEv")(city);
        out->y = sdk.get<int(*)(const CvCity*)>("_ZNK6CvCity4getYEv")(city);
        out->owner = sdk.get<PlayerTypes(*)(const CvCity*)>("_ZNK6CvCity8getOwnerEv")(city);
        if (out->event == X5_CITY_ACQUIRED) {
            out->previous = py::handle(PyTuple_GET_ITEM(event, 1)).cast<int>();
            const auto next = py::handle(PyTuple_GET_ITEM(event, 2)).cast<int>();
            if (next != out->owner) {
                if (out->previous != out->owner)
                    throw py::value_error("cityAcquired owner differs from both parties");


                out->event = X5_CITY_NO_EVENT;
            }
        }
        out->city = item;
    });
}

extern "C" int x5_python_city_detach_v1(void *city, void **out, x5_python_failure *failure) {
    *out = nullptr;
    return checked(failure, [&] {
        const auto *retiring = live(py::handle(static_cast<PyObject*>(city))).getCity();
        const auto type = py::type::of<CyCity>();
        std::vector<py::object> wrappers;



        for (auto [address, instance] : py::detail::get_internals().registered_instances) {
            auto *obj = reinterpret_cast<PyObject*>(instance);
            if (!PyObject_TypeCheck(obj, reinterpret_cast<PyTypeObject*>(type.ptr()))) continue;
            auto& handle = py::handle(obj).cast<CyCity&>();
            if (address == &handle && target(handle) == retiring)
                wrappers.push_back(py::reinterpret_borrow<py::object>(obj));
        }
        if (wrappers.empty()) return;
        detach<CyCity>(type, wrappers);
        py::list refs;
        for (auto& obj : wrappers) refs.append(py::weakref(obj));
        *out = refs.release().ptr();
    });
}

extern "C" int x5_python_city_attach_v1(void *city, void *refs, x5_python_failure *failure) {
    return checked(failure, [&] {
        const auto& current = live(py::handle(static_cast<PyObject*>(city)));
        for (auto ref : py::reinterpret_borrow<py::list>(static_cast<PyObject*>(refs))) {
            auto obj = ref();
            if (obj.is_none()) continue;
            auto& wrapper = obj.cast<CyCity&>();
            if (target(wrapper) != nullptr) throw py::value_error("retired CyCity already has an owner");
            wrapper = current;
        }
    });
}
