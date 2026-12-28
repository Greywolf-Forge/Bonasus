// SPDX-License-Identifier: MIT
#include "textflag.h"




TEXT ·QuaternionTCBLogScale(SB),NOSPLIT,$56-16
	BYTE $0xd9; BYTE $0x34; BYTE $0x24
	MOVW $0x007f,28(SP)
	FLDCW 28(SP)
	MOVL $0x3a83126f,32(SP)
	FMOVD w+0(FP),F0
#include "ciacos_finite_amd64.h"
	BYTE $0xd9; BYTE $0xc0
	FSIN
	BYTE $0xd9; BYTE $0xc0
	FABS
	BYTE $0xd8; BYTE $0x5c; BYTE $0x24; BYTE $0x20
	BYTE $0xdf; BYTE $0xe0
	TESTB $5,AH
	JPS qlog_divide
	BYTE $0xdd; BYTE $0xd8
	BYTE $0xdd; BYTE $0xd8
	BYTE $0xd9; BYTE $0xe8
	JMP qlog_return
qlog_divide:
	BYTE $0xde; BYTE $0xf9
qlog_return:
	FMOVDP F0,scale+8(FP)
	BYTE $0xd9; BYTE $0x24; BYTE $0x24
	RET
