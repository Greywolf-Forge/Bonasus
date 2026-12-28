// SPDX-License-Identifier: MIT

#include "shader_compile_probe.h"
namespace {
void shader_probe_code(x5_window &w, x5_window::Value &shader, const char *code, bool allow_empty=false) {
    require(code && (allow_empty || *code), "missing test shader source");
    x5_window::Value text(w), assigned(w);
    mesh_string(w, text, code);
    const GDExtensionConstVariantPtr args[]{text.data};
    w.run(as_object(w, shader), "set_code", args, 1, assigned);
}
}
struct x5_shader_probe_resource {
    x5_window &w;
    std::unique_ptr<x5_window::Value> shader, material;
    x5_window::Value rid;
    explicit x5_shader_probe_resource(x5_window &window):w(window),shader(std::make_unique<x5_window::Value>(window)),material(std::make_unique<x5_window::Value>(window)),rid(window) {}
};
extern "C" int x5_shader_probe_observe(x5_window *w, x5_shader_probe_gl *out, x5_win_error *e) {
    return attempt(e, [&] {
        require(w && out, "missing shader probe owner");
        require(w->owns_gl(w->handle(3)),
                "shader probe needs its actual current Window context");
        auto query = reinterpret_cast<PFNGLGETINTEGER64VPROC>(gl_symbol("glGetInteger64v"));
        require(query, "missing GL uniform block limit query");
        GLint current{};
        GLint64 limit{};
        glGetIntegerv(GL_CURRENT_PROGRAM, &current);
        query(GL_MAX_UNIFORM_BLOCK_SIZE, &limit);
        auto renderer = glGetString(GL_RENDERER), version = glGetString(GL_VERSION);
        require(renderer && version && limit > 0 && glGetError() == GL_NO_ERROR, "invalid actual GL probe observation");
        *out = {};
        out->current_program = uint32_t(current);
        out->maximum_uniform_block_bytes = int64_t(limit);
        std::snprintf(out->renderer, sizeof(out->renderer), "%s", reinterpret_cast<const char *>(renderer));
        std::snprintf(out->version, sizeof(out->version), "%s", reinterpret_cast<const char *>(version));
    });
}
extern "C" x5_shader_probe_resource *x5_shader_probe_new(x5_window *w,const char *code,x5_win_error *e) {
    std::unique_ptr<x5_shader_probe_resource> probe;
    if (!attempt(e,[&] {
        require(w, "missing test Window owner");
        probe=std::make_unique<x5_shader_probe_resource>(*w);
        instantiate_resource(*w,"Shader",*probe->shader);
        shader_probe_code(*w,*probe->shader,code);
        instantiate_resource(*w,"ShaderMaterial",*probe->material);
        x5_window::Value assigned(*w);
        const GDExtensionConstVariantPtr material_args[]{probe->shader->data};
        w->run(as_object(*w,*probe->material),"set_shader",material_args,1,assigned);
        w->run(as_object(*w,*probe->shader),"get_rid",nullptr,0,probe->rid);
        require(w->type(probe->rid.data)==GDEXTENSION_VARIANT_TYPE_RID,"test Shader has no actual RID");
    })) return nullptr;
    return probe.release();
}
extern "C" int x5_shader_probe_material(x5_shader_probe_resource *p,void **out,x5_win_error *e) {
    return attempt(e,[&] {
        require(p && p->material && out,"retired test material");
        *out=as_object(p->w,*p->material);
    });
}
extern "C" int x5_shader_probe_set_code(x5_shader_probe_resource *p,const char *code,x5_win_error *e) {
    return attempt(e,[&] {
        require(p && p->shader,"retired test Shader");
        shader_probe_code(p->w,*p->shader,code,true);
    });
}
extern "C" int x5_shader_probe_retire(x5_shader_probe_resource *p,x5_win_error *e) {
    return attempt(e,[&] {
        require(p && p->shader,"retired test Shader");
        p->material.reset();
        p->shader.reset();
    });
}
extern "C" int x5_shader_probe_query_key(x5_shader_probe_resource *p,int32_t family,int32_t variant,uint64_t mask,int32_t *status,x5_win_error *e) {
    if(status)*status=X5_SHADER_UNAVAILABLE;
    return attempt(e,[&] {
        require(p && status,"missing test RID owner");
        *status=compile_shader_variant(p->w,p->rid,family,variant,mask);
    });
}
extern "C" int x5_shader_probe_query(x5_shader_probe_resource *p,int32_t variant,uint64_t mask,int32_t *status,x5_win_error *e) {
    return x5_shader_probe_query_key(p,X5_SHADER_FAMILY_GLES3,variant,mask,status,e);
}
extern "C" void x5_shader_probe_drop(x5_shader_probe_resource *p) { delete p; }

extern "C" int x5_shader_probe_material_program(x5_unit_program *program,void *material,int32_t *same,x5_win_error *e) {
    if(same)*same=0;
    return attempt(e,[&]{
        require(program && program->shader && material && same,"missing material/program probe input");
        auto &w=program->w;
        x5_window::Value actual(w);
        w.run(material,"get_shader",nullptr,0,actual);
        *same=as_object(w,actual)==as_object(w,*program->shader) ? 1 : 0;
    });
}
