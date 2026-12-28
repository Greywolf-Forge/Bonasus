static void saved_team_fields(x5_team_schema *out, const x5world::Session& sdk) {
    out->check_version = 1;
    out->max_version = 0;
    out->ai_version = 0;
    out->extra_counters = 4;
    out->contact_arrays = 1;
    out->building_arrays = 0;
    out->tech_arrays = 0;
    out->post_tech_arrays = 0;
    out->member_list = 1;
    out->target_bytes = sizeof(unsigned short);
}
