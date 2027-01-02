#include "unit_mesh.h"
struct x5_mesh_material {
    x5_window &w;
    x5_window::Value material;
    std::shared_ptr<x5_window::Value> shader;
    std::string shaderCode;
    const int program_kind;
    explicit x5_mesh_material(x5_window &window,int kind=X5_SPATIAL_PROGRAM_NONE):w(window),material(window),program_kind(kind){}
    ~x5_mesh_material(){w.releaseSpatialShader(shaderCode,shader);}
};
struct x5_unit_program {
    x5_window &w;
    x5_window *state_owner = nullptr;
    std::string code;
    std::shared_ptr<x5_window::Value> shader;
    const int kind;
    x5_unit_program(x5_window &window,int program_kind):w(window),kind(program_kind){}
    ~x5_unit_program(){w.releaseSpatialShader(code,shader);}
};
struct x5_mesh_data {
    x5_window &w;
    x5_window::Value mesh;
    size_t vertices;
    bool immutable{},ready{};
    uint8_t layout{};


    std::vector<float> deformedAttributes;
    size_t deformedStride{}, deformedOffsets[6]{};
    uint32_t deformedMask{};
    float minimum[3]{},maximum[3]{};
    bool has_bounds{},bounds_pending{};
    x5_mesh_data(x5_window &window,size_t n):w(window),mesh(window),vertices(n){}
};

struct x5_unit_mesh_data { std::shared_ptr<x5_mesh_data> data; };


struct x5_skin_uploads {
    std::vector<uint32_t> bones, fog, inverse, projection, decal, fx_vertex, fx_pixel;
    std::vector<uint32_t> group_rows;


    std::vector<uint32_t> group_inverse;
    float group_bounds[6]{};
    bool group_bounded{};
    const std::vector<uint32_t> &instance_inverse() const {
        return group_inverse.empty() ? inverse : group_inverse;
    }
    std::vector<uint32_t> sample,previous;
    float sample_box[6]{};
    size_t group_size{},group_capacity{},stream_rows{};
    void *bounded_instance{};
    float bounds[6]{};
};
struct x5_unit_mesh {
    std::unique_ptr<x5_skin_uploads> uploads;


    std::unordered_map<std::string,std::vector<uint64_t>> samplers;
    x5_window &w;
    std::shared_ptr<x5_mesh_data> data;
    x5_window::Value &mesh;
    x5_window::Value material;
    std::shared_ptr<x5_window::Value> shader;
    std::string shaderCode;
    std::vector<std::unique_ptr<x5_mesh_material>> materials;
    const int program_kind;
    bool source_display_domain{};


    bool shared_water{};
    int source_display_profile{};
    ~x5_unit_mesh(){materials.clear();w.releaseSpatialShader(shaderCode,shader);}
    size_t vertices;
    std::vector<float> attributes;
    std::vector<float> particleAttributes;
    size_t particleStride{}, colorAt{};
    size_t stride{}, uv_at{}, aux_at{};
    x5_unit_mesh(x5_window &window,size_t n,int kind=X5_SPATIAL_PROGRAM_NONE):w(window),data(std::make_shared<x5_mesh_data>(window,n)),mesh(data->mesh),material(window),program_kind(kind),vertices(n){}
    explicit x5_unit_mesh(std::shared_ptr<x5_mesh_data> source,int kind=X5_SPATIAL_PROGRAM_NONE):w(source->w),data(std::move(source)),mesh(data->mesh),material(w),program_kind(kind),vertices(data->vertices){}
};
#include "spatial_domain.inc"
#include "texture_sampling.inc"
namespace {


void mesh_bounds(x5_mesh_data &part,const float *xyz,size_t n) {
    bool changed=!part.has_bounds;
    if (changed) {
        std::copy_n(xyz,3,part.minimum);
        std::copy_n(xyz,3,part.maximum);
        part.has_bounds=true;
    }
    for(size_t i=0;i<n;++i) for(size_t axis=0;axis<3;++axis){
        float v=xyz[3*i+axis];
        if(v<part.minimum[axis]){part.minimum[axis]=v;changed=true;}
        if(v>part.maximum[axis]){part.maximum[axis]=v;changed=true;}
    }



    if(changed)part.bounds_pending=true;
    if(!part.bounds_pending)return;
    float bounds[6];
    for(size_t axis=0;axis<3;++axis){
        bounds[axis]=part.minimum[axis];
        bounds[axis+3]=part.maximum[axis]-bounds[axis];
    }
    auto &w=part.w;
    x5_window::Value value(w),ok(w);
    w.symbol<GDExtensionInterfaceGetVariantFromTypeConstructor>("get_variant_from_type_constructor")
      (GDEXTENSION_VARIANT_TYPE_AABB)(value.data,bounds);
    value.live=true;
    const GDExtensionConstVariantPtr args[]{value.data};
    w.run(as_object(w,part.mesh),"set_custom_aabb",args,1,ok);
    part.bounds_pending=false;
}


void unpack_color_channels(float *dst,const uint8_t *src,size_t channels) {
    for(size_t i=0;i<channels;++i)dst[i]=float(src[i])/255.0f;
}
void mesh_int(x5_window &w, x5_window::Value &v,int64_t i){
    w.integer(v.data,&i);v.live=true;
}
void mesh_string(x5_window &w,x5_window::Value &v,const char *s){
    x5_scene_arg a{};a.kind=X5_SCENE_TEXT;a.text=s;a.length=std::strlen(s);arg(w,v,a);
}
void mesh_slot(x5_window &w,x5_window::Value &array,int idx,x5_window::Value &v){
    GDExtensionBool valid{},oob{};
    w.symbol<GDExtensionInterfaceVariantSetIndexed>("variant_set_indexed")(array.data,idx,v.data,&valid,&oob);
    require(valid&&!oob,"ArrayMesh attribute slot rejected");
}
static void mesh_global_vec4(x5_window &w,const char *name,bool install,const float *words) {
    auto server=w.service("RenderingServer");
    x5_window::Value key(w),value(w),out(w);
    mesh_string(w,key,name);
    require(w.vector4,"missing Vector4 constructor");
    float components[4];
    std::copy_n(words,4,components);
    w.vector4(value.data,components);
    value.live=true;
    if(install) {
        x5_window::Value kind(w);
        int64_t type=16;
        w.integer(kind.data,&type);
        kind.live=true;
        const GDExtensionConstVariantPtr args[]{key.data,kind.data,value.data};
        w.run(server,"global_shader_parameter_add",args,3,out);
    } else {
        const GDExtensionConstVariantPtr args[]{key.data,value.data};
        w.run(server,"global_shader_parameter_set",args,2,out);
    }
}



static void mesh_sampling(x5_window &w,const float *values) {
    mesh_global_vec4(w,"x5_sampling",!w.samplingReady,values);
    mesh_global_vec4(w,"x5_detail_marker",!w.samplingReady,values+4);
    mesh_global_vec4(w,"x5_preview_target",!w.samplingReady,values+8);
    w.samplingReady=true;
}
extern "C" int x5_texture_sampling(x5_window *window,const float *values,x5_win_error *e) {
    return attempt(e,[&]{
        require(window && values,"missing texture sampling parameters");
        mesh_sampling(*window,values);
    });
}

std::shared_ptr<x5_window::Value> mesh_shader(x5_window &w,const std::string &code) {
    auto &prior=w.spatialShaders[code];
    auto shader=prior.shader.lock();
    if(!shader){


        struct Lease {
            x5_window::Value shader, text;
            explicit Lease(x5_window &owner) : shader(owner), text(owner) {}
        };
        auto lease=std::make_shared<Lease>(w);
        shader=std::shared_ptr<x5_window::Value>(lease,&lease->shader);
        auto &text=lease->text;
        x5_window::Value assigned(w);
        instantiate_resource(w,"Shader",*shader);
        auto compiled=source_display_compile_code(code);
        apply_spatial_sampling(compiled.code);
        if(!w.samplingReady){
            constexpr float defaults[12]{};
            mesh_sampling(w,defaults);
        }
        require(compiled.code.find('\0')==std::string::npos,"embedded NUL in spatial Shader");
        mesh_string(w,text,compiled.code.c_str());
        const GDExtensionConstVariantPtr args[]{text.data};
        w.run(as_object(w,*shader),"set_code",args,1,assigned);
        source_display_set_meta(w,as_object(w,*shader),source_display_adapter_meta,compiled.adapted);
        prior={shader,std::shared_ptr<x5_window::Value>(lease,&text),compiled.adapted};
    }
    return shader;
}


void record_mesh_program(const x5_unit_mesh &part,const std::string &code,bool multi=false) {
    auto &w=part.w;
    if(!w.programLimit && !w.collectLoadingShaders)return;
    auto &program=w.spatialShaders.at(code);
    if(w.collectLoadingShaders && !program.scheduled){


        w.loadingShaders.emplace_back(program.shader);
        program.scheduled=true;
    }
    if(!w.programLimit)return;
    auto &seen=program.observedLayouts;
    const uint16_t key=(part.source_display_profile<<8)|part.data->layout|(multi?X5_LAYOUT_MULTI:0);
    if(std::find(seen.begin(),seen.end(),key)!=seen.end())return;
    auto header=std::to_string(key)+"\n";
    if(header.size()+code.size()>=w.programBytes)return;
    seen.push_back(key);
    w.observedPrograms.append(header).append(code).push_back('\0');
    w.programBytes-=header.size()+code.size()+1;
    --w.programLimit;
}
}
extern "C" void x5_unit_program_record(x5_window *w,size_t count,size_t bytes) {
    w->programLimit=count;
    w->programBytes=bytes;
}
extern "C" const char *x5_unit_program_history(x5_window *w,size_t *bytes) {
    *bytes=w->observedPrograms.size();
    return w->observedPrograms.data();
}
namespace {
void upload_mesh(x5_mesh_data &data,const float *xyz,const float *uv,const float *aux_uv,const float *normal_source,const float *tangent_source,const float *binormal_source,const uint8_t *rgba,size_t n,const int32_t *idx,size_t ni,const float *third_uv=nullptr) {
        auto &w=data.w;
        data.layout=(uv?X5_LAYOUT_UV:0)|(aux_uv?X5_LAYOUT_UV2:0)|
                    (normal_source?X5_LAYOUT_NORMAL:0)|(tangent_source?X5_LAYOUT_TANGENT:0)|
                    (binormal_source?X5_LAYOUT_BINORMAL:0)|(rgba?X5_LAYOUT_RGBA:0)|(third_uv?X5_LAYOUT_UV3:0);
        auto &m=data.mesh;
        instantiate_resource(w,"ArrayMesh",m);
        x5_window::Value arr(w),positions(w),coords(w),indices(w),primitive(w),empty(w),lods(w),flags(w),status(w);
        constexpr auto vec3=GDEXTENSION_VARIANT_TYPE_PACKED_VECTOR3_ARRAY;
        constexpr auto vec2=GDEXTENSION_VARIANT_TYPE_PACKED_VECTOR2_ARRAY;
        constexpr auto i32=GDEXTENSION_VARIANT_TYPE_PACKED_INT32_ARRAY;
        packed(w,GDEXTENSION_VARIANT_TYPE_ARRAY,13,arr);
        packed(w,vec3,n,positions);packed(w,i32,ni,indices);
        std::memcpy(storage<GDExtensionInterfacePackedVector3ArrayOperatorIndex>(w,positions,vec3,"packed_vector3_array_operator_index"),xyz,n*3*sizeof(float));
        if(uv) {
            packed(w,vec2,n,coords);
            std::memcpy(storage<GDExtensionInterfacePackedVector2ArrayOperatorIndex>(w,coords,vec2,"packed_vector2_array_operator_index"),uv,n*2*sizeof(float));
            mesh_slot(w,arr,4,coords);
        }
        std::memcpy(storage<GDExtensionInterfacePackedInt32ArrayOperatorIndex>(w,indices,i32,"packed_int32_array_operator_index"),idx,ni*sizeof(int32_t));
        int64_t format=data.immutable ? 0 : 1<<26;
        if(rgba) {
            x5_window::Value colors(w);
            constexpr auto floats=GDEXTENSION_VARIANT_TYPE_PACKED_FLOAT32_ARRAY;
            require(n<=INT32_MAX/4,"packed COLOR0 exceeds Godot float-array width");
            packed(w,floats,n*4,colors);
            auto *dst=storage<GDExtensionInterfacePackedFloat32ArrayOperatorIndex>(w,colors,floats,"packed_float32_array_operator_index");
            unpack_color_channels(static_cast<float*>(dst),rgba,n*4);
            format|=int64_t(7)<<22;
            mesh_slot(w,arr,9,colors);
        }
        if(aux_uv) {
            x5_window::Value attrs(w);
            packed(w,vec2,n,attrs);
            std::memcpy(storage<GDExtensionInterfacePackedVector2ArrayOperatorIndex>(w,attrs,vec2,"packed_vector2_array_operator_index"),aux_uv,n*2*sizeof(float));
            mesh_slot(w,arr,5,attrs);
        }



        const float *basis[]{normal_source,tangent_source,binormal_source};
        for(int i=0;i<3;i++) {
            const bool extra_uv=third_uv && i<2;
            if(!basis[i] && !extra_uv)continue;
            x5_window::Value attributes(w);
            constexpr auto floats=GDEXTENSION_VARIANT_TYPE_PACKED_FLOAT32_ARRAY;
            const size_t components=extra_uv ? 4 : 3;
            require(n<=INT32_MAX/components,"custom float stream exceeds Godot array width");
            packed(w,floats,n*components,attributes);
            auto *dst=static_cast<float*>(storage<GDExtensionInterfacePackedFloat32ArrayOperatorIndex>(w,attributes,floats,"packed_float32_array_operator_index"));
            if(!extra_uv)std::memcpy(dst,basis[i],n*3*sizeof(float));
            else for(size_t vertex=0;vertex<n;vertex++) {
                if(basis[i])std::memcpy(dst+vertex*4,basis[i]+vertex*3,3*sizeof(float));
                else std::memset(dst+vertex*4,0,3*sizeof(float));
                std::memcpy(dst+vertex*4+3,third_uv+vertex*2+i,sizeof(float));
            }
            mesh_slot(w,arr,6+i,attributes);
            format|=int64_t(extra_uv ? 7 : 6)<<(13+3*i);
        }
        mesh_slot(w,arr,0,positions);mesh_slot(w,arr,12,indices);
        packed(w,GDEXTENSION_VARIANT_TYPE_ARRAY,0,empty);
        packed(w,GDEXTENSION_VARIANT_TYPE_DICTIONARY,0,lods);
        mesh_int(w,primitive,3);
        mesh_int(w,flags,format);
        const GDExtensionConstVariantPtr args[]{primitive.data,arr.data,empty.data,lods.data,flags.data};
        w.run(as_object(w,m),"add_surface_from_arrays",args,5,status);
        x5_window::Value count(w);
        w.run(as_object(w,m),"get_surface_count",nullptr,0,count);
        require(int_result(w,count)==1,"Godot rejected spatial mesh");

}
void attach_mesh_material(x5_unit_mesh &part,void *instance) {
    auto &w=part.w;
    x5_window::Value zero(w),assigned(w),installed(w);
    mesh_int(w,zero,0);
    const GDExtensionConstVariantPtr material[]{zero.data,part.material.data},object[]{part.mesh.data};
    if(part.data->immutable) {
        const GDExtensionConstVariantPtr override[]{part.material.data};
        w.run(instance,"set_material_override",override,1,assigned);
    } else w.run(as_object(w,part.mesh),"surface_set_material",material,2,assigned);
    w.run(instance,"set_mesh",object,1,installed);
}
void bind_mesh_shader(x5_unit_mesh &part,x5_window &w,void *instance,void *target,x5_texture *texture,
                      const std::string &code,const std::shared_ptr<x5_window::Value> &shader,
                      void **material_out) {
        require(&part.w==&w && shader && &shader->owner==&w,
                "mesh bind lost its retained Shader/state owner");
        require(!texture || &texture->object.owner==&w,"mesh texture belongs to another Window");
        const int profile=source_display_instance_profile(w,instance,target);
        const bool domain=profile!=X5_SOURCE_DISPLAY_PROFILE_DEFAULT;
        auto &mat=part.material; x5_window::Value k(w),s2(w),s3(w);
        part.shaderCode=code;
        part.shader=shader;
        instantiate_resource(w,"ShaderMaterial",mat);
        const GDExtensionConstVariantPtr selected[]{part.shader->data};
        w.run(as_object(w,mat),"set_shader",selected,1,s2);
        source_display_material(w,as_object(w,mat),*shader,code,profile,part.program_kind);
        part.source_display_domain=domain;
        part.source_display_profile=profile;
        if(texture) {
            mesh_string(w,k,"albedo_tex");
            const GDExtensionConstVariantPtr uniform[]{k.data,texture->object.data};
            w.run(as_object(w,mat),"set_shader_parameter",uniform,2,s3);
        }
        attach_mesh_material(part,instance);
        record_mesh_program(part,code);
        *material_out=as_object(w,mat);
}
void bind_mesh(x5_unit_mesh &part,void *instance,void *target,x5_texture *texture,const char *code,void **material_out) {
    auto shader=mesh_shader(part.w,code);
    bind_mesh_shader(part,part.w,instance,target,texture,code,shader,material_out);
}
}



extern "C" int x5_screen_space_mesh(x5_unit_mesh *part, void *instance, x5_win_error *error) {
    return attempt(error, [&] {
        auto &w = part->w;
        x5_window::Value rid(w), enabled(w), result(w);
        w.run(instance, "get_instance", nullptr, 0, rid);
        require(w.type(rid.data) == GDEXTENSION_VARIANT_TYPE_RID, "missing spatial instance RID");
        x5_scene_arg value{};
        value.kind = X5_SCENE_BOOL;
        value.number = 1;
        arg(w, enabled, value);
        const GDExtensionConstVariantPtr args[]{rid.data, enabled.data};
        w.run(w.service("RenderingServer"), "instance_set_ignore_culling", args, 2, result);
    });
}
extern "C" x5_unit_program *x5_unit_program_retain(x5_window *window,const char *code,int kind,x5_win_error *e) {
    std::unique_ptr<x5_unit_program> selected;
    if(!attempt(e,[&]{
        require(window && code && *code,"missing actual geometry program selection");
        require(kind==X5_SPATIAL_PROGRAM_NONE || kind==X5_SPATIAL_PROGRAM_WEIGHTED,"invalid geometry program kind");
        selected=std::make_unique<x5_unit_program>(*window,kind);
        selected->code=code;
        selected->shader=mesh_shader(*window,selected->code);
        x5_window::Value rid(*window);
        window->run(as_object(*window,*selected->shader),"get_rid",nullptr,0,rid);
        require(window->type(rid.data)==GDEXTENSION_VARIANT_TYPE_RID,"selected geometry shader has no renderer RID");
    }))return nullptr;
    return selected.release();
}
namespace {



bool has_shader_provider(x5_window &w,int32_t family) {
    auto &pass=w.world_output;
    if(pass.active && pass.shader_provider)return pass.shader_provider==family;
    x5_renderer_identity actual{};
    x5_win_error identity_error{};
    if(!x5_window_renderer_identity_v1(&w,&actual,&identity_error))
        throw std::runtime_error(identity_error.text);
    const bool gles=actual.backend==X5_RENDERER_COMPATIBILITY &&
        std::strcmp(actual.method,"gl_compatibility")==0 && std::strcmp(actual.driver,"opengl3")==0;
    const bool forward=actual.backend==X5_RENDERER_FORWARD_PLUS &&
        std::strcmp(actual.method,"forward_plus")==0 && std::strcmp(actual.driver,"vulkan")==0;
    if((family==X5_SHADER_FAMILY_GLES3 && !gles) ||
       (family==X5_SHADER_FAMILY_FORWARD_CLUSTERED && !forward))return false;
    auto server=w.service("RenderingServer");
    x5_window::Name method(w,"shader_compile_variant");
    x5_window::Value name(w),available(w);
    w.symbol<GDExtensionInterfaceGetVariantFromTypeConstructor>("get_variant_from_type_constructor")
      (GDEXTENSION_VARIANT_TYPE_STRING_NAME)(name.data,method.data);
    name.live=true;
    const GDExtensionConstVariantPtr probe[]{name.data};
    w.run(server,"has_method",probe,1,available);
    require(w.type(available.data)==GDEXTENSION_VARIANT_TYPE_BOOL,"invalid provider method availability");
    if(!w.boolean(available.data))return false;
    if(pass.active)pass.shader_provider=family;
    return true;
}

int32_t compile_shader_variant(x5_window &w,const x5_window::Value &rid,int32_t family,int32_t variant,uint64_t specialization) {
    require(family==X5_SHADER_FAMILY_GLES3 || family==X5_SHADER_FAMILY_FORWARD_CLUSTERED,
            "unknown native shader compiler family");
    if(!has_shader_provider(w,family))return X5_SHADER_UNAVAILABLE;
    auto server=w.service("RenderingServer");
    x5_window::Value which(w),mask(w),result(w);
    mesh_int(w,which,variant);

    int64_t mask_bits{};
    static_assert(sizeof(mask_bits)==sizeof(specialization));
    std::memcpy(&mask_bits,&specialization,sizeof(mask_bits));
    mesh_int(w,mask,mask_bits);
    const GDExtensionConstVariantPtr args[]{rid.data,which.data,mask.data};
    w.run(server,"shader_compile_variant",args,3,result);
    require(w.type(result.data)==GDEXTENSION_VARIANT_TYPE_INT,"invalid provider compile result type");



    switch(int_result(w,result)) {
        case 0:return family==X5_SHADER_FAMILY_GLES3 ? X5_SHADER_LINKED : X5_SHADER_DEVICE_READY;
        case 2:return X5_SHADER_UNAVAILABLE;
        case 36:
            if(family==X5_SHADER_FAMILY_GLES3)return X5_SHADER_REJECTED;
            throw std::runtime_error("RD provider returned an unsupported exact-key rejection");
        default:throw std::runtime_error("unrecognized provider compile result");
    }
}
int32_t observe_shader_variant(x5_window &w,x5_window::Value &shader,int32_t family,int32_t variant,uint64_t specialization) {
    x5_window::Value rid(w);
    w.run(as_object(w,shader),"get_rid",nullptr,0,rid);
    require(w.type(rid.data)==GDEXTENSION_VARIANT_TYPE_RID,"Shader lease lost its actual RID");
    return compile_shader_variant(w,rid,family,variant,specialization);
}
}
extern "C" int x5_loading_shaders(x5_window *w,int active){
    if(active && w->collectLoadingShaders)return 0;
    w->collectLoadingShaders=active!=0;
    w->loadingShaders.clear();
    if(!active){
        for(auto &entry:w->spatialShaders)entry.second.scheduled=false;
    }
    return 1;
}
extern "C" int x5_loading_shader_next(x5_window *w,int32_t variant,uint64_t specialization,int *found,int32_t *status,x5_win_error *e){
    *found=0;
    *status=X5_SHADER_UNAVAILABLE;
    return attempt(e,[&]{
        while(!w->loadingShaders.empty()){
            auto shader=w->loadingShaders.back().lock();
            w->loadingShaders.pop_back();
            if(!shader)continue;
            *found=1;
            *status=observe_shader_variant(*w,*shader,X5_SHADER_FAMILY_GLES3,variant,specialization);
            break;
        }
    });
}
extern "C" int x5_unit_program_observe_variant(x5_unit_program *program,int32_t family,int32_t variant,uint64_t specialization,int32_t *status,x5_win_error *e) {
    if(status)*status=X5_SHADER_UNAVAILABLE;
    return attempt(e,[&]{
        require(program && program->shader && status,"missing retained Shader compile receiver");
        *status=observe_shader_variant(program->w,*program->shader,family,variant,specialization);
    });
}
extern "C" int x5_unit_program_compile_variant(x5_unit_program *program,int32_t variant,uint64_t specialization,int32_t *status,x5_win_error *e) {
    return x5_unit_program_observe_variant(program,X5_SHADER_FAMILY_GLES3,variant,specialization,status,e);
}
extern "C" int x5_unit_program_same(x5_unit_program *program,x5_unit_mesh *mesh) {
    return program && mesh && &program->w==&mesh->w && program->shader==mesh->shader;
}


extern "C" int x5_unit_mesh_rebind_program(x5_unit_mesh *part,x5_unit_program *program,x5_win_error *error) {
    return attempt(error,[&]{
        require(part && !part->shared_water && program && program->shader && part->shader &&
                    &program->w==&part->w && program->state_owner==&part->w,
                "material rebind lost its actual retained Shader/state owner");
        require(part->program_kind==X5_SPATIAL_PROGRAM_NONE,
                "generic program rebind cannot replace a typed initial material");
        auto &w=part->w;
        void *material=as_object(w,part->material);
        require(material,"material rebind has no existing ShaderMaterial");


        source_display_material_shader(w,material,*part->shader);


        source_display_material(w,material,*program->shader,program->code,part->source_display_profile,part->program_kind,SpatialBinding::Rebind);
        if(program->shader==part->shader) {
            require(program->code==part->shaderCode,"shared Shader has inconsistent retained code");
            return;
        }


        record_mesh_program(*part,program->code);
        auto shader=program->shader;
        std::string code=program->code;
        x5_window::Value result(w);
        const GDExtensionConstVariantPtr args[]{shader->data};
        part->samplers.clear();
        w.run(material,"set_shader",args,1,result);
        part->shader.swap(shader);
        part->shaderCode.swap(code);
        w.releaseSpatialShader(code,shader);
    });
}
extern "C" void x5_unit_program_drop(x5_unit_program *program){delete program;}
namespace {
bool typed_main_material(int kind) {
    return kind==X5_SPATIAL_PROGRAM_ONE_ONE_GREATER || kind==X5_SPATIAL_PROGRAM_WEIGHTED;
}
x5_unit_mesh *create_mesh(x5_window *window,void *instance,void *target,x5_texture *texture,
    const char *code,int kind,const float *xyz,const float *uv,const float *aux_uv,const float *normal_source,const float *tangent_source,const float *binormal_source,const uint8_t *rgba,size_t n,const int32_t *idx,size_t ni,void **material_out,x5_win_error *e){
    std::unique_ptr<x5_unit_mesh> result;
    if(!attempt(e,[&] {
        require(window && instance && code && material_out,"missing initial spatial material inputs");
        require(kind==X5_SPATIAL_PROGRAM_NONE || typed_main_material(kind),
                "invalid initial spatial material kind");
        require(n && n<=INT32_MAX && ni && ni<=INT32_MAX,"mesh exceeds native index width");
        auto &w=*window;
        result=std::make_unique<x5_unit_mesh>(w,n,kind);
        upload_mesh(*result->data,xyz,uv,aux_uv,normal_source,tangent_source,binormal_source,rgba,n,idx,ni);
        bind_mesh(*result,instance,target,texture,code,material_out);
        mesh_bounds(*result->data,xyz,n);
    }))return nullptr;
    return result.release();
}
}
extern "C" x5_unit_mesh *x5_unit_mesh_create(x5_window *window,void *instance,void *target,x5_texture *texture,
    const char *code,const float *xyz,const float *uv,const float *aux_uv,const float *normal_source,const float *tangent_source,const float *binormal_source,const uint8_t *rgba,size_t n,const int32_t *idx,size_t ni,void **material_out,x5_win_error *e){
    return create_mesh(window,instance,target,texture,code,X5_SPATIAL_PROGRAM_NONE,xyz,uv,aux_uv,normal_source,tangent_source,binormal_source,rgba,n,idx,ni,material_out,e);
}
extern "C" x5_unit_mesh *x5_unit_mesh_create_typed(x5_window *window,void *instance,void *target,x5_texture *texture,
    const char *code,int kind,const float *xyz,const float *uv,const float *aux_uv,const float *normal_source,const float *tangent_source,const float *binormal_source,const uint8_t *rgba,size_t n,const int32_t *idx,size_t ni,void **material_out,x5_win_error *e){
    if(!typed_main_material(kind)){
        attempt(e,[&]{require(false,"invalid typed initial material admission");});
        return nullptr;
    }
    return create_mesh(window,instance,target,texture,code,kind,xyz,uv,aux_uv,normal_source,tangent_source,binormal_source,rgba,n,idx,ni,material_out,e);
}
extern "C" x5_unit_mesh_data *x5_unit_mesh_data_queue(x5_window *window,
    const float *xyz,const float *uv,const float *aux_uv,const float *normal_source,const float *tangent_source,const float *binormal_source,const uint8_t *rgba,size_t n,const int32_t *idx,size_t ni,const float *third_uv,x5_win_error *e) {
    std::unique_ptr<x5_unit_mesh_data> result;
    if(!attempt(e,[&]{
        require(window && xyz && idx && n && n<=INT32_MAX && ni && ni<=INT32_MAX,"invalid retained SOURCE mesh extent");
        result=std::make_unique<x5_unit_mesh_data>();
        result->data=std::make_shared<x5_mesh_data>(*window,n);
        result->data->immutable=true;
        upload_mesh(*result->data,xyz,uv,aux_uv,normal_source,tangent_source,binormal_source,rgba,n,idx,ni,third_uv);
    }))return nullptr;
    return result.release();
}


extern "C" x5_unit_mesh_data *x5_unit_mesh_data_queue_mutable(x5_window *window,
    const float *xyz,const float *uv,const float *aux_uv,const float *normal_source,const float *tangent_source,const float *binormal_source,const uint8_t *rgba,size_t n,const int32_t *idx,size_t ni,x5_win_error *e) {
    std::unique_ptr<x5_unit_mesh_data> result;
    if(!attempt(e,[&]{
        require(window && xyz && idx && n && n<=INT32_MAX && ni && ni<=INT32_MAX,
                "invalid mutable mesh extent");
        result=std::make_unique<x5_unit_mesh_data>();
        result->data=std::make_shared<x5_mesh_data>(*window,n);
        upload_mesh(*result->data,xyz,uv,aux_uv,normal_source,tangent_source,binormal_source,rgba,n,idx,ni);
    }))return nullptr;
    return result.release();
}

extern "C" x5_unit_mesh_data *x5_particle_mesh_data_queue(x5_window *window,
    const float *xyz,const float *normal_source,const float *uv,const uint8_t *rgba,size_t n,const int32_t *idx,size_t ni,x5_win_error *e) {
    if(!attempt(e,[&]{require(normal_source && uv && rgba,"invalid mutable particle mesh attributes");}))return nullptr;
    return x5_unit_mesh_data_queue_mutable(window,xyz,uv,nullptr,normal_source,nullptr,nullptr,rgba,n,idx,ni,e);
}
extern "C" int x5_unit_mesh_data_flush(x5_window *w,x5_win_error *e) {
    return attempt(e,[&]{
        x5_window::Value result(*w);


        w->run(w->service("RenderingServer"),"force_sync",nullptr,0,result);
    });
}
extern "C" int x5_unit_mesh_data_complete(x5_unit_mesh_data *held,x5_win_error *e) {
    return attempt(e,[&]{
        require(held && held->data,"missing retained SOURCE mesh");
        auto &d=*held->data;auto &w=d.w;
        x5_window::Value rid(w),count(w);
        w.run(as_object(w,d.mesh),"get_rid",nullptr,0,rid);
        require(w.type(rid.data)==GDEXTENSION_VARIANT_TYPE_RID,"retained mesh lacks its renderer RID");
        const GDExtensionConstVariantPtr args[]{rid.data};
        w.run(w.service("RenderingServer"),"mesh_get_surface_count",args,1,count);
        require(int_result(w,count)==1,"renderer did not complete retained mesh allocation");
        d.ready=true;
    });
}
namespace {
void mesh_readback_key(x5_window &w,x5_window::Value &dictionary,const char *name,x5_window::Value &out) {
    x5_window::Value key(w);mesh_string(w,key,name);
    GDExtensionBool valid{};
    w.symbol<GDExtensionInterfaceVariantGetKeyed>("variant_get_keyed")(dictionary.data,key.data,out.data,&valid);
    out.live=true;
    require(valid,"native mesh readback is missing a surface field");
}
int64_t mesh_readback_integer(x5_window &w,x5_window::Value &dictionary,const char *name) {
    x5_window::Value value(w);mesh_readback_key(w,dictionary,name,value);
    require(w.type(value.data)==GDEXTENSION_VARIANT_TYPE_INT,"native mesh surface field is not an integer");
    return int_result(w,value);
}
void mesh_readback_bytes(x5_window &w,x5_window::Value &dictionary,const char *name,uint8_t *output,size_t capacity) {
    x5_window::Value bytes(w),count(w);mesh_readback_key(w,dictionary,name,bytes);
    require(w.type(bytes.data)==GDEXTENSION_VARIANT_TYPE_PACKED_BYTE_ARRAY,"native mesh surface field is not packed bytes");
    x5_window::Name size(w,"size");GDExtensionCallError error{};
    w.call(bytes.data,size.data,nullptr,0,count.data,&error);count.live=true;
    require(error.error==GDEXTENSION_CALL_OK && w.type(count.data)==GDEXTENSION_VARIANT_TYPE_INT &&
                int_result(w,count)>0 && uint64_t(int_result(w,count))==capacity,"native mesh readback byte extent differs");
    auto get=w.symbol<GDExtensionInterfaceVariantGetPtrInternalGetter>("variant_get_ptr_internal_getter")(GDEXTENSION_VARIANT_TYPE_PACKED_BYTE_ARRAY);
    require(get,"native mesh packed storage getter is unavailable");
    auto source=w.symbol<GDExtensionInterfacePackedByteArrayOperatorIndexConst>("packed_byte_array_operator_index_const")(get(bytes.data),0);
    require(source,"native mesh readback has no actual buffer bytes");
    std::memcpy(output,source,capacity);
}
}



namespace {
void mesh_surface_readback(x5_window &w,x5_unit_mesh_data *held,
    uint8_t *vertices,size_t vertex_capacity,uint8_t *attributes,size_t attribute_capacity,
    x5_unit_surface_layout *out) {
    auto server=w.service("RenderingServer");
    x5_window::Value rid(w),surfaces(w),zero(w),surface(w);
    w.run(as_object(w,held->data->mesh),"get_rid",nullptr,0,rid);
    require(w.type(rid.data)==GDEXTENSION_VARIANT_TYPE_RID,"native mesh readback lacks its renderer RID");
    const GDExtensionConstVariantPtr mesh_args[]{rid.data};
    w.run(server,"mesh_get_surface_count",mesh_args,1,surfaces);
    require(w.type(surfaces.data)==GDEXTENSION_VARIANT_TYPE_INT && int_result(w,surfaces)==1,
            "native mesh readback requires one actual surface");
    mesh_int(w,zero,0);const GDExtensionConstVariantPtr surface_args[]{rid.data,zero.data};
    w.run(server,"mesh_get_surface",surface_args,2,surface);
    require(w.type(surface.data)==GDEXTENSION_VARIANT_TYPE_DICTIONARY,"native mesh readback did not return a surface dictionary");
    x5_unit_surface_layout result{};
    const auto format=mesh_readback_integer(w,surface,"format");
    require(format>=0,"native mesh surface format is invalid");result.format=uint64_t(format);
    result.vertices=mesh_readback_integer(w,surface,"vertex_count");
    result.indices=mesh_readback_integer(w,surface,"index_count");
    result.primitive=mesh_readback_integer(w,surface,"primitive");
    require(result.vertices>0 && result.indices>0,"native mesh surface is empty");
    x5_window::Value fmt(w),count(w);mesh_int(w,fmt,format);mesh_int(w,count,result.vertices);
    auto query=[&](const char *method,int field=-1){
        x5_window::Value value(w),index(w);mesh_int(w,index,field);
        const GDExtensionConstVariantPtr args[]{fmt.data,count.data,index.data};
        w.run(server,method,args,field<0?2:3,value);
        require(w.type(value.data)==GDEXTENSION_VARIANT_TYPE_INT,"native mesh layout query returned a noninteger");
        return int_result(w,value);
    };
    result.vertex_stride=query("mesh_surface_get_format_vertex_stride");
    result.attribute_stride=query("mesh_surface_get_format_attribute_stride");
    result.position_offset=query("mesh_surface_get_format_offset",0);
    result.normal_offset=query("mesh_surface_get_format_offset",6);
    result.uv_offset=query("mesh_surface_get_format_offset",4);
    result.uv1_offset=(result.format&(uint64_t(1)<<5))?query("mesh_surface_get_format_offset",5):-1;
    mesh_readback_bytes(w,surface,"vertex_data",vertices,vertex_capacity);
    mesh_readback_bytes(w,surface,"attribute_data",attributes,attribute_capacity);
    *out=result;
}
}
extern "C" int x5_unit_mesh_data_surface_readback(x5_window *window,x5_unit_mesh_data *held,
    uint8_t *vertices,size_t vertex_capacity,uint8_t *attributes,size_t attribute_capacity,
    x5_unit_surface_layout *out,x5_win_error *error) {
    return attempt(error,[&]{
        require(window && held && held->data && held->data->ready && !held->data->immutable &&
                    &held->data->w==window && vertices && vertex_capacity && attributes && attribute_capacity && out,
                "native mesh readback requires this Window's completed mutable surface");
        mesh_surface_readback(*window,held,vertices,vertex_capacity,attributes,attribute_capacity,out);
    });
}

extern "C" int x5_unit_mesh_data_surface_readback_immutable_v1(x5_window *window,x5_unit_mesh_data *held,
    uint8_t *vertices,size_t vertex_capacity,uint8_t *attributes,size_t attribute_capacity,
    x5_unit_surface_layout *out,x5_win_error *error) {
    return attempt(error,[&]{
        require(window && held && held->data && held->data->ready && held->data->immutable &&
                    &held->data->w==window && vertices && vertex_capacity && attributes && attribute_capacity && out,
                "native mesh readback requires this Window's completed immutable surface");
        mesh_surface_readback(*window,held,vertices,vertex_capacity,attributes,attribute_capacity,out);
    });
}
namespace {
x5_unit_mesh *mesh_data_bind(x5_unit_mesh_data *held,void *instance,void *target,x5_texture *texture,const char *code,int kind,void **material_out,x5_win_error *e) {
    std::unique_ptr<x5_unit_mesh> result;
    if(!attempt(e,[&]{
        require(kind==X5_SPATIAL_PROGRAM_NONE || typed_main_material(kind),
                "invalid retained initial material kind");
        require(held && held->data && held->data->ready && instance && code && material_out,"retained SOURCE mesh is not ready for binding");
        result=std::make_unique<x5_unit_mesh>(held->data,kind);
        bind_mesh(*result,instance,target,texture,code,material_out);
    }))return nullptr;
    return result.release();
}
}
extern "C" x5_unit_mesh *x5_unit_mesh_data_bind(x5_unit_mesh_data *held,void *instance,void *target,x5_texture *texture,const char *code,void **material_out,x5_win_error *e) {
    return mesh_data_bind(held,instance,target,texture,code,X5_SPATIAL_PROGRAM_NONE,material_out,e);
}
extern "C" x5_unit_mesh *x5_unit_mesh_data_bind_typed(x5_unit_mesh_data *held,void *instance,void *target,x5_texture *texture,const char *code,int kind,void **material_out,x5_win_error *e) {
    if(!typed_main_material(kind)){
        attempt(e,[&]{require(false,"invalid typed retained material admission");});
        return nullptr;
    }
    return mesh_data_bind(held,instance,target,texture,code,kind,material_out,e);
}
extern "C" x5_unit_mesh *x5_unit_mesh_data_bind_program(x5_unit_mesh_data *held,void *instance,void *target,x5_texture *texture,x5_unit_program *program,void **material_out,x5_win_error *e) {
    std::unique_ptr<x5_unit_mesh> result;
    if(!attempt(e,[&]{
        require(held && held->data && held->data->ready && instance && program && material_out,
                "retained raw mesh is not ready for binding");
        require(program->state_owner && program->state_owner==&program->w &&
                    &held->data->w==program->state_owner,
                "raw mesh has no matching actual state-manager owner");

        const bool map=source_display_instance_profile(program->w,instance,target)==X5_SOURCE_DISPLAY_PROFILE_MIX_TYPED_ADD;
        result=std::make_unique<x5_unit_mesh>(held->data,map ? program->kind : X5_SPATIAL_PROGRAM_NONE);
        bind_mesh_shader(*result,*program->state_owner,instance,target,texture,program->code,program->shader,material_out);
    }))return nullptr;
    return result.release();
}
extern "C" void x5_unit_mesh_data_drop(x5_unit_mesh_data *held){delete held;}
extern "C" int x5_unit_mesh_data_same(x5_unit_mesh_data *held,x5_unit_mesh *part){return held && part && held->data==part->data;}
namespace {

void mesh_instance_transform(x5_unit_mesh &part,void *instance,const float *matrix) {
    auto &w=part.w;x5_window::Value transform(w),result(w),updated(w);
    w.transform3d(transform.data,const_cast<float*>(matrix));
    transform.live=true;
    const GDExtensionConstVariantPtr args[]{transform.data};
    w.run(instance,"set_transform",args,1,result);


    w.run(instance,"force_update_transform",nullptr,0,updated);
}
}
extern "C" int x5_unit_mesh_transform(x5_unit_mesh *part,void *instance,const float *matrix,x5_win_error *e) {
    return attempt(e,[&]{
        require(part && part->data->immutable && instance && matrix,"invalid retained mesh instance transform");
        mesh_instance_transform(*part,instance,matrix);
    });
}
extern "C" int x5_unit_mesh_dynamic_transform(x5_unit_mesh *part,void *instance,const float *matrix,x5_win_error *e) {
    return attempt(e,[&]{
        require(part && !part->data->immutable && instance && matrix,"invalid dynamic mesh instance transform");
        mesh_instance_transform(*part,instance,matrix);
    });
}
extern "C" int x5_unit_mesh_target_validate(x5_unit_mesh *part,void *instance,void *target,int expected,int pending,x5_win_error *e) {
    return attempt(e,[&] {
        require(part && target && (expected==0 || expected==1) && (pending==0 || pending==1),
                "invalid spatial material target borrow");
        require(part->source_display_domain==(expected!=0),"spatial material changed its borrowed output domain");
        require(source_display_instance_profile(part->w,instance,target,pending!=0)==part->source_display_profile,
                "spatial material target changed its output profile");
    });
}
extern "C" int x5_unit_mesh_target_validate_profile(x5_unit_mesh *part,void *instance,void *target,int expected,int pending,x5_win_error *e) {
    return attempt(e,[&] {
        require(part && target && source_display_profile_valid(expected) && (pending==0 || pending==1),
                "invalid spatial material profile borrow");
        require(part->source_display_profile==expected &&
                part->source_display_domain==(expected!=X5_SOURCE_DISPLAY_PROFILE_DEFAULT),
                "spatial material changed its borrowed output profile");
        require(source_display_instance_profile(part->w,instance,target,pending!=0)==expected,
                "spatial material target changed its output profile");
    });
}
extern "C" int x5_unit_mesh_ground_validate_v3(x5_unit_mesh *part,void *instance,void *material,int profile,int *visible,uint64_t *retained_material_id,x5_win_error *e) {
    return attempt(e,[&]{
        require(part && instance && material && part->shader && part->materials.empty() &&
                part->source_display_profile==profile,"invalid retained ground pass");
        auto &w=part->w;
        require(source_display_object(w,instance,"get_mesh")==as_object(w,part->mesh) &&
                source_display_object(w,instance,"get_material_override")==material,
                "retained ground mesh or material changed");
        source_display_empty_ref(w,material,"get_next_pass");
        const bool unchanged=source_display_material(w,material,*part->shader,part->shaderCode,profile,part->program_kind,
                                                     visible?SpatialBinding::Retained:SpatialBinding::Initial);
        if(visible) {
            x5_window::Value shown(w);
            w.run(instance,"is_visible",nullptr,0,shown);
            *visible=source_display_boolean(w,shown);



            if(retained_material_id && *retained_material_id) {
                if(!unchanged || !*visible ||
                   w.symbol<GDExtensionInterfaceObjectGetInstanceFromId>("object_get_instance_from_id")(*retained_material_id)!=material)
                    *retained_material_id=0;
            }
        }
    });
}
extern "C" void *x5_unit_mesh_material_pass(x5_unit_mesh *part,void *instance,void *target,x5_win_error *e) {
    void *material=nullptr;
    if(!attempt(e,[&]{
        require(part && instance && part->shader,"missing repeated material owner/instance");
        auto &w=part->w;
        require(source_display_instance_profile(w,instance,target)==part->source_display_profile,
                "repeated material pass changed target output profile");
        x5_window::Value copy(w),mesh_result(w),material_result(w);
        w.run(as_object(w,part->material),"duplicate",nullptr,0,copy);
        source_display_material(w,as_object(w,copy),*part->shader,part->shaderCode,part->source_display_profile,part->program_kind);

        for(const auto &held:part->materials)
            source_display_material(w,as_object(w,held->material),*held->shader,held->shaderCode,part->source_display_profile,held->program_kind);
        const GDExtensionConstVariantPtr mesh[]{part->mesh.data},assigned[]{copy.data};
        w.run(instance,"set_mesh",mesh,1,mesh_result);
        w.run(instance,"set_material_override",assigned,1,material_result);
        material=as_object(w,copy);
    }))return nullptr;
    return material;
}
namespace {
void *mesh_new_material(x5_unit_mesh *part,const char *code,int kind) {
    require(part && code,"missing mesh or material shader");
    auto &w=part->w;
    auto held=std::make_unique<x5_mesh_material>(w,kind);
    held->shaderCode=code;
    held->shader=mesh_shader(w,held->shaderCode);
    instantiate_resource(w,"ShaderMaterial",held->material);
    x5_window::Value result(w);
    const GDExtensionConstVariantPtr args[]{held->shader->data};
    w.run(as_object(w,held->material),"set_shader",args,1,result);
    source_display_material(w,as_object(w,held->material),*held->shader,held->shaderCode,part->source_display_profile,held->program_kind);
    void *material=as_object(w,held->material);
    record_mesh_program(*part,held->shaderCode);
    part->materials.push_back(std::move(held));
    return material;
}
}
extern "C" void *x5_unit_mesh_new_material(x5_unit_mesh *part,const char *code,x5_win_error *e) {
    void *material=nullptr;
    if(!attempt(e,[&]{material=mesh_new_material(part,code,X5_SPATIAL_PROGRAM_NONE);}))return nullptr;
    return material;
}
extern "C" void *x5_unit_mesh_new_material_typed(x5_unit_mesh *part,const char *code,int kind,x5_win_error *e) {
    void *material=nullptr;
    if(!attempt(e,[&]{
        require(kind==X5_SPATIAL_PROGRAM_ENV_SRC_ALPHA_ADD_TEST_OFF || kind==X5_SPATIAL_PROGRAM_TYPE1_MULTIPLY || kind==X5_SPATIAL_PROGRAM_WEIGHTED,
                "invalid typed tail material admission");
        material=mesh_new_material(part,code,kind);
    }))return nullptr;
    return material;
}
extern "C" int x5_unit_mesh_update(x5_unit_mesh *part,const float *xyz,size_t n,x5_win_error *e){
    return attempt(e,[&]{
        require(!part->data->immutable,"cannot write per-instance positions into retained SOURCE Data");
        require(n==part->vertices,"spatial topology changed during playback");
        auto &w=part->w; x5_window::Value zero(w),data(w),ok(w);
        mesh_int(w,zero,0);copy_packed(w,reinterpret_cast<const uint8_t*>(xyz),n*3*sizeof(float),data);
        const GDExtensionConstVariantPtr args[]{zero.data,zero.data,data.data};
        w.run(as_object(w,part->mesh),"surface_update_vertex_region",args,3,ok);
        mesh_bounds(*part->data,xyz,n);
    });
}


static void update_deformed_mesh(x5_mesh_data &part,const float *xyz,const float *uv,const float *aux_uv,const float *normal,const float *tangent,const float *binormal,const uint8_t *rgba,size_t n){
    require(xyz && n && n==part.vertices,"invalid deformed mesh update");
    require(!part.immutable,"cannot deform retained SOURCE Data");
    auto &w=part.w;
    x5_window::Value zero(w),positions(w),attributes(w),po(w),ao(w);
    mesh_int(w,zero,0);
    const float *streams[]{uv,aux_uv,normal,tangent,binormal};
    const size_t widths[]{2,2,3,3,3,4};
    uint32_t mask=(1u<<0)|(1u<<12);
    size_t channels{};
    for(size_t i=0;i<6;++i) if(i==5 ? rgba!=nullptr : streams[i]!=nullptr){mask|=1u<<(4+i);channels+=widths[i];}
    if(part.deformedMask==0){
        x5_window::Value format(w),count(w),stride(w);
        mesh_int(w,count,n);
        const GDExtensionConstVariantPtr surface[]{zero.data};
        w.run(as_object(w,part.mesh),"surface_get_format",surface,1,format);
        require((uint64_t(int_result(w,format))&0x1fff)==mask,"deformed streams do not match the actual mesh declaration");
        auto server=w.service("RenderingServer");
        const GDExtensionConstVariantPtr shape[]{format.data,count.data};
        w.run(server,"mesh_surface_get_format_attribute_stride",shape,2,stride);
        const auto step=int_result(w,stride);
        require(step>=0 && size_t(step)==channels*sizeof(float),"unsupported deformed attribute stride");
        part.deformedStride=channels;
        std::vector<bool> occupied(channels);
        for(size_t i=0;i<6;++i) if(mask&(1u<<(4+i))){
            x5_window::Value field(w),out(w);mesh_int(w,field,4+i);
            const GDExtensionConstVariantPtr args[]{format.data,count.data,field.data};
            w.run(server,"mesh_surface_get_format_offset",args,3,out);
            const auto at=int_result(w,out);
            require(at>=0 && at%sizeof(float)==0 && size_t(at)+widths[i]*sizeof(float)<=size_t(step),"invalid deformed attribute offset");
            part.deformedOffsets[i]=size_t(at)/sizeof(float);
            for(size_t c=0;c<widths[i];++c){auto index=part.deformedOffsets[i]+c;require(!occupied[index],"overlapping deformed attribute slots");occupied[index]=true;}
        }
        part.deformedAttributes.resize(n*channels);
        part.deformedMask=mask;
    }
    require(part.deformedMask==mask,"deformed mesh declaration changed during its lifetime");
    for(size_t vertex=0;vertex<n;++vertex){
        auto *dst=part.deformedAttributes.data()+vertex*part.deformedStride;
        for(size_t i=0;i<5;++i) if(streams[i])std::copy_n(streams[i]+vertex*widths[i],widths[i],dst+part.deformedOffsets[i]);
        if(rgba)unpack_color_channels(dst+part.deformedOffsets[5],rgba+vertex*4,4);
    }
    copy_packed(w,reinterpret_cast<const uint8_t*>(xyz),n*3*sizeof(float),positions);
    const GDExtensionConstVariantPtr pos[]{zero.data,zero.data,positions.data};
    w.run(as_object(w,part.mesh),"surface_update_vertex_region",pos,3,po);
    if(part.deformedStride){
        copy_packed(w,reinterpret_cast<const uint8_t*>(part.deformedAttributes.data()),part.deformedAttributes.size()*sizeof(float),attributes);
        const GDExtensionConstVariantPtr attr[]{zero.data,zero.data,attributes.data};
        w.run(as_object(w,part.mesh),"surface_update_attribute_region",attr,3,ao);
    }
    mesh_bounds(part,xyz,n);
}
extern "C" int x5_unit_mesh_deformed_update(x5_unit_mesh *part,const float *xyz,const float *uv,const float *aux_uv,const float *normal,const float *tangent,const float *binormal,const uint8_t *rgba,size_t n,x5_win_error *e){
    return attempt(e,[&]{
        require(part && part->data,"missing deformed mesh instance");
        update_deformed_mesh(*part->data,xyz,uv,aux_uv,normal,tangent,binormal,rgba,n);
    });
}
extern "C" int x5_unit_mesh_data_deformed_update(x5_unit_mesh_data *held,const float *xyz,const float *uv,const float *aux_uv,const float *normal,const float *tangent,const float *binormal,const uint8_t *rgba,size_t n,x5_win_error *e){
    return attempt(e,[&]{
        require(held && held->data && held->data->ready,"invalid mutable mesh storage update");
        update_deformed_mesh(*held->data,xyz,uv,aux_uv,normal,tangent,binormal,rgba,n);
    });
}
extern "C" int x5_particle_mesh_data_update(x5_unit_mesh_data *held,
    const float *xyz,const float *normal_source,const float *uv,const uint8_t *rgba,size_t n,x5_win_error *e) {
    if(!attempt(e,[&]{require(normal_source && uv && rgba,"invalid mutable particle storage attributes");}))return 0;
    return x5_unit_mesh_data_deformed_update(held,xyz,uv,nullptr,normal_source,nullptr,nullptr,rgba,n,e);
}


extern "C" int x5_particle_mesh_update(x5_unit_mesh *part,const float *xyz,const float *uv,const uint8_t *rgba,size_t n,x5_win_error *e){
    return attempt(e,[&]{
        require(!part->data->immutable,"cannot write particle state into retained SOURCE Data");
        require(n && n<=part->vertices && xyz && uv && rgba,"invalid particle mesh update");
        auto &w=part->w;
        x5_window::Value zero(w),positions(w),attributes(w),po(w),ao(w);
        mesh_int(w,zero,0);
        if(part->particleAttributes.empty()){
            x5_window::Value format(w),count(w),stride(w);
            mesh_int(w,count,part->vertices);
            const GDExtensionConstVariantPtr surface[]{zero.data};
            w.run(as_object(w,part->mesh),"surface_get_format",surface,1,format);
            auto server=w.service("RenderingServer");
            const GDExtensionConstVariantPtr shape[]{format.data,count.data};
            w.run(server,"mesh_surface_get_format_attribute_stride",shape,2,stride);
            auto offset=[&](int i){
                x5_window::Value field(w),out(w);mesh_int(w,field,i);
                const GDExtensionConstVariantPtr args[]{format.data,count.data,field.data};
                w.run(server,"mesh_surface_get_format_offset",args,3,out);
                return int_result(w,out);
            };
            const auto step=int_result(w,stride), tex=offset(4), col=offset(9);
            require(step==24 && ((tex==0 && col==8)||(tex==16 && col==0)),"invalid particle UV0/CUSTOM3 layout");
            part->particleStride=size_t(step)/sizeof(float);
            part->colorAt=size_t(col)/sizeof(float);
            auto &data=part->particleAttributes;
            data.resize(part->vertices*part->particleStride);
            for(size_t i=0;i<part->vertices;++i)
                std::copy_n(uv+2*i,2,data.data()+i*part->particleStride+size_t(tex)/sizeof(float));
        }
        for(size_t i=0;i<n;++i)
            unpack_color_channels(part->particleAttributes.data()+i*part->particleStride+part->colorAt,rgba+4*i,4);
        copy_packed(w,reinterpret_cast<const uint8_t*>(part->particleAttributes.data()),part->particleStride*n*sizeof(float),attributes);
        copy_packed(w,reinterpret_cast<const uint8_t*>(xyz),n*3*sizeof(float),positions);
        const GDExtensionConstVariantPtr pos[]{zero.data,zero.data,positions.data},attr[]{zero.data,zero.data,attributes.data};
        w.run(as_object(w,part->mesh),"surface_update_vertex_region",pos,3,po);
        w.run(as_object(w,part->mesh),"surface_update_attribute_region",attr,3,ao);
        mesh_bounds(*part->data,xyz,n);
    });
}
extern "C" int x5_unit_mesh_uv(x5_unit_mesh* part,const float* uv,const float* aux,size_t n,x5_win_error* e){
 return attempt(e,[&]{
  require(!part->data->immutable,"cannot write per-instance UV into retained SOURCE Data");
  require(n==part->vertices && uv && aux,"invalid indexed mesh attribute update");
  auto &w=part->w;
  x5_window::Value zero(w),data(w),ok(w);mesh_int(w,zero,0);
  if(part->attributes.empty()){
    x5_window::Value format(w),count(w),stride(w);mesh_int(w,count,n);
    const GDExtensionConstVariantPtr surface[]{zero.data};w.run(as_object(w,part->mesh),"surface_get_format",surface,1,format);
    const GDExtensionConstVariantPtr shape[]{format.data,count.data};
    auto server=w.service("RenderingServer");
    w.run(server,"mesh_surface_get_format_attribute_stride",shape,2,stride);
    auto step=int_result(w,stride);
    require(step>0 && step%sizeof(float)==0,"unsupported Godot mesh attribute stride");part->stride=size_t(step)/sizeof(float);
    auto offset=[&](int i){x5_window::Value field(w),out(w);mesh_int(w,field,i);
      const GDExtensionConstVariantPtr args[]{format.data,count.data,field.data};
      w.run(server,"mesh_surface_get_format_offset",args,3,out);auto off=int_result(w,out);
      require(off>=0 && off%sizeof(float)==0 && off+2*sizeof(float)<=size_t(step),"unsupported Godot UV offset");return size_t(off)/sizeof(float);
    };
    part->uv_at=offset(4);part->aux_at=offset(5);
    require(part->stride==4 && part->uv_at!=part->aux_at,"unexpected active Godot attribute layout");
    part->attributes.resize(n*part->stride);
  }
  for(size_t i=0;i<n;i++){
    auto dst=part->attributes.data()+i*part->stride;
    std::copy_n(uv+i*2,2,dst+part->uv_at);std::copy_n(aux+i*2,2,dst+part->aux_at);
  }
  copy_packed(w,reinterpret_cast<const uint8_t*>(part->attributes.data()),part->attributes.size()*sizeof(float),data);
  const GDExtensionConstVariantPtr args[]{zero.data,zero.data,data.data};
  w.run(as_object(w,part->mesh),"surface_update_attribute_region",args,3,ok);
 });
}
extern "C" void x5_unit_mesh_drop(x5_unit_mesh *p){delete p;}



static void mesh_texture_chain(x5_unit_mesh *p,void *material,const char *uniform,x5_texture *base,
                               x5_texture* const* levels,size_t count) {
    auto &w=p->w;
    auto &last=p->samplers[uniform];
    last.resize(count+1);
    for(size_t i=0;i<=count;++i) {
        auto *tex=i?levels[i-1]:base;
        require(tex && &tex->object.owner==&w,"missing or foreign mesh texture level");
        if(!p->shared_water && tex->serial && last[i]==tex->serial)continue;
        last[i]=0;
        std::string name=uniform;
        if(i)name+="_mip_"+std::to_string(i);
        x5_window::Value key(w),out(w);
        mesh_string(w,key,name.c_str());
        const GDExtensionConstVariantPtr args[]{key.data,tex->object.data};
        w.run(material,"set_shader_parameter",args,2,out);
        last[i]=tex->serial;
    }
}

extern "C" int x5_mesh_texture_chain(x5_unit_mesh *p,void *material,const char *uniform,x5_texture *base,
                                     x5_texture* const* levels,size_t count,x5_win_error *e) {
    return attempt(e,[&]{
        require(p && material && uniform && *uniform && base && (!count || levels) &&
                count<=INT32_MAX,"invalid mesh texture chain");
        auto &w=p->w;
        require(as_object(w,p->material)==material,"primary sampler lost its material");
        mesh_texture_chain(p,material,uniform,base,levels,count);
    });
}



extern "C" int x5_mesh_texture_chains(x5_unit_mesh *p,void *material,const char *names,size_t bytes,
                                      x5_texture* const* levels,size_t count,const x5_texture_span *spans,
                                      size_t n,x5_win_error *e) {
    return attempt(e,[&]{
        require(p && material && names && levels && spans && n,"invalid mesh texture chains");
        require(as_object(p->w,p->material)==material,"primary sampler lost its material");
        for(size_t i=0;i<n;++i) {
            const auto &s=spans[i];
            require(s.bytes>1 && s.bytes<=bytes && names[s.bytes-1]==0 &&
                    !std::memchr(names,0,s.bytes-1) && s.count && s.count<=count &&
                    s.count-1<=INT32_MAX && levels[0],"invalid mesh texture chain");
            mesh_texture_chain(p,material,names,levels[0],levels+1,s.count-1);
            names+=s.bytes;bytes-=s.bytes;
            levels+=s.count;count-=s.count;
        }
        require(!bytes && !count,"unclaimed sampler payload");
    });
}
extern "C" int x5_spatial_material_texture(x5_unit_mesh* p,void *material,x5_texture* source,const char *name,x5_win_error* e) {
    return attempt(e,[&]{
        require(p && material && source && name,"missing spatial material texture binding");
        auto &w=p->w;
        bool owned=as_object(w,p->material)==material;
        if(owned)p->samplers.clear();
        for(const auto &held:p->materials)owned|=as_object(w,held->material)==material;
        require(owned,"spatial material does not belong to the mesh");
        x5_window::Value key(w),out(w);
        mesh_string(w,key,name);
        const GDExtensionConstVariantPtr args[]{key.data,source->object.data};
        w.run(material,"set_shader_parameter",args,2,out);
    });
}


extern "C" int x5_spatial_material_texture_clear(x5_unit_mesh *part,void *material,const char *name,x5_win_error *error) {
    return attempt(error,[&]{
        require(part && material && name && *name,"missing spatial material texture removal");
        auto &w=part->w;
        bool owned=as_object(w,part->material)==material;
        if(owned)part->samplers.clear();
        for(const auto &held:part->materials)owned|=as_object(w,held->material)==material;
        require(owned,"spatial material does not belong to the mesh");
        x5_window::Value key(w),nil(w),out(w);
        mesh_string(w,key,name);
        w.symbol<GDExtensionInterfaceVariantNewNil>("variant_new_nil")(nil.data);
        nil.live=true;
        const GDExtensionConstVariantPtr args[]{key.data,nil.data};
        w.run(material,"set_shader_parameter",args,2,out);
    });
}
extern "C" int x5_spatial_texture(x5_unit_mesh* p,x5_texture* source,const char *name,x5_win_error* e) {
    if(!p)return attempt(e,[]{require(false,"missing spatial mesh");});
    return x5_spatial_material_texture(p,as_object(p->w,p->material),source,name,e);
}

extern "C" int x5_unit_mesh_mip(x5_unit_mesh *p,x5_texture *source,int level,x5_win_error *e){
    const auto name=std::string("albedo_mip_")+std::to_string(level);
    return x5_spatial_texture(p,source,name.c_str(),e);
}
static int unit_mesh_float4_rows(x5_unit_mesh *part,const char *uniform,
                                 std::vector<uint32_t> x5_skin_uploads::*slot,
                                 const uint32_t *words,size_t rows,x5_win_error *e) {
    return attempt(e,[&]{
        require(part && uniform && words && rows && rows<=INT32_MAX,"invalid reached float4 row payload");
        if(!part->uploads)part->uploads=std::make_unique<x5_skin_uploads>();
        auto &last=(*part->uploads).*slot;
        const size_t count=rows*4;
        if(last.size()==count && std::memcmp(last.data(),words,count*sizeof(uint32_t))==0)return;
        last.clear();
        auto &w=part->w;
        constexpr auto type=GDEXTENSION_VARIANT_TYPE_PACKED_VECTOR4_ARRAY;
        x5_window::Value name(w),values(w),result(w);
        mesh_string(w,name,uniform);
        packed(w,type,rows,values);
        std::memcpy(storage<GDExtensionInterfacePackedVector4ArrayOperatorIndex>(w,values,type,"packed_vector4_array_operator_index"),words,rows*4*sizeof(uint32_t));
        const GDExtensionConstVariantPtr args[]{name.data,values.data};
        w.run(as_object(w,part->material),"set_shader_parameter",args,2,result);
        last.assign(words,words+count);
    });
}



static void pose_id(uint64_t sample,float *id) {
    constexpr uint64_t mask=(uint64_t(1)<<22)-1;
    id[0]=float(sample&mask);
    id[1]=float((sample>>22)&mask);
    id[2]=float(sample>>44);
}




extern "C" int x5_unit_pose_clock(x5_window *window,int install,uint64_t sample,
                                   float phase,x5_win_error *e) {
    return attempt(e,[&]{
        require(window && phase>=0 && phase<=1 && (sample || phase==1),
                "invalid resident pose clock");
        auto &w=*window;
        float words[]{0,0,0,phase};
        pose_id(sample,words);
        mesh_global_vec4(w,"x5_unit_clock",install,words);
    });
}

extern "C" int x5_unit_rigid_pose_sample(x5_unit_mesh *part,uint64_t sample,
                                         const float *matrix,x5_win_error *e) {
    return attempt(e,[&]{
        require(part && part->data->immutable && matrix && sample && part->w.projection,
                "invalid retained rigid pose");
        auto &w=part->w;
        float id[3],cols[16];
        pose_id(sample,id);
        std::copy_n(matrix,16,cols);
        for(int i=0;i<3;i++)cols[4*i+3]=id[i];
        x5_window::Value value(w),out(w);
        w.projection(value.data,cols);
        value.live=true;
        const GDExtensionConstVariantPtr args[]{bridge_field_key(w,"x5_previous_local"),value.data};
        w.run(as_object(w,part->material),"set_shader_parameter",args,2,out);
        for(const auto &pass:part->materials) {
            x5_window::Value applied(w);
            w.run(as_object(w,pass->material),"set_shader_parameter",args,2,applied);
        }
    });
}



extern "C" int x5_skin_stream_bind(x5_unit_mesh *part,x5_texture *page,int index,size_t rows,x5_win_error *e) {
    return attempt(e,[&]{
        require(part && page && &page->object.owner==&part->w && index>=0 && rows && rows<=INT32_MAX/8 &&
                part->shaderCode.find("uniform sampler2D x5_skin_stream:")!=std::string::npos,
                "invalid Skin stream material");
        if(!part->uploads)part->uploads=std::make_unique<x5_skin_uploads>();
        auto &u=*part->uploads;
        require(!u.stream_rows && u.bones.empty(),"Skin stream replaced live rows");
        auto &w=part->w;
        auto material=as_object(w,part->material);
        x5_window::Value slot(w),a(w),b(w);
        mesh_int(w,slot,index);
        const GDExtensionConstVariantPtr bind[]{bridge_field_key(w,"x5_skin_stream"),page->object.data};
        w.run(material,"set_shader_parameter",bind,2,a);
        const GDExtensionConstVariantPtr bind_index[]{bridge_field_key(w,"x5_skin_index"),slot.data};
        w.run(material,"set_shader_parameter",bind_index,2,b);
        u.stream_rows=rows;
    });
}

static void skin_stream_check(const x5_skin_uploads &u,x5_skin_output dst,size_t rows) {
    require(dst.rows==u.stream_rows &&
            (dst.rows ? dst.words && dst.dirty && dst.rows==rows : !dst.words && !dst.dirty),
            "Skin stream does not match the bound palette layout");
}

extern "C" int x5_unit_pose_sample(x5_unit_mesh *part,void *node,const x5_unit_mesh *previous,
                                   uint64_t sample,x5_skin_output dst,int *changed,x5_win_error *e) {
    return attempt(e,[&]{
        require(part && part->uploads && part->uploads->bounded_instance==node &&
                node && changed && sample,"invalid pose sample");
        auto &u=*part->uploads;
        require(!u.bones.empty(),"missing pose endpoint");
        skin_stream_check(u,dst,u.bones.size()/4);
        *changed=0;
        float endpoint[6];
        std::copy_n(u.bounds,6,endpoint);
        require(!previous || previous->uploads,"missing previous pose endpoint");
        const auto &prior=previous ? *previous->uploads : u;
        if(previous && prior.sample.size()==u.bones.size() && prior.sample!=u.bones) {
            float box[6];
            for(int i=0;i<3;i++) {
                box[i]=std::min(endpoint[i],prior.sample_box[i]);
                box[3+i]=std::max(endpoint[i]+endpoint[3+i],prior.sample_box[i]+prior.sample_box[3+i])-box[i];
                require(std::isfinite(box[3+i]) && box[3+i]>=0,"invalid swept pose bound");
            }
            x5_win_error error{};
            if(!dst.rows && !unit_mesh_float4_rows(part,"unit_previous_rows",&x5_skin_uploads::previous,
                                      prior.sample.data(),prior.sample.size()/4,&error))throw std::runtime_error(error.text);
            if(!x5_unit_mesh_source_bounds(part,node,box,&error))throw std::runtime_error(error.text);
            float id[3];
            pose_id(sample,id);
            if(dst.rows) {
                std::memcpy(dst.words,id,sizeof(id));
                std::copy(prior.sample.begin(),prior.sample.end(),dst.words+4+dst.rows*4);
                *dst.dirty=1;
            } else {
                auto &w=part->w;
                x5_window::Value key(w),value(w),out(w);
                mesh_string(w,key,"unit_pose_id");
                w.vector3(value.data,id);
                value.live=true;
                const GDExtensionConstVariantPtr args[]{key.data,value.data};
                w.run(as_object(w,part->material),"set_shader_parameter",args,2,out);
            }
            *changed=1;
        }


        u.sample=u.bones;
        std::copy_n(endpoint,6,u.sample_box);
    });
}

extern "C" int x5_unit_mesh_skin_rows(x5_unit_mesh *part,const uint32_t *words,size_t rows,x5_skin_output dst,x5_win_error *e) {
    const bool streamed=part && part->uploads && part->uploads->stream_rows;
    const int ok=streamed || dst.rows ? attempt(e,[&]{
        require(streamed && words,"Skin stream missing its material");
        auto &u=*part->uploads;
        skin_stream_check(u,dst,rows);
        const size_t count=rows*4;
        if(u.bones.size()==count && std::memcmp(u.bones.data(),words,count*sizeof(uint32_t))==0)return;
        u.bones.assign(words,words+count);
        std::copy_n(words,count,dst.words+4);
        *dst.dirty=1;
    }) : unit_mesh_float4_rows(part,"unit_bone_rows",&x5_skin_uploads::bones,words,rows,e);
    if(ok && !part->uploads->group_size)part->uploads->group_rows.clear();
    return ok;
}



extern "C" int x5_unit_mesh_stage_skin_rows(x5_unit_mesh *part,const uint32_t *words,size_t rows,x5_win_error *e) {
    return attempt(e,[&]{
        require(part && part->uploads && !part->uploads->group_size && words && rows && rows<=INT32_MAX,
                "invalid Unit instance palette staging");
        part->uploads->group_rows.assign(words,words+rows*4);
    });
}
extern "C" int x5_unit_mesh_stage_invview(x5_unit_mesh *part,const uint32_t *words,size_t rows,x5_win_error *e) {
    return attempt(e,[&]{
        require(part && part->uploads && !part->uploads->group_size && words && rows==3,
                "invalid Unit instance INVVIEW staging");
        part->uploads->group_inverse.assign(words,words+rows*4);
    });
}
extern "C" int x5_unit_mesh_stage_bounds(x5_unit_mesh *part,void *node,const float *box,x5_win_error *e) {
    return attempt(e,[&]{
        require(part && part->uploads && !part->uploads->group_size && box && node &&
                part->uploads->bounded_instance==node && !part->uploads->group_rows.empty(),
                "missing hidden Unit instance for bounds staging");
        std::copy_n(box,6,part->uploads->group_bounds);
        part->uploads->group_bounded=true;
    });
}
extern "C" int x5_unit_mesh_restore_skin(x5_unit_mesh *part,void *node,x5_skin_output dst,x5_win_error *e) {
    if(!part || !part->uploads || part->uploads->group_size || !node || part->uploads->bounded_instance!=node)
        return attempt(e,[]{require(false,"invalid Unit scalar instance restore");});
    auto &u=*part->uploads;
    if(!u.group_inverse.empty() && !x5_unit_mesh_invview_rows(part,u.group_inverse.data(),3,e))return 0;
    if(!u.group_rows.empty() && !x5_unit_mesh_skin_rows(part,u.group_rows.data(),u.group_rows.size()/4,dst,e))return 0;
    return !u.group_bounded || x5_unit_mesh_source_bounds(part,node,u.group_bounds,e);
}
extern "C" int x5_unit_mesh_fx_rows(x5_unit_mesh *part,int vertex,const uint32_t *words,size_t rows,x5_win_error *e) {
    return unit_mesh_float4_rows(part,vertex?"fx_vs":"fx_ps",
        vertex?&x5_skin_uploads::fx_vertex:&x5_skin_uploads::fx_pixel,words,rows,e);
}
extern "C" int x5_unit_mesh_fow_rows(x5_unit_mesh *part,const uint32_t *words,size_t rows,x5_win_error *e) {
    return unit_mesh_float4_rows(part,"unit_fow_rows",&x5_skin_uploads::fog,words,rows,e);
}
extern "C" int x5_unit_mesh_invview_rows(x5_unit_mesh *part,const uint32_t *words,size_t rows,x5_win_error *e) {
    const int ok=unit_mesh_float4_rows(part,"unit_invview_rows",&x5_skin_uploads::inverse,words,rows,e);
    if(ok)part->uploads->group_inverse.clear();
    return ok;
}
extern "C" int x5_unit_mesh_viewproj_rows(x5_unit_mesh *part,const uint32_t *words,size_t rows,x5_win_error *e) {
    if(rows!=4)return attempt(e,[]{require(false,"VIEWPROJ requires its four reached CTAB columns");});
    return unit_mesh_float4_rows(part,"unit_viewproj_rows",&x5_skin_uploads::projection,words,rows,e);
}
extern "C" int x5_unit_mesh_decal_rows(x5_unit_mesh *part,const uint32_t *words,size_t rows,x5_win_error *e) {
    if(rows!=2)return attempt(e,[]{require(false,"DECAL requires its two reached CTAB columns");});
    return unit_mesh_float4_rows(part,"unit_decal_rows",&x5_skin_uploads::decal,words,rows,e);
}
extern "C" int x5_unit_mesh_source_bounds(x5_unit_mesh *part,void *instance,const float *bounds,x5_win_error *e) {
    return attempt(e,[&]{
        require(part && instance && bounds,"invalid reached source bound");
        if(!part->uploads)part->uploads=std::make_unique<x5_skin_uploads>();
        auto &last=*part->uploads;
        if(last.bounded_instance==instance && std::memcmp(last.bounds,bounds,sizeof(last.bounds))==0) {
            last.group_bounded=false;
            return;
        }
        last.bounded_instance=nullptr;
        auto &w=part->w;x5_window::Value value(w),result(w);


        float local_bounds[6];
        std::memcpy(local_bounds,bounds,sizeof(local_bounds));
        w.symbol<GDExtensionInterfaceGetVariantFromTypeConstructor>("get_variant_from_type_constructor")
          (GDEXTENSION_VARIANT_TYPE_AABB)(value.data,local_bounds);
        value.live=true;
        const GDExtensionConstVariantPtr args[]{value.data};
        w.run(instance,"set_custom_aabb",args,1,result);
        std::memcpy(last.bounds,bounds,sizeof(last.bounds));
        last.bounded_instance=instance;
        last.group_bounded=false;
    });
}



static void skin_group_prefix(x5_window &w,void *mm,size_t count) {
    x5_window::Value n(w),out(w),observed(w);
    mesh_int(w,n,count);
    const GDExtensionConstVariantPtr args[]{n.data};
    w.run(mm,"set_visible_instance_count",args,1,out);
    w.run(mm,"get_visible_instance_count",nullptr,0,observed);
    require(int_result(w,observed)==int64_t(count),"MultiMesh rejected active Unit count");
}

static void attach_mesh_instances(x5_unit_mesh &part,void *node,size_t count,size_t capacity) {
    auto &w=part.w;
    auto set=[&](void *target,const char *method,const x5_window::Value &value) {
        x5_window::Value result(w);
        const GDExtensionConstVariantPtr args[]{value.data};
        w.run(target,method,args,1,result);
    };
    x5_window::Value multi(w),format(w),n(w),data(w);
    instantiate_resource(w,"MultiMesh",multi);
    auto *mm=as_object(w,multi);
    mesh_int(w,format,1);
    mesh_int(w,n,capacity);
    set(mm,"set_transform_format",format);
    set(mm,"set_mesh",part.mesh);
    set(mm,"set_instance_count",n);
    constexpr auto type=GDEXTENSION_VARIANT_TYPE_PACKED_FLOAT32_ARRAY;
    packed(w,type,capacity*12,data);
    auto *dst=static_cast<float*>(storage<GDExtensionInterfacePackedFloat32ArrayOperatorIndex>(
        w,data,type,"packed_float32_array_operator_index"));
    const float identity[12]={1,0,0,0, 0,1,0,0, 0,0,1,0};
    for(size_t i=0;i<capacity;++i)std::copy_n(identity,12,dst+i*12);
    set(mm,"set_buffer",data);
    if(count!=capacity)skin_group_prefix(w,mm,count);
    set(node,"set_material_override",part.material);
    set(node,"set_multimesh",multi);
}





extern "C" int x5_unit_program_preview(x5_unit_program *program,void *node,void *viewport,
                                      uint8_t layout,x5_win_error *error) {
    return attempt(error,[&]{
        require(program && program->shader && node && viewport,"missing pipeline preview owner");
        auto &w=program->w;
        require(source_display_instance_profile(w,node,viewport)==X5_SOURCE_DISPLAY_PROFILE_MIX_TYPED_ADD,
                "pipeline preview requires the mapped display profile");
        x5_unit_mesh sample(w,3);
        const float xyz[]={-.25f,-.25f,0.f,.25f,-.25f,0.f,0.f,.25f,0.f};
        const int32_t idx[]={0,0,0};
        const float zero[9]={};
        const uint8_t rgba[12]={};
        auto stream=[&](uint8_t bit)->const float* {return (layout&bit)?zero:nullptr;};
        upload_mesh(*sample.data,xyz,stream(X5_LAYOUT_UV),stream(X5_LAYOUT_UV2),stream(X5_LAYOUT_NORMAL),
                    stream(X5_LAYOUT_TANGENT),stream(X5_LAYOUT_BINORMAL),layout&X5_LAYOUT_RGBA?rgba:nullptr,
                    3,idx,3,stream(X5_LAYOUT_UV3));
        instantiate_resource(w,"ShaderMaterial",sample.material);
        x5_window::Value result(w);
        const GDExtensionConstVariantPtr args[]{program->shader->data};
        w.run(as_object(w,sample.material),"set_shader",args,1,result);
        if(layout&X5_LAYOUT_MULTI)attach_mesh_instances(sample,node,1,1);
        else attach_mesh_material(sample,node);
    });
}





extern "C" x5_unit_mesh *x5_skin_group_create(x5_unit_mesh *first,void *node,const char *code,
                                              size_t count,size_t capacity,const float *matrix,x5_win_error *e) {
    std::unique_ptr<x5_unit_mesh> group;
    if(!attempt(e,[&]{
        require(first && first->data && first->data->immutable && first->data->ready,
                "Unit skin group lacks its ready immutable partition");
        require(first->materials.empty() && node && count>1 && count<=capacity && capacity<=INT32_MAX/12 && code && matrix,
                "invalid Unit skin group or additional passes");
        auto &w=first->w;
        const int profile=source_display_instance_profile(w,node);
        require(profile==first->source_display_profile,"Unit skin group changed its output profile");
        group=std::make_unique<x5_unit_mesh>(first->data);
        group->source_display_profile=profile;
        group->source_display_domain=first->source_display_domain;
        group->uploads=std::make_unique<x5_skin_uploads>();
        group->uploads->group_size=count;
        group->uploads->group_capacity=capacity;
        group->shaderCode=code;
        group->shader=mesh_shader(w,code);


        w.run(as_object(w,first->material),"duplicate",nullptr,0,group->material);
        group->samplers=first->samplers;
        x5_window::Value result(w);
        const GDExtensionConstVariantPtr args[]{group->shader->data};
        w.run(as_object(w,group->material),"set_shader",args,1,result);
        source_display_material(w,as_object(w,group->material),*group->shader,group->shaderCode,
                                profile,group->program_kind);
        attach_mesh_instances(*group,node,count,capacity);
        record_mesh_program(*group,group->shaderCode,true);
        mesh_instance_transform(*group,node,matrix);
    }))return nullptr;
    return group.release();
}




extern "C" int x5_skin_group_gloss_match(const x5_unit_mesh *group,x5_unit_mesh* const *members,size_t count) {
    if(!members || count<2 || !members[0])return 0;
    const auto &a=*members[0];
    if(!a.uploads || a.uploads->instance_inverse().size()!=12 || !a.samplers.count("unit_gloss") ||
       !a.samplers.count("unit_environment") ||
       (group && group->samplers!=a.samplers))return 0;
    for(const auto &sampler:a.samplers){
        const auto &levels=sampler.second;
        if(levels.empty() || std::find(levels.begin(),levels.end(),0)!=levels.end())return 0;
    }
    for(size_t i=1;i<count;++i) {
        const auto *b=members[i];
        if(!b || &b->w!=&a.w || !b->uploads || b->uploads->instance_inverse()!=a.uploads->instance_inverse() ||
           b->samplers!=a.samplers)return 0;
    }
    return 1;
}

extern "C" int x5_skin_group_update(x5_unit_mesh *group,void *node,x5_unit_mesh* const *members,
                                     size_t count,size_t rows,int gloss,x5_skin_output dst,x5_win_error *e) {
    return attempt(e,[&]{
        require(group && node && members && group->uploads && group->uploads->group_size &&
                count>1 && count<=group->uploads->group_capacity && rows>0 &&
                rows<=INT32_MAX/group->uploads->group_capacity/4,"invalid Unit skin group payload");
        auto &words=group->uploads->group_rows;
        const size_t stride=rows*4;


        words.resize(group->uploads->group_capacity*stride);
        float lo[3]{},hi[3]{};
        for(size_t i=0;i<count;++i) {
            auto *part=members[i];
            require(part && group->data==part->data && part->uploads &&
                    part->uploads->bounded_instance && part->source_display_profile==group->source_display_profile &&
                    part->materials.empty() && part->shader==members[0]->shader,
                    "Unit skin group lost its actual material, partition or bound");
            const auto &src=*part->uploads;
            const auto &bones=src.group_rows.empty()?src.bones:src.group_rows;
            require(!src.group_size && !bones.empty() && bones.size()<=stride,"invalid Unit skin group register file");
            auto *dst=words.data()+i*stride;
            std::copy(bones.begin(),bones.end(),dst);
            std::fill(dst+bones.size(),dst+stride,0);
            const auto *bounds=src.group_bounded ? src.group_bounds : src.bounds;
            for(size_t j=0;j<3;++j) {
                const float a=bounds[j],b=a+bounds[j+3];
                lo[j]=i ? std::min(lo[j],a):a;
                hi[j]=i ? std::max(hi[j],b):b;
            }
        }
        float box[6]{};
        for(size_t j=0;j<3;++j) {
            box[j]=lo[j];
            box[j+3]=hi[j]-lo[j];
            require(std::isfinite(box[j+3]) && box[j+3]>=0,"invalid Unit skin group bound");
        }
        x5_win_error failure{};
        if(gloss) {
            const auto &inverse=members[0]->uploads->instance_inverse();
            require(inverse.size()==12,"missing instance page INVVIEW");
            if(!x5_unit_mesh_invview_rows(group,inverse.data(),3,&failure))throw std::runtime_error(failure.text);
        }
        if(!x5_unit_mesh_skin_rows(group,words.data(),words.size()/4,dst,&failure) ||
           !x5_unit_mesh_source_bounds(group,node,box,&failure))throw std::runtime_error(failure.text);
        if(count!=group->uploads->group_size) {
            auto &w=group->w;
            skin_group_prefix(w,source_display_object(w,node,"get_multimesh"),count);
            group->uploads->group_size=count;
        }
    });
}
