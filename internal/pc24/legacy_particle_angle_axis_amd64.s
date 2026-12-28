// SPDX-License-Identifier: MIT
#include "textflag.h"



TEXT ·legacyParticleAngleAxis(SB),NOSPLIT,$56-40
	BYTE $0xd9; BYTE $0x34; BYTE $0x24
	MOVW $0x007f,28(SP)
	FLDCW 28(SP)
	FMOVF z+12(FP),F0
	FMOVF y+8(FP),F0
	FMOVF x+4(FP),F0
	BYTE $0xd9; BYTE $0xc0
	BYTE $0xd8; BYTE $0xc9
	BYTE $0xd9; BYTE $0xc2
	BYTE $0xd8; BYTE $0xcb
	BYTE $0xde; BYTE $0xc1
	BYTE $0xd9; BYTE $0xc3
	BYTE $0xd8; BYTE $0xcc
	BYTE $0xde; BYTE $0xc1
	FSQRT
	BYTE $0xdd; BYTE $0xdb
	BYTE $0xdd; BYTE $0xd8
	BYTE $0xdd; BYTE $0xd8
	BYTE $0xd9; BYTE $0x54; BYTE $0x24; BYTE $0x20
	MOVL $0x3a83126f,36(SP)
	BYTE $0xd8; BYTE $0x5c; BYTE $0x24; BYTE $0x24
	BYTE $0xdf; BYTE $0xe0
	TESTB $5,AH
	JPS legacy_particle_angle_nonzero
	MOVL $0,angle+24(FP)
	MOVL $0,ax+28(FP)
	MOVL $0,ay+32(FP)
	MOVL $0,az+36(FP)
	JMP legacy_particle_angle_done
legacy_particle_angle_nonzero:
	MOVL w+0(FP),AX
	MOVL AX,36(SP)
	MOVL $0xbf800000,40(SP)
	FMOVF 40(SP),F0
	BYTE $0xd8; BYTE $0x5c; BYTE $0x24; BYTE $0x24
	BYTE $0xdf; BYTE $0xe0
	TESTB $5,AH
	JPS legacy_particle_angle_pi
	MOVL $0x3f800000,40(SP)
	FMOVF 36(SP),F0
	BYTE $0xd8; BYTE $0x5c; BYTE $0x24; BYTE $0x28
	BYTE $0xdf; BYTE $0xe0
	TESTB $5,AH
	JPS legacy_particle_angle_zero
	FMOVF 36(SP),F0
#include "ciacos_finite_amd64.h"
	JMP legacy_particle_angle_store
legacy_particle_angle_pi:
	FMOVF pi+16(FP),F0
	JMP legacy_particle_angle_store
legacy_particle_angle_zero:
	BYTE $0xd9; BYTE $0xee
legacy_particle_angle_store:
	BYTE $0xdc; BYTE $0xc0
	FMOVFP F0,angle+24(FP)
	BYTE $0xd9; BYTE $0xe8
	BYTE $0xd8; BYTE $0x74; BYTE $0x24; BYTE $0x20
	BYTE $0xd9; BYTE $0xc0
	FMULF x+4(FP),F0
	FMOVFP F0,ax+28(FP)
	BYTE $0xd9; BYTE $0xc0
	FMULF y+8(FP),F0
	FMOVFP F0,ay+32(FP)
	FMULF z+12(FP),F0
	FMOVFP F0,az+36(FP)
legacy_particle_angle_done:
	BYTE $0xd9; BYTE $0x24; BYTE $0x24
	RET
