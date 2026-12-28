// SPDX-License-Identifier: MIT
package pc24

func SceneCameraMotionStep(current, elapsed, rate float32) (remaining, step float32)

func SceneCameraForwardTranslation(x, y, z, axisX, axisY, axisZ, distance float32) (outX, outY, outZ float32)
