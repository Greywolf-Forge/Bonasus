//go:build milesaudio && ((pulse && linux) || (windows && bink)) && amd64 && cgo

#include "spatial_room.h"
#include "audio/driver_room_return.hpp"
#include <cstdio>
#include <cstring>
#include <memory>
using x3::audio::native_detail::DriverRoomReturn;
using x3::audio::native_detail::RoomParameters;

namespace {
struct Room {
    RoomParameters parameters;
    DriverRoomReturn reverb;
    std::vector<DriverRoomReturn::Stereo> scratch;
    Room(RoomParameters p, uint32_t rate, size_t quantum, uint64_t now):
        parameters(p),reverb(p,rate,rate,quantum,now),scratch(quantum) {}
};
}
void *x5_room_new(int preset,uint32_t rate,size_t quantum,uint64_t now,char *error,size_t length){
    try {
        auto p=x3::audio::native_detail::software_room_preset(preset);
        if(!p)throw std::invalid_argument("unavailable audio environment preset");
        return new Room(*p,rate,quantum,now);
    } catch(const std::exception &e){std::snprintf(error,length,"%s",e.what());return nullptr;}
}
void x5_room_delete(void *p){delete static_cast<Room*>(p);}
void x5_room_start(void *p,float wet,uint64_t now){static_cast<Room*>(p)->reverb.start_sample(wet,now);}
int x5_room_begin(void *p,size_t n,uint64_t now){
    try {static_cast<Room*>(p)->reverb.begin_block(n,now);return 1;}catch(...){return 0;}
}
int x5_room_send(void *p,const float *pcm,size_t n,float gain,float wet,float scale,uint64_t now){
    try {
        auto &s=*static_cast<Room*>(p);
        if(n>s.scratch.size())return 0;
        auto wave=std::span(s.scratch).first(n);
        std::memcpy(wave.data(),pcm,wave.size_bytes());
        s.reverb.mix_send(wave,gain*wet*s.parameters.send,wet,scale,now);return 1;
    }catch(...){return 0;}
}
int x5_room_finish(void *p,float *dst,size_t n,int fractional){
    try {
        auto &s=*static_cast<Room*>(p);
        if(n>s.scratch.size())return -1;
        auto wet=std::span(s.scratch).first(n);
        std::fill(wet.begin(),wet.end(),DriverRoomReturn::Stereo{});
        s.reverb.finish_block(wet);
        for(size_t i=0;i<n;++i)for(size_t c=0;c<2;++c) {
            const auto q=std::nearbyint(double(wet[i][c])*67108864.0);
            if(q==0)continue;
            const auto sum=64.0*std::trunc(double(dst[2*i+c])*1048575.0)+q;
            if(fractional)dst[2*i+c]=static_cast<float>(std::clamp(sum/67108864.0,-1.0,1.0));
            else {
                const double word=std::clamp(std::floor(sum/2048.0),-32768.0,32767.0);
                dst[2*i+c]=word==0?0.0f:static_cast<float>((word*32.0+std::copysign(.5,word))/1048575.0);
            }
        }
        return s.reverb.active();
    }catch(...){return -1;}
}
