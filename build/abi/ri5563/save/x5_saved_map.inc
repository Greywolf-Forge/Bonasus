static void saved_map_fields(x5_map_schema *out, const x5world::Session& sdk) {
    out->check_version = 1;
    out->max_version = 0;
    out->plot_version = 0;
    out->unsigned_counts = 1;
    out->aids = sdk.get<int(*)(const CvGlobals*)>("_ZNK9CvGlobals14getNumAidInfosEv")(sdk.gc);
    out->detriments = sdk.get<int(*)(const CvGlobals*)>("_ZNK9CvGlobals20getNumDetrimentInfosEv")(sdk.gc);
    out->domains = NUM_DOMAIN_TYPES;
    out->river_bytes = sizeof(short);
    out->extra_flags = 1;
}
