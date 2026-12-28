#pragma once
#include "info_bridge.hpp"

class CvPlot;
class CvUnit;

namespace x5world {


template<class T> struct CoordinateReaders {
    using Get = int (*)(const T *);
    Get x, y;
};
#ifdef X5_AND1091
CoordinateReaders<CvPlot> plotCoordinates(void *,void *);
CoordinateReaders<CvUnit> unitCoordinates(void *,void *);
#else
inline CoordinateReaders<CvPlot> plotCoordinates(void *module, void *base) {
    using Get = CoordinateReaders<CvPlot>::Get;
    return {x5info::symbol<Get>(module, base, "_ZNK6CvPlot4getXEv"),
            x5info::symbol<Get>(module, base, "_ZNK6CvPlot4getYEv")};
}
inline CoordinateReaders<CvUnit> unitCoordinates(void *module, void *base) {
    using Get = CoordinateReaders<CvUnit>::Get;
    return {x5info::symbol<Get>(module, base, "_ZNK6CvUnit4getXEv"),
            x5info::symbol<Get>(module, base, "_ZNK6CvUnit4getYEv")};
}
#endif
}
