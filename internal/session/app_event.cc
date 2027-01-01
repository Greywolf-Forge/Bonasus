//go:build bts319 && linux && amd64 && cgo

#include "world_bridge.hpp"
#include "CvEventReporter.h"

extern "C" int x5_app_frame_update(void *module,void *base,float seconds,x5_failure *failure) {
    return x5world::run(module,base,failure,[&](const x5world::Session& s) {
        auto &events=s.get<CvEventReporter &(*)()>("_ZN15CvEventReporter11getInstanceEv")();
        s.get<void (*)(CvEventReporter*,float)>("_ZN15CvEventReporter6updateEf")(&events,seconds);
    });
}

extern "C" int x5_app_event_v1(void *module,void *base,int closing,x5_failure *failure) {
    return x5world::run(module,base,failure,[closing](const x5world::Session& s) {
        auto &events=s.get<CvEventReporter &(*)()>("_ZN15CvEventReporter11getInstanceEv")();
        const char *name=nullptr;
        switch(closing){
        case 0:name="_ZN15CvEventReporter4initEv";break;
        case 1:name="_ZN15CvEventReporter6unInitEv";break;
        case 2:name="_ZN15CvEventReporter9gameStartEv";break;
        case 3:
            s.get<void (*)(CvEventReporter*,bool)>("_ZN15CvEventReporter16windowActivationEb")(&events,true);
            return;
        default:throw std::runtime_error("unknown application lifecycle event");
        }
        s.get<void (*)(CvEventReporter*)>(name)(&events);
    });
}
