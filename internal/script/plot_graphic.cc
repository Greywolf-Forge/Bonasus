//go:build bts319 && linux && amd64 && cgo

#include "bridge.h"
#include "../session/world_bridge.hpp"
#include "CyPlot.h"
#include "plot_current.hpp"
#include <pybind11/pybind11.h>
#include <functional>



bool x5_read_current_plot(PyObject *object, void *module, void *base, CvPlot *&out) {
    namespace py = pybind11;
    py::handle item(object);
    if (!py::isinstance<CyPlot>(item)) return false;
    x5abi::SDKScope scope;
    auto *plot = item.cast<CyPlot&>().getPlot();
    if (!plot) throw py::value_error("empty CyPlot for current map");
    x5world::Session s(module, base);
    auto &map = s.get<CvMap&(*)(CvGlobals*)>("_ZN9CvGlobals6getMapEv")(s.gc);
    const int count = s.get<int(*)(const CvMap*)>("_ZNK5CvMap8numPlotsEv")(&map);
    const auto at = s.get<CvPlot*(*)(const CvMap*,int)>("_ZNK5CvMap11plotByIndexEi");
    int first=0, last=count;
    while(first<last) {
        const int mid=first+(last-first)/2;
        if(std::less<const CvPlot*>{}(at(&map,mid),plot)) first=mid+1;
        else last=mid;
    }
    if(first>=count || at(&map,first)!=plot)
        throw py::value_error("CyPlot outside the current map");
    out=plot;
    return true;
}

bool x5_read_gfc_plot(PyObject *object, void *module, void *base, x5_gfc_plot &out) {
    CvPlot* plot=nullptr;
    if(!x5_read_current_plot(object,module,base,plot))return false;
    x5abi::SDKScope scope;
    x5world::Session s(module,base);
    out.x=s.get<int(*)(const CvPlot*)>("_ZNK6CvPlot4getXEv")(plot);
    out.y=s.get<int(*)(const CvPlot*)>("_ZNK6CvPlot4getYEv")(plot);
    const auto point=s.get<NiPoint3(*)(const CvPlot*)>("_ZNK6CvPlot8getPointEv")(plot);
    out.point[0]=point.x; out.point[1]=point.y; out.point[2]=point.z;
    return true;
}
