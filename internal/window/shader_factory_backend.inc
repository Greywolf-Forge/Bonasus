// SPDX-License-Identifier: MIT


extern "C" int x5_unit_program_set_state_manager(x5_unit_program *program,x5_window *owner,x5_win_error *error) {
    return attempt(error,[&]{
        require(program && owner && &program->w==owner && program->shader,
                "shader state manager requires its existing program/Window lease");
        vertex_execution(*owner);
        program->state_owner=owner;
    });
}
extern "C" int x5_unit_program_inherit_state_manager(x5_unit_program *program,x5_unit_program *source,x5_win_error *error) {
    return attempt(error,[&]{
        require(program && source && source->state_owner && program->shader &&
                    source->state_owner==&source->w && &program->w==source->state_owner,
                "material program has no matching retained factory state manager");
        vertex_execution(*source->state_owner);
        program->state_owner=source->state_owner;
    });
}
