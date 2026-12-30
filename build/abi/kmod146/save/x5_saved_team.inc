static void saved_team_fields(x5_team_schema *out, const x5world::Session& sdk) {
    out->check_version = 1;
    out->max_version = 1;
    out->ai_version = 1;
    out->extra_counters = 0;
    out->contact_arrays = 1;
    out->building_arrays = 0;
    out->tech_arrays = 0;
    out->post_tech_arrays = 0;
    out->plot_memory = 1;
}
