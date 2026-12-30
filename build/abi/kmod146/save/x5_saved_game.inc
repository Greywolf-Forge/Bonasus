static void saved_game_fields(x5_game_schema *out, const x5world::Session& sdk) {
    out->check_version = 1;
    out->max_version = 1;
    out->ai_version = 0;
    out->extra_counters = 2;
    out->extra_flags = 0;
    out->trailing_counters = 0;
}
