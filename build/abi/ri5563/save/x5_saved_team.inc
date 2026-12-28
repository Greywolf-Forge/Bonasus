static void saved_team_fields(x5_team_schema *out, const x5world::Session& sdk) {
    out->check_version = 1;
    out->max_version = 0;
    out->ai_version = 1;
    out->extra_counters = 3;
    out->contact_arrays = 3;
    out->unit_roles = sdk.get<int(*)(CvGlobals*)>("_ZN9CvGlobals19getNumUnitRoleInfosEv")(sdk.gc);
    out->building_arrays = 1;
    out->tech_arrays = 2;
    out->post_tech_arrays = 1;
    out->yield_matrices = 1;
    out->member_list = 1;
    out->plot_memory = 1;
}
