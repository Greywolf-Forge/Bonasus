static void saved_player_fields(x5_player_schema *out, const x5world::Session& sdk) {
    out->check_version = 1;
    out->max_version = 1;
    out->ai_version = 0;
    out->player_words = 0;
    out->modifier_words = 0 * NUM_YIELD_TYPES + 0 * NUM_COMMERCE_TYPES;
    out->catalog_words = 0;
    out->catalog_flags = 0;
    out->building_changes = 0;
    out->separate_history = 0;
    out->ai_words = 0;
    out->attitude_arrays = 0;
    out->ai_tail = 0LL * out->bonuses + 0LL * out->players;
    out->unit_version = 2;
    out->unit_words = 0;
    out->unit_feature_arrays = 0;
    out->city_version = 0;
    out->city_words = 0;
    out->city_flags = 0;
    out->city_modifiers = 0 * NUM_YIELD_TYPES + 0 * NUM_COMMERCE_TYPES;
    out->city_improvements = 0;
    out->city_buildings = 0;
    out->city_catalog_words = 0;
    out->city_effects = 0;
    out->city_ai_version = 0;
    out->emphasize_words = 0;
}
