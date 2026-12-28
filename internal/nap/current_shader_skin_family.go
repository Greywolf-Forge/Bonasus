// SPDX-License-Identifier: MIT
package nap

import "bonasusx5/internal/fxscan"

type CurrentSkinStageFamily uint8

const (
	CurrentSkinStageUnknown CurrentSkinStageFamily = iota
	CurrentSkinStageStandard
	CurrentSkinStageStandardTeam
	CurrentSkinStageFOW
	CurrentSkinStageGloss
	CurrentSkinStageMech
)

func RecognizeCurrentSkinStages(t *CurrentShaderTechnique) (CurrentSkinStageFamily, *fxscan.FXPayload, *fxscan.FXPayload, error) {
	if t == nil {
		return CurrentSkinStageUnknown, nil, nil, &UnsupportedCurrent{Operation: "raw Unit receiver has no reached technique"}
	}

	effect := t.Source().EffectSHA256
	if effect != "eda14706e6db549e74efa7385dc7f1712e8217294cd80e41babd2cc9d8140cfd" &&
		effect != "987d2a657d5cd2fd3ce5c05b7e282ea296fd3d071e977bae6ace575e1983057c" {
		return CurrentSkinStageUnknown, nil, nil, &UnsupportedCurrent{Operation: "raw Unit receiver requires its qualified complete effect binding contract"}
	}
	if t.PassCount() != 1 {
		return CurrentSkinStageUnknown, nil, nil, &UnsupportedCurrent{Operation: "raw Unit receiver requires its qualified actual pass sequence"}
	}
	vs, ps, err := t.PassPrograms(0)
	if err != nil {
		return CurrentSkinStageUnknown, nil, nil, err
	}
	if vs == nil || vs.Shader == nil || ps == nil || ps.Shader == nil {
		return CurrentSkinStageUnknown, nil, nil, &UnsupportedCurrent{Operation: "raw Unit receiver has no translation for the selected actual VS/PS"}
	}

	if effect == "987d2a657d5cd2fd3ce5c05b7e282ea296fd3d071e977bae6ace575e1983057c" {
		plain := vs.SHA256 == "7537f009469dc1cadb77683858715469849d4993ce179f0377875c2ee8244bb9" &&
			ps.SHA256 == "e2dd39194b6a275aefcc359e09250a66907388e1bdbdc00c3da335b07f3b305e"
		gloss := vs.SHA256 == "3f9f7c07ae527aa48c73b7c943ed6c2db1ca04cfb0c7492da3d768c28c75bc04" &&
			ps.SHA256 == "da72c36529f5bbdca2a669f8be43b9de639da760a55c65873c2184628a2fdc80"
		if !plain && !gloss {
			return CurrentSkinStageUnknown, nil, nil, &UnsupportedCurrent{Operation: "Mech prefix has no translation for the selected actual VS/PS"}
		}
		return CurrentSkinStageMech, vs, ps, nil
	}
	family := CurrentSkinStageStandard
	switch vs.SHA256 {
	case "0d8d5aacc5bb633683cc9e5bfe34d733dcb0431ccb4f5078937ceb18a7e0c56e":
		switch ps.SHA256 {
		case "3d6601ed1d1843fbbef0c1e31aab12c5eaaea111718c0ea557a5e254498eec23":
			family = CurrentSkinStageStandardTeam
		case "21f4a2722d90add76abe5592f92d4dc7ada1ce3f3fadf5ba373a1c825bc5e0ed":
		default:
			return CurrentSkinStageUnknown, nil, nil, &UnsupportedCurrent{Operation: "raw Unit receiver requires its actual selected pixel program"}
		}
	case "de1d5771c19df6008b947306890d35c91dc40020e3247e8457e461ce4cd92318":
		if ps.SHA256 != "b0455d1529b95a80de63763752276730178212d52716d4b27afde666308f674e" {
			return CurrentSkinStageUnknown, nil, nil, &UnsupportedCurrent{Operation: "raw FOW receiver requires its actual paired pixel program"}
		}
		family = CurrentSkinStageFOW
	case "d6739039e5fe611e2bf20b225ff7b9874902da703f51c48007595399c3ce0551":
		if ps.SHA256 != "6bda990feffb02676b73ab5df9fd6f9ce54d726edd430dab2a716a3fdceead72" {
			return CurrentSkinStageUnknown, nil, nil, &UnsupportedCurrent{Operation: "raw Gloss receiver requires its actual paired pixel program"}
		}
		family = CurrentSkinStageGloss
	default:
		return CurrentSkinStageUnknown, nil, nil, &UnsupportedCurrent{Operation: "raw Unit receiver has no translation for the selected actual VS/PS"}
	}
	return family, vs, ps, nil
}
