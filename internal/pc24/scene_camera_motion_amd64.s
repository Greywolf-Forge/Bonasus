// SPDX-License-Identifier: MIT
#include "textflag.h"

TEXT ·SceneCameraMotionStep(SB),NOSPLIT,$48-24
	BYTE $0xd9; BYTE $0x34; BYTE $0x24
	MOVW $0x007f,28(SP)
	FLDCW 28(SP)
	MOVL $0,32(SP)
	MOVL current+0(FP),AX
	MOVL AX,36(SP)
	FMOVF 32(SP),F0
	FMOVF 36(SP),F0
	BYTE $0xd8; BYTE $0x5c; BYTE $0x24; BYTE $0x20
	BYTE $0xdf; BYTE $0xe0
	TESTB $0x41,AH
	JNE scene_camera_step_negative_check
	BYTE $0xdd; BYTE $0xd8
	FMOVF elapsed+4(FP),F0
	FMULF rate+8(FP),F0
	BYTE $0xd8; BYTE $0x54; BYTE $0x24; BYTE $0x24
	BYTE $0xdf; BYTE $0xe0
	TESTB $0x41,AH
	JNE scene_camera_step_negative_check
	BYTE $0xdd; BYTE $0xd8
	FMOVF 36(SP),F0
scene_camera_step_negative_check:
	FMOVF 36(SP),F0
	BYTE $0xd8; BYTE $0x5c; BYTE $0x24; BYTE $0x20
	BYTE $0xdf; BYTE $0xe0
	TESTB $5,AH
	JPS scene_camera_step_store
	BYTE $0xdd; BYTE $0xd8
	FMOVF elapsed+4(FP),F0
	FMULF rate+8(FP),F0
	BYTE $0xd9; BYTE $0xe0
	BYTE $0xd8; BYTE $0x54; BYTE $0x24; BYTE $0x24
	BYTE $0xdf; BYTE $0xe0
	TESTB $5,AH
	JPS scene_camera_step_store
	BYTE $0xdd; BYTE $0xd8
	FMOVF 36(SP),F0
scene_camera_step_store:
	FMOVF 36(SP),F0
	BYTE $0xd8; BYTE $0xe1
	FMOVFP F0,remaining+16(FP)
	FMOVFP F0,step+20(FP)
	BYTE $0xd9; BYTE $0x24; BYTE $0x24
	RET

TEXT ·SceneCameraForwardTranslation(SB),NOSPLIT,$48-44
	BYTE $0xd9; BYTE $0x34; BYTE $0x24
	MOVW $0x007f,28(SP)
	FLDCW 28(SP)
	FMOVF axisX+12(FP),F0
	FMOVF axisY+16(FP),F0
	BYTE $0xd9; BYTE $0xc9
	FMULF distance+24(FP),F0
	FMOVFP F0,32(SP)
	FMULF distance+24(FP),F0
	FMOVF axisZ+20(FP),F0
	FMULF distance+24(FP),F0
	FMOVF 32(SP),F0
	FADDF x+0(FP),F0
	FMOVFP F0,outX+32(FP)
	BYTE $0xd9; BYTE $0xc9
	FADDF y+4(FP),F0
	FMOVFP F0,outY+36(FP)
	FADDF z+8(FP),F0
	FMOVFP F0,outZ+40(FP)
	BYTE $0xd9; BYTE $0x24; BYTE $0x24
	RET
