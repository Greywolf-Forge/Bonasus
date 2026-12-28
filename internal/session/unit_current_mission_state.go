// SPDX-License-Identifier: MIT
package session

func runUnitCurrentBuild(buildType func() (int32, error), missionType func(int32) (int32, error)) (int32, error) {
	build, err := buildType()
	if err != nil {
		return 0, err
	}
	if build == -1 {
		return 42, nil
	}
	build, err = buildType()
	if err != nil {
		return 0, err
	}
	return missionType(build)
}
