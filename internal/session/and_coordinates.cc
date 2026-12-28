//go:build bts319 && and1091 && linux && amd64 && cgo

// SPDX-License-Identifier: MIT
#include "coordinates.hpp"
#include "CvPlot.h"
#include "CvUnit.h"

namespace x5world {


CoordinateReaders<CvPlot> plotCoordinates(void *,void *) {
    return {[](const CvPlot *p){return p->getX();}, [](const CvPlot *p){return p->getY();}};
}
CoordinateReaders<CvUnit> unitCoordinates(void *,void *) {
    return {[](const CvUnit *p){return p->getX();}, [](const CvUnit *p){return p->getY();}};
}
}
