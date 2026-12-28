static void saved_map_fields(x5_map_schema *out, const x5world::Session& sdk) {
    out->check_version = 1;
    out->max_version = 0;
    out->plot_version = 0;
}
