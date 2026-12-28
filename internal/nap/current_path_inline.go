// SPDX-License-Identifier: MIT
package nap

func (i *CurrentImport) sampleCurrentPhysicalPath(input *currentTransformInterpolator, at float32, out *KFTransform) (bool, error) {
	return input.samplePhysicalPath(at, func() NIFMatrix3Raw {
		return NIFMatrix3Raw(i.tree.constructionProfile().TextureMatrix)
	}, out, i.tree.pathBankProcess)
}
