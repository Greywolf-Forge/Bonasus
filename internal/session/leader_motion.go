// SPDX-License-Identifier: MIT
package session

import "bonasusx5/internal/gfc"

func leaderRequest(request, attitude int32) int32 {
	if request == 0 && (attitude == 0 || attitude == 1) {
		request = -1
	}
	return request
}
func privateLeaderActionID(request, attitude int32, family bool) int32 {
	request = leaderRequest(request, attitude)
	if request != -1 {
		return request
	}
	if family {
		return (attitude + 1) * 1000
	}
	if uint32(attitude) < 5 {
		return 5 - attitude
	}
	return 0
}

func LeaderMotion(rig gfc.PortraitRig, action, mood int32, revision uint64) gfc.PortraitMotion {
	return gfc.PortraitMotion{
		PortraitRig: rig, Action: leaderRequest(action, mood), Revision: revision,
		Idle:       uint16(privateLeaderActionID(-1, mood, false)),
		FamilyIdle: uint16(privateLeaderActionID(-1, mood, true)),
	}
}
