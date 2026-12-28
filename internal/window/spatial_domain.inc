// SPDX-License-Identifier: MIT


#include "spatial_domain.h"
#include <initializer_list>
namespace {
constexpr const char *source_display_uniform = "x5_source_display_domain";
constexpr const char *source_display_target_meta = "x5_source_display_domain_v1";
constexpr const char *source_display_adapter_meta = "x5_source_display_adapter_v1";
constexpr const char *source_display_profile_meta = "x5_source_display_profile_v1";
void source_display_unorm8_capability(x5_window &w,void *target);
bool source_display_group_profile(x5_window &,void *,int *);
bool source_display_group_instance(x5_window &,void *,void *,bool,int * = nullptr);

void source_display_string(x5_window &w,x5_window::Value &v,const char *text) {
    x5_scene_arg a{};a.kind=X5_SCENE_TEXT;a.text=text;a.length=std::strlen(text);arg(w,v,a);
}
void source_display_bool(x5_window &w,x5_window::Value &v,bool enabled) {
    x5_scene_arg a{};a.kind=X5_SCENE_BOOL;a.number=enabled ? 1 : 0;arg(w,v,a);
}
bool source_display_boolean(x5_window &w,x5_window::Value &v) {
    require(w.type(v.data)==GDEXTENSION_VARIANT_TYPE_BOOL,"source display operand is not boolean");
    return w.boolean(v.data);
}
bool source_display_get_bool(x5_window &w,void *object,const char *method) {
    x5_window::Value result(w);w.run(object,method,nullptr,0,result);
    return source_display_boolean(w,result);
}
void *source_display_nullable_object(x5_window &w,x5_window::Value &v) {
    if(w.type(v.data)==GDEXTENSION_VARIANT_TYPE_NIL)return nullptr;
    require(w.type(v.data)==GDEXTENSION_VARIANT_TYPE_OBJECT,"source display operand is not an object");
    void *result=nullptr;
    w.as_object_ptr(&result,v.data);
    return result;
}
void *source_display_object(x5_window &w,void *object,const char *method) {
    x5_window::Value result(w);w.run(object,method,nullptr,0,result);
    return as_object(w,result);
}



bool source_display_read_meta(x5_window &w,void *object,const char *name,x5_window::Value &value) {
    const auto key = bridge_field_key(w, name);
    const GDExtensionConstVariantPtr args[]{key,key};
    w.run(object,"get_meta",args,2,value);
    if(w.type(value.data)!=GDEXTENSION_VARIANT_TYPE_STRING) return true;
    x5_window::Value has(w);
    w.run(object,"has_meta",args,1,has);
    return source_display_boolean(w,has);
}
bool source_display_meta(x5_window &w,void *object,const char *name,const char *owner=nullptr) {
    x5_window::Value value(w);
    if(!source_display_read_meta(w,object,name,value)) {
        if (owner) throw std::runtime_error(std::string(owner)+" lost its "+name+" metadata");
        return false;
    }
    return source_display_boolean(w,value);
}
void source_display_set_meta(x5_window &w,void *object,const char *name,bool enabled) {
    x5_window::Value key(w),value(w),result(w);
    source_display_string(w,key,name);source_display_bool(w,value,enabled);
    const GDExtensionConstVariantPtr args[]{key.data,value.data};
    w.run(object,"set_meta",args,2,result);
}
bool source_display_has_meta(x5_window &w,void *object,const char *name) {
    x5_window::Value has(w);
    const GDExtensionConstVariantPtr args[]{bridge_field_key(w,name)};
    w.run(object,"has_meta",args,1,has);
    return source_display_boolean(w,has);
}
bool source_display_profile_valid(int profile) {
    return profile>=X5_SOURCE_DISPLAY_PROFILE_DEFAULT &&
           profile<=X5_SOURCE_DISPLAY_PROFILE_MIX_TYPED_ADD;
}
bool source_display_profile_requires_unorm(int profile) {
    return profile==X5_SOURCE_DISPLAY_PROFILE_MIX_SRC_ALPHA_ADD ||
           profile==X5_SOURCE_DISPLAY_PROFILE_MIX_TYPED_ADD;
}
int source_display_profile(x5_window &w,void *target) {
    require(target,"missing source display profile target");
    x5_window::Value value(w);
    if(!source_display_read_meta(w,target,source_display_profile_meta,value))
        return source_display_meta(w,target,source_display_target_meta) ?
               X5_SOURCE_DISPLAY_PROFILE_MIX : X5_SOURCE_DISPLAY_PROFILE_DEFAULT;
    require(w.type(value.data)==GDEXTENSION_VARIANT_TYPE_INT,"source display profile is not an integer");
    const int64_t profile=int_result(w,value);
    require(profile>=X5_SOURCE_DISPLAY_PROFILE_DEFAULT &&
            profile<=X5_SOURCE_DISPLAY_PROFILE_MIX_TYPED_ADD,"unknown source display target profile");
    return static_cast<int>(profile);
}
void source_display_set_profile(x5_window &w,void *target,int profile) {
    x5_window::Value key(w),value(w),result(w);source_display_string(w,key,source_display_profile_meta);
    int64_t number=profile;w.integer(value.data,&number);value.live=true;
    const GDExtensionConstVariantPtr args[]{key.data,value.data};
    w.run(target,"set_meta",args,2,result);
}
void source_display_empty_ref(x5_window &w,void *object,const char *getter) {
    x5_window::Value value(w);w.run(object,getter,nullptr,0,value);
    if(source_display_nullable_object(w,value))
        throw std::runtime_error(std::string("source display target requires empty ")+getter);
}
void source_display_pipeline(x5_window &w,void *viewport) {
    require(w.rendering_backend==X5_RENDERER_FORWARD_PLUS,
            "source display target requires the observed Forward+ device");

    void *parent=source_display_object(w,viewport,"get_parent");
    void *destination=source_display_object(w,parent,"get_viewport");
    require(destination!=viewport && !source_display_get_bool(w,destination,"is_using_hdr_2d"),
            "source display target requires an existing SDR Canvas receiver");
    void *window=source_display_object(w,viewport,"get_window");
    require(!source_display_get_bool(w,window,"is_using_hdr_2d"),
            "source display target requires the unchanged SDR root");
    x5_window::Value id(w),hdr(w);
    w.run(window,"get_window_id",nullptr,0,id);
    require(w.type(id.data)==GDEXTENSION_VARIANT_TYPE_INT,"source display target has no native Window ID");
    const GDExtensionConstVariantPtr output[]{id.data};
    w.run(w.service("DisplayServer"),"window_is_hdr_output_enabled",output,1,hdr);
    require(!source_display_boolean(w,hdr),"source display target does not qualify HDR display output");
    require(!source_display_get_bool(w,viewport,"is_using_debanding"),
            "source display target does not qualify debanding");
    void *world=source_display_object(w,viewport,"find_world_3d");
    source_display_empty_ref(w,world,"get_environment");
    source_display_empty_ref(w,world,"get_fallback_environment");
    source_display_empty_ref(w,world,"get_camera_attributes");
    x5_window::Value camera(w);w.run(viewport,"get_camera_3d",nullptr,0,camera);
    if(void *actual=source_display_nullable_object(w,camera)) {
        source_display_empty_ref(w,actual,"get_environment");
        source_display_empty_ref(w,actual,"get_attributes");
        source_display_empty_ref(w,actual,"get_compositor");
    }
}
void source_display_validate_target(x5_window &w,void *viewport,bool expected) {
    int group_profile = 0;
    if (source_display_group_profile(w,viewport,&group_profile)) {
        require((group_profile != X5_SOURCE_DISPLAY_PROFILE_DEFAULT) == expected, "image group domain changed");
        return;
    }
    require(viewport,"missing source display target");
    require(source_display_meta(w,viewport,source_display_target_meta,"display viewport")==expected,
            "source display target changed its owning domain");
    require(source_display_get_bool(w,viewport,"is_using_hdr_2d")==expected,
            "source display target/output HDR pair changed");
    if(expected)source_display_pipeline(w,viewport);
}
void source_display_borrow_target(x5_window &w,void *target) {
    if (source_display_group_profile(w,target,nullptr)) return;
    require(target,"missing declared source display target");
    x5_window::Value name(w),is_viewport(w);
    source_display_string(w,name,"Viewport");
    const GDExtensionConstVariantPtr args[]{name.data};
    w.run(target,"is_class",args,1,is_viewport);
    require(source_display_boolean(w,is_viewport),"declared source display target is not a Viewport");


    if(!source_display_get_bool(w,target,"is_using_own_world_3d")) {
        x5_window::Value world(w);w.run(target,"get_world_3d",nullptr,0,world);
        require(source_display_nullable_object(w,world),"declared source display target has no owned or explicit World3D");
    }
    source_display_object(w,target,"find_world_3d");
}
bool source_display_borrow_domain(x5_window &w,void *target) {
    source_display_borrow_target(w,target);
    const bool domain=source_display_meta(w,target,source_display_target_meta,"borrowed display target");
    source_display_validate_target(w,target,domain);
    return domain;
}
void source_display_validate_profile(x5_window &w,void *target,int expected) {
    require(target && source_display_profile_valid(expected),"invalid source display target profile");


    auto &output = w.world_output;
    if (output.active && output.viewport == target) {
        require(output.profile == expected, "source display target changed its owning profile");
        return;
    }


    int observed = 0;
    if (source_display_group_profile(w,target,&observed)) {
        require(observed==expected,"image group profile changed");
        return;
    }
    require(source_display_profile(w,target)==expected,"source display target changed its owning profile");


    source_display_validate_target(w,target,expected!=X5_SOURCE_DISPLAY_PROFILE_DEFAULT);
    if(source_display_profile_requires_unorm(expected))
        source_display_unorm8_capability(w,target);
    if (output.active && !output.viewport) output = {true, target, expected};
}


bool source_display_has_world_borrow(x5_window &w,void *target) {
    return w.world_output.active && w.world_output.borrowed && w.world_output.viewport == target;
}
int source_display_borrow_profile(x5_window &w,void *target) {
    if (source_display_has_world_borrow(w,target)) return w.world_output.profile;
    int observed = 0;
    if (source_display_group_profile(w,target,&observed)) return observed;
    source_display_borrow_target(w,target);
    const int profile=source_display_profile(w,target);
    source_display_validate_profile(w,target,profile);
    if (w.world_output.active && w.world_output.viewport == target)
        w.world_output.borrowed = true;
    return profile;
}
int source_display_instance_profile(x5_window &w,void *instance,void *target=nullptr,bool pending=true) {
    require(instance,"missing source display material instance");
    if(target) {
        int observed = 0;
        if (!source_display_has_world_borrow(w,target) &&
            source_display_group_instance(w,instance,target,pending,&observed)) return observed;
        const int profile=source_display_borrow_profile(w,target);
        x5_window::Value value(w);w.run(instance,"get_viewport",nullptr,0,value);
        void *actual=source_display_nullable_object(w,value);
        if(pending && !actual)
            require(!source_display_get_bool(w,instance,"is_inside_tree"),"live source display instance lost its Viewport");
        else require(actual==target,"source display instance changed its declared Viewport");
        return profile;
    }
    void *viewport=source_display_object(w,instance,"get_viewport");
    const int profile=source_display_profile(w,viewport);
    if(profile!=X5_SOURCE_DISPLAY_PROFILE_DEFAULT)
        source_display_validate_profile(w,viewport,profile);
    return profile;
}
bool source_display_instance_domain(x5_window &w,void *instance,void *target=nullptr,bool pending=true) {
    require(instance,"missing source display material instance");
    if(target) {
        const bool domain=source_display_borrow_domain(w,target);
        if (source_display_group_instance(w,instance,target,pending)) return domain;
        x5_window::Value value(w);w.run(instance,"get_viewport",nullptr,0,value);
        void *actual=source_display_nullable_object(w,value);
        if(pending && !actual) {
            require(!source_display_get_bool(w,instance,"is_inside_tree"),
                    "live source display instance lost its Viewport");
        } else {
            require(actual==target,"source display instance changed its declared Viewport");
        }
        return domain;
    }


    void *viewport=source_display_object(w,instance,"get_viewport");
    bool domain=source_display_meta(w,viewport,source_display_target_meta);
    if(domain)source_display_validate_target(w,viewport,true);
    return domain;
}
}

extern "C" int x5_source_display_target_configure(x5_window *w,void *viewport,int enabled,x5_win_error *e) {
    return attempt(e,[&] {
        require(w && viewport && (enabled==0 || enabled==1),"invalid source display target owner");
        require(!source_display_profile_requires_unorm(source_display_profile(*w,viewport)),
                "live source display ADD profile cannot be changed by the legacy selector");
        if(enabled)source_display_pipeline(*w,viewport);
        x5_window::Value value(*w),result(*w);source_display_bool(*w,value,enabled!=0);
        const GDExtensionConstVariantPtr args[]{value.data};
        w->run(viewport,"set_use_hdr_2d",args,1,result);
        source_display_set_meta(*w,viewport,source_display_target_meta,enabled!=0);
        source_display_set_profile(*w,viewport,enabled ? X5_SOURCE_DISPLAY_PROFILE_MIX : X5_SOURCE_DISPLAY_PROFILE_DEFAULT);
        source_display_validate_target(*w,viewport,enabled!=0);
    });
}
extern "C" int x5_source_display_target_validate(x5_window *w,void *viewport,int expected,x5_win_error *e) {
    return attempt(e,[&] {
        require(w && (expected==0 || expected==1),"invalid source display target expectation");
        source_display_validate_target(*w,viewport,expected!=0);
    });
}




extern "C" int x5_source_display_target_borrow(x5_window *w,void *target,uint64_t *identity,int *domain,x5_win_error *e) {
    return attempt(e,[&] {
        require(w && identity && domain,"missing source display target borrow output");
        *domain=source_display_borrow_domain(*w,target) ? 1 : 0;
        x5_window::Value id(*w);w->run(target,"get_instance_id",nullptr,0,id);
        const int64_t actual=int_result(*w,id);
        require(actual>0,"declared source display target has no live ObjectDB identity");
        *identity=static_cast<uint64_t>(actual);
    });
}
extern "C" int x5_source_display_instance_validate(x5_window *w,void *instance,void *target,int expected,int pending,x5_win_error *e) {
    return attempt(e,[&] {
        require(w && target && (expected==0 || expected==1) && (pending==0 || pending==1),
                "invalid source display instance borrow validation");
        require(source_display_instance_domain(*w,instance,target,pending!=0)==(expected!=0),
                "source display target changed its borrowed domain");
    });
}

extern "C" int x5_source_display_target_validate_profile(x5_window *w,void *target,int expected,x5_win_error *e) {
    return attempt(e,[&] {
        require(w,"missing source display profile owner");
        source_display_validate_profile(*w,target,expected);
    });
}
extern "C" int x5_source_display_target_borrow_profile(x5_window *w,void *target,uint64_t *identity,int *profile,x5_win_error *e) {
    return attempt(e,[&] {
        require(w && target && identity && profile,"missing source display profile borrow output");
        *profile=source_display_borrow_profile(*w,target);


        const auto actual=w->object_id(target);
        require(actual>0 && actual<=INT64_MAX && w->object_for_id(actual)==target,
                "declared source display target has no live ObjectDB identity");
        *identity=actual;
    });
}
extern "C" int x5_source_display_instance_validate_profile(x5_window *w,void *instance,void *target,int expected,int pending,x5_win_error *e) {
    return attempt(e,[&] {
        require(w && target && source_display_profile_valid(expected) && (pending==0 || pending==1),
                "invalid source display instance profile validation");
        require(source_display_instance_profile(*w,instance,target,pending!=0)==expected,
                "source display target changed its borrowed profile");
    });
}



namespace {
void source_display_unorm8_capability(x5_window &w,void *target) {
    int group_profile = 0;
    if (source_display_group_profile(w,target,&group_profile)) {
        require(source_display_profile_requires_unorm(group_profile), "image group has no UNORM8 output pair");
        return;
    }
    require(target && w.rendering_backend==X5_RENDERER_FORWARD_PLUS,
            "source-display UNORM8 requires the observed Forward+ target");
    x5_window::Value name(w),is_viewport(w);
    source_display_string(w,name,"Viewport");
    const GDExtensionConstVariantPtr type_args[]{name.data};
    w.run(target,"is_class",type_args,1,is_viewport);
    require(source_display_boolean(w,is_viewport),"source-display UNORM8 target is not a Viewport");
    require(source_display_meta(w,target,source_display_target_meta,"UNORM output"),
            "source-display UNORM8 requires the paired target domain");
    require(source_display_get_bool(w,target,"is_using_hdr_2d"),
            "source-display UNORM8 target lost its HDR output pair");
    for(const char *method:{"set_source_display_unorm8","is_source_display_unorm8_effective"}) {
        x5_window::Value method_name(w),found(w);
        source_display_string(w,method_name,method);
        const GDExtensionConstVariantPtr args[]{method_name.data};
        w.run(target,"has_method",args,1,found);
        require(source_display_boolean(w,found),"provider does not expose source-display UNORM8");
    }
}
}


extern "C" int x5_source_display_target_configure_profile(x5_window *w,void *viewport,int profile,x5_win_error *e) {
    if(profile==X5_SOURCE_DISPLAY_PROFILE_DEFAULT || profile==X5_SOURCE_DISPLAY_PROFILE_MIX)
        return x5_source_display_target_configure(w,viewport,profile!=X5_SOURCE_DISPLAY_PROFILE_DEFAULT,e);
    return attempt(e,[&] {
        require(w && viewport && source_display_profile_requires_unorm(profile),
                "invalid source display ADD target profile");
        const bool configured=source_display_has_meta(*w,viewport,source_display_profile_meta) ||
                              source_display_has_meta(*w,viewport,source_display_target_meta);
        require(!configured || source_display_profile(*w,viewport)==profile,
                "source display ADD profile must be selected before target publication");
        source_display_pipeline(*w,viewport);
        x5_window::Value value(*w),result(*w);source_display_bool(*w,value,true);
        const GDExtensionConstVariantPtr args[]{value.data};
        w->run(viewport,"set_use_hdr_2d",args,1,result);
        source_display_set_meta(*w,viewport,source_display_target_meta,true);
        source_display_validate_target(*w,viewport,true);
        source_display_unorm8_capability(*w,viewport);

        w->run(viewport,"set_source_display_unorm8",args,1,result);
        source_display_set_profile(*w,viewport,profile);
        source_display_validate_profile(*w,viewport,profile);
    });
}

extern "C" int x5_source_display_target_request_unorm8(x5_window *w,void *target,int enabled,x5_win_error *e) {
    return attempt(e,[&] {
        require(w && target && (enabled==0 || enabled==1),"invalid source-display UNORM8 request");
        require(enabled || !source_display_profile_requires_unorm(source_display_profile(*w,target)),
                "live source display ADD profile requires UNORM until target retirement");
        source_display_unorm8_capability(*w,target);


        if(enabled)require(source_display_borrow_domain(*w,target),"source-display UNORM8 requires a paired target");
        x5_window::Value value(*w),result(*w);source_display_bool(*w,value,enabled!=0);
        const GDExtensionConstVariantPtr args[]{value.data};
        w->run(target,"set_source_display_unorm8",args,1,result);
    });
}
extern "C" int x5_source_display_target_unorm8_effective(x5_window *w,void *target,int *effective,x5_win_error *e) {
    return attempt(e,[&] {
        require(w && target && effective,"invalid source-display UNORM8 query");
        source_display_unorm8_capability(*w,target);
        *effective=source_display_get_bool(*w,target,"is_source_display_unorm8_effective") ? 1 : 0;
    });
}

namespace {
struct source_display_token { std::string text;size_t begin; };
bool source_display_word(char c) {
    return (c>='a'&&c<='z')||(c>='A'&&c<='Z')||(c>='0'&&c<='9')||c=='_';
}


bool source_display_tokens(const std::string &code,std::vector<source_display_token> &out) {
    for(size_t i=0;i<code.size();) {
        char c=code[i];
        if(c==' '||c=='\t'||c=='\n'||c=='\r'||c=='\f'){++i;continue;}
        if(c=='#'||c=='"'||c=='\'')return false;
        if(c=='/'&&i+1<code.size()&&code[i+1]=='/') {
            auto end=code.find('\n',i+2);i=end==std::string::npos ? code.size() : end;continue;
        }
        if(c=='/'&&i+1<code.size()&&code[i+1]=='*') {
            auto end=code.find("*/",i+2);if(end==std::string::npos)return false;i=end+2;continue;
        }
        size_t begin=i++;
        if(source_display_word(c))while(i<code.size()&&source_display_word(code[i]))++i;
        out.push_back({code.substr(begin,i-begin),begin});
    }
    return true;
}
bool source_display_match(const std::vector<source_display_token> &tokens,size_t at,
                          std::initializer_list<const char*> pattern) {
    if(at>tokens.size()||pattern.size()>tokens.size()-at)return false;
    for(const char *word:pattern)if(tokens[at++].text!=word)return false;
    return true;
}
source_display_code source_display_compile_code(const std::string &code) {
    source_display_code result{code,false};
    std::vector<source_display_token> t;
    if(!source_display_tokens(code,t)||!source_display_match(t,0,{"shader_type","spatial",";"}))
        return result;
    size_t fragment=t.size(),close=t.size();
    size_t fragment_names=0,display_calls=0,uniforms=0;
    int depth=0;
    bool unshaded=false,mode_seen=false,mix=true;
    for(size_t i=0;i<t.size();++i) {
        const auto &word=t[i].text;
        if(word=="fragment")++fragment_names;
        if(word=="uniform"&&source_display_match(t,i,{"uniform","bool",
                "x5_source_display_domain","=","false",";"}))++uniforms;
        if(depth==0&&word=="render_mode") {
            if(mode_seen)return result;
            mode_seen=true;
            size_t end=i+1;
            for(;end<t.size()&&t[end].text!=";";++end) {
                const auto &mode=t[end].text;
                if(mode=="unshaded")unshaded=true;
                if(mode.compare(0,6,"blend_")==0&&mode!="blend_mix")mix=false;
                if(mode=="alpha_to_coverage"||mode=="alpha_to_coverage_and_one")mix=false;
            }
            if(end==t.size())return result;
        }
        if(depth==0&&source_display_match(t,i,{"void","fragment","(",")","{"})) {
            if(fragment!=t.size())return result;
            fragment=i;
        }
        if(word=="{")++depth;
        else if(word=="}") {
            if(depth<=0)return result;
            --depth;
            if(fragment!=t.size()&&i>fragment&&depth==0&&close==t.size())close=i;
        }
    }
    if(depth!=0||fragment_names!=1||fragment==t.size()||close==t.size()||
            !mode_seen||!unshaded||!mix)return result;
    bool direct_albedo=false,early_return=false;
    for(size_t i=fragment+5;i<close;++i) {
        if(t[i].text=="return")early_return=true;
        if(source_display_match(t,i,{"ALBEDO","="}))direct_albedo=true;
        if(source_display_match(t,i,{"display_rgb","("}))++display_calls;
    }
    if(!direct_albedo||early_return)return result;
    for(const auto &token:t) {
        const auto &word=token.text;
        if(word=="EMISSION"||word=="LIGHT"||word=="DIFFUSE_LIGHT"||
                word=="SPECULAR_LIGHT"||word=="FOG"||word=="RADIANCE"||
                word=="IRRADIANCE"||word=="PREMUL_ALPHA_FACTOR"||
                word=="hint_screen_texture"||word=="hint_depth_texture"||
                word=="hint_normal_roughness_texture"||word=="ALPHA_ANTIALIASING_EDGE"||
                word=="ALPHA_TEXTURE_COORDINATE")return result;
    }


    bool display_definition=false,display_identity=false;
    for(size_t i=0;i<t.size();++i) {
        if(source_display_match(t,i,{"vec3","display_rgb","(","vec3","rgb",")","{"}))
            display_definition=true;
        if(source_display_match(t,i,{"if","(","x5_source_display_domain",")","{","return","y",";","}"}))
            display_identity=true;
    }
    if(uniforms==1&&display_definition&&display_identity&&display_calls!=0) {
        result.adapted=true;return result;
    }
    for(const auto &token:t) {
        const auto &word=token.text;
        if(word=="x5_source_display_domain"||word=="x5_source_display_encode"||
                word=="display_rgb")return result;
    }



    const std::string prefix=R"X5(
uniform bool x5_source_display_domain = false;
vec3 x5_source_display_encode(vec3 color) {
    const vec3 a=vec3(0.055);
    return mix((vec3(1.0)+a)*pow(color,vec3(1.0/2.4))-a,
               12.92*color,lessThan(color,vec3(0.0031308)));
}
)X5";
    const std::string tail="\nif (x5_source_display_domain) { ALBEDO=x5_source_display_encode(ALBEDO); }\n";
    result.code=code.substr(0,t[fragment].begin)+prefix+
        code.substr(t[fragment].begin,t[close].begin-t[fragment].begin)+
        tail+code.substr(t[close].begin);
    result.adapted=true;
    return result;
}

void source_display_material_shader(x5_window &w,void *material,x5_window::Value &shader) {
    require(material && &shader.owner==&w,"source display material lost its Shader/Window lease");
    require(source_display_object(w,material,"get_shader")==as_object(w,shader),
            "source display material changed its actual leased Shader");
}
void source_display_shader_code(x5_window &w,x5_window::Value &shader,const x5_window::SpatialShader &entry) {
    auto expected=entry.text.lock();
    require(expected && &expected->owner==&w,"leased Shader lost its source String");
    x5_window::Value value(w), equal(w);
    w.run(as_object(w,shader),"get_code",nullptr,0,value);
    require(w.type(value.data)==GDEXTENSION_VARIANT_TYPE_STRING,"leased Shader code is not a string");
    GDExtensionBool valid{};
    w.evaluate(GDEXTENSION_VARIANT_OP_EQUAL,value.data,expected->data,equal.data,&valid);
    equal.live=true;
    require(valid && source_display_boolean(w,equal),"leased Shader code changed");
}
enum class SpatialBinding { Initial, Rebind, Retained };


bool source_display_material(x5_window &w,void *material,x5_window::Value &shader,
                             const std::string &code,int profile,int kind,SpatialBinding binding=SpatialBinding::Initial) {
    require(&shader.owner==&w,"source display material has a foreign Shader lease");
    require(source_display_profile_valid(profile),"unknown source display material profile");
    const bool env_add=kind==X5_SPATIAL_PROGRAM_ENV_SRC_ALPHA_ADD_TEST_OFF;
    const bool one_add=kind==X5_SPATIAL_PROGRAM_ONE_ONE_GREATER;
    const bool weighted=kind==X5_SPATIAL_PROGRAM_WEIGHTED;
    const bool type1_mul=kind==X5_SPATIAL_PROGRAM_TYPE1_MULTIPLY;
    const bool typed=env_add || one_add || weighted || type1_mul;
    require(kind==X5_SPATIAL_PROGRAM_NONE || typed,"unknown source display material kind");
    require(!env_add || source_display_profile_requires_unorm(profile),
            "typed ENV ADD requires its explicit target profile");
    require(!(one_add || weighted || type1_mul) || profile==X5_SOURCE_DISPLAY_PROFILE_MIX_TYPED_ADD,
            "typed ONE/ONE, weighted or Type1 output requires its explicit profile3 target");
    const bool domain=profile!=X5_SOURCE_DISPLAY_PROFILE_DEFAULT;
    const bool adapted=source_display_meta(w,as_object(w,shader),source_display_adapter_meta,"material shader");
    if(domain) {




        const auto entry=w.spatialShaders.find(code);
        require(entry!=w.spatialShaders.end() && entry->second.shader.lock().get()==&shader,
                "material does not own the registered source Shader");
        source_display_shader_code(w,shader,entry->second);
        require(adapted==entry->second.adapted,"Shader adapter metadata disagrees with its leased code");
        require(!typed || !adapted,"typed material lease cannot substitute a MIX program");
        if(profile==X5_SOURCE_DISPLAY_PROFILE_MIX)
            require(adapted,"source display MIX target refuses unadapted, ADD, premul, MUL or nonstandard material");
        else require(adapted || typed,"source display ADD target refuses an unadmitted material");
    }
    if(binding!=SpatialBinding::Rebind)source_display_material_shader(w,material,shader);
    if(!adapted && !typed)return false;
    x5_window::Value key(w),value(w),result(w),actual(w);
    source_display_string(w,key,source_display_uniform);
    const GDExtensionConstVariantPtr get[]{key.data};
    if(binding==SpatialBinding::Retained) {


        x5_window::Value prior(w);
        w.run(material,"get_shader_parameter",get,1,prior);
        if(w.type(prior.data)==GDEXTENSION_VARIANT_TYPE_BOOL && w.boolean(prior.data)==domain)return true;
    }
    source_display_bool(w,value,domain);
    const GDExtensionConstVariantPtr args[]{key.data,value.data};
    w.run(material,"set_shader_parameter",args,2,result);
    w.run(material,"get_shader_parameter",get,1,actual);
    require(source_display_boolean(w,actual)==domain,"source display material did not retain its domain");
    return false;
}
}
